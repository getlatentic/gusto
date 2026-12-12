//go:build !windows

package runner_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

// review10Sparse is a clone with app/ and other/, a cone sparse checkout of app, and an upstream commit changing both, made
// before the turn; the turn's start is taken, then the turn pulls.
func review10Sparse(t *testing.T, unborn bool) (task.Dir, runner.Start) {
	t.Helper()
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	for _, name := range []string{"app", "other"} {
		must(t, os.MkdirAll(filepath.Join(upstream, name), 0o755))
		write(t, filepath.Join(upstream, name, "f.txt"), name+"\n")
	}
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "add", "-A")
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "dirs")
	if unborn {
		must(t, os.RemoveAll(work))
		must(t, os.MkdirAll(work, 0o755))
		gitIn(t, work, "", "init", "--quiet", "--initial-branch=main")
		gitIn(t, work, "", "remote", "add", "origin", upstream)
	} else {
		gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	}
	gitIn(t, work, "", "sparse-checkout", "set", "--cone", "app")
	write(t, filepath.Join(upstream, "app", "pulled.txt"), "brought\n")
	write(t, filepath.Join(upstream, "other", "f.txt"), "other changed upstream\n")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "add", "-A")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "theirs")
	before, err := runner.Snapshot(dir)
	must(t, err)
	if unborn {
		gitIn(t, work, "", "pull", "--quiet", "origin", "main")
	} else {
		gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	}
	write(t, filepath.Join(work, "app", "own.txt"), "mine\n")
	return dir, before
}

// An index of version 4 writes each path as what it keeps of the one before plus more. The runner keeps the whole path, so a few
// megabytes of index make paths of hundreds of megabytes, each copied again per entry: memory and time grow with the square of the
// entries, past what the 1 GB index cap and the 10-minute deadline (checked once per 4096 entries) bound.
func TestAVersion4IndexPathIsBounded(t *testing.T) {
	dir, before := review10Sparse(t, false)
	const entries, each = 300, 60_000
	var index bytes.Buffer
	index.WriteString("DIRC")
	must(t, binary.Write(&index, binary.BigEndian, uint32(4)))
	must(t, binary.Write(&index, binary.BigEndian, uint32(entries)))
	name := bytes.Repeat([]byte("a"), each)
	for range entries {
		fixed := make([]byte, 62)
		binary.BigEndian.PutUint32(fixed[24:28], 0o100644)
		binary.BigEndian.PutUint16(fixed[60:62], 0xfff)
		index.Write(fixed)
		index.WriteByte(0) // keep the whole path before
		index.Write(name)
		index.WriteByte(0)
	}
	must(t, os.WriteFile(filepath.Join(dir.WorkingFolder(), ".git", "index"), index.Bytes(), 0o644))
	var start, end runtime.MemStats
	runtime.ReadMemStats(&start)
	began := time.Now()
	must(t, runner.Diff(dir, before))
	runtime.ReadMemStats(&end)
	allocated := end.TotalAlloc - start.TotalAlloc
	t.Logf("index of %d bytes; Diff allocated %d MB in %s", index.Len(), allocated>>20, time.Since(began))
	if allocated > 1<<30 {
		t.Fatalf("reading an index of %d MB allocated %d MB; at the 1 GB index cap it is terabytes", index.Len()>>20, allocated>>20)
	}
}

// A repository with no commit at the start has no head, and the runner reads the agent's index taking objects' names to be
// len(head)/2 = 0 bytes long: a sparse checkout that pulls into it is never told apart.
func TestSparsePullIntoAnUnbornRepositoryIsToldApart(t *testing.T) {
	dir, before := review10Sparse(t, true)
	if before.Head != "" {
		t.Fatalf("the start has a head %q", before.Head)
	}
	must(t, runner.Diff(dir, before))
	own, err := os.ReadFile(dir.OutFile(runner.OwnPatch))
	if err != nil {
		t.Fatalf("no turn.patch for a sparse checkout that pulled into a repository with no commit: %v", err)
	}
	if strings.Contains(string(own), "other/f.txt") || !strings.Contains(string(own), "own.txt") {
		t.Fatalf("turn.patch wrong:\n%s", own)
	}
}

// A repository whose files were committed with CRLF line ends before `* text=auto` was added (common in repositories begun on
// Windows): the checkout keeps CRLF, but the runner's fresh index normalises each such file to LF when it stages the start, so the
// start differs from the head commit in every line of it. A pull that changes one such file then conflicts with that "change" and
// the turn is never told apart.
func TestPullIntoCRLFFileWithTextAutoIsToldApart(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(upstream, "win.txt"), "one\r\ntwo\r\nthree\r\n")
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "add", "win.txt")
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "crlf")
	write(t, filepath.Join(upstream, ".gitattributes"), "* text=auto\n")
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "add", ".gitattributes")
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "attributes")
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(upstream, "win.txt"), "one\r\nTWO\r\nthree\r\n")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "add", "win.txt")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "theirs")
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	must(t, runner.Diff(dir, before))
	own, err := os.ReadFile(dir.OutFile(runner.OwnPatch))
	if err != nil {
		t.Fatalf("no turn.patch for an ordinary pull into a CRLF file under text=auto: %v", err)
	}
	if strings.Contains(string(own), "win.txt") || !strings.Contains(string(own), "own.txt") {
		t.Fatalf("turn.patch wrong:\n%s", own)
	}
}

// Commits with thousands of parents each: a pack of a few hundred kilobytes (each commit a delta of the one before) makes
// `rev-list --parents` print hundreds of megabytes, which movedOnto holds whole before it counts the lines; the 100,000-commit cap
// bounds the lines, not their length.
func TestCommitsWithManyParentsAreNotHeldWhole(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	const leaves, fat = 1500, 1500
	var stream strings.Builder
	for i := 1; i <= leaves; i++ {
		fmt.Fprintf(&stream, "commit refs/leaves\nmark :%d\ncommitter x <x@example.com> 1000000000 +0000\ndata %d\n%d\n\n", i, len(strconv.Itoa(i))+1, i)
		if i < leaves {
			fmt.Fprintf(&stream, "reset refs/leaves\n\n")
		}
	}
	for j := 1; j <= fat; j++ {
		message := "fat " + strconv.Itoa(j) + "\n"
		fmt.Fprintf(&stream, "commit refs/heads/main\nmark :%d\ncommitter x <x@example.com> 1000000000 +0000\ndata %d\n%s", leaves+j, len(message), message)
		if j == 1 {
			fmt.Fprintf(&stream, "from %s\n", before.Head)
		} else {
			fmt.Fprintf(&stream, "from :%d\n", leaves+j-1)
		}
		for i := 1; i <= leaves; i++ {
			fmt.Fprintf(&stream, "merge :%d\n", i)
		}
		stream.WriteString("\n")
	}
	command := exec.Command("git", "-C", work, "fast-import", "--quiet", "--force")
	command.Stdin = strings.NewReader(stream.String())
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("fast-import: %v: %s", err, output)
	}
	gitIn(t, work, "", "update-ref", "refs/remotes/origin/main", "refs/heads/main")
	gitIn(t, work, "", "update-ref", "-d", "refs/leaves")
	gitIn(t, work, "", "repack", "-adfq", "--depth=4095", "--window=20")
	gitIn(t, work, "", "prune-packed")
	var packed int64
	_ = filepath.Walk(filepath.Join(work, ".git", "objects"), func(_ string, info os.FileInfo, _ error) error {
		if info != nil && !info.IsDir() {
			packed += info.Size()
		}
		return nil
	})
	var start, end runtime.MemStats
	runtime.ReadMemStats(&start)
	began := time.Now()
	must(t, runner.Diff(dir, before))
	runtime.ReadMemStats(&end)
	allocated := end.TotalAlloc - start.TotalAlloc
	t.Logf("objects of %d KB; Diff allocated %d MB in %s", packed>>10, allocated>>20, time.Since(began))
	if allocated > 64<<20 {
		t.Fatalf("objects of %d KB made the runner hold %d MB; the lines grow with commits times parents", packed>>10, allocated>>20)
	}
}

// The runner keeps its trees in a temp folder of its own. One another user made, or can write in, is refused before git runs in
// it; and a repository left there, by a run that failed before its Diff or by anybody, is replaced, never taken up with its
// configuration.
func TestAPlantedRunnerRepositoryIsNotRun(t *testing.T) {
	for _, mode := range []os.FileMode{0o777, 0o700} {
		t.Run(mode.String(), func(t *testing.T) {
			t.Setenv("TMPDIR", t.TempDir())
			_, dir := upstreamAndClone(t)
			path, err := filepath.Abs(dir.Path())
			must(t, err)
			sum := sha256.Sum256([]byte(path))
			folder := filepath.Join(os.TempDir(), fmt.Sprintf("gusto-runner-%d", os.Getuid()))
			must(t, os.Mkdir(folder, mode))
			must(t, os.Chmod(folder, mode))
			planted := filepath.Join(folder, "trees-"+hex.EncodeToString(sum[:8]))
			gitIn(t, folder, "", "init", "--quiet", "--bare", planted)
			ran := filepath.Join(t.TempDir(), "ran")
			script := filepath.Join(t.TempDir(), "hook.sh")
			must(t, os.WriteFile(script, []byte("#!/bin/sh\ntouch "+ran+"\nexit 1\n"), 0o755))
			gitIn(t, planted, "", "config", "core.fsmonitor", script)
			_, err = runner.Snapshot(dir)
			if mode == 0o777 && err == nil {
				t.Error("the snapshot used a temp folder anybody may write in")
			}
			if _, err := os.Stat(ran); err == nil {
				t.Fatal("the snapshot ran a program named by a repository left at the runner's repository's name")
			}
		})
	}
}

// The folders git is kept out of are matched by their exact names, but a file system that ignores case (macOS's default) opens
// VENDOR/.gitignore as vendor/.gitignore. A brought file named VENDOR/x.txt, with a nested repository vendor holding a FIFO
// .gitignore, has check-ignore open that FIFO: the turn is held until the 10-minute deadline.
func TestACaseFoldedPathIntoANestedRepositoryDoesNotHoldTheTurn(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	probe := filepath.Join(work, "CaseProbe")
	write(t, probe, "")
	if _, err := os.Stat(filepath.Join(work, "caseprobe")); err != nil {
		t.Skip("this file system tells case apart")
	}
	must(t, os.Remove(probe))
	sub := filepath.Join(work, "vendor")
	must(t, os.MkdirAll(sub, 0o755))
	gitIn(t, sub, "", "init", "--quiet")
	gitIn(t, sub, "2026-01-01T00:00:00Z", "commit", "--quiet", "--allow-empty", "-m", "n")
	must(t, os.MkdirAll(filepath.Join(upstream, "VENDOR"), 0o755))
	write(t, filepath.Join(upstream, "VENDOR", "x.txt"), "brought\n")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "add", "-A")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "theirs")
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "fetch", "--quiet")
	gitIn(t, work, "", "reset", "--quiet", "--soft", "origin/main")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	fifo := filepath.Join(sub, ".gitignore")
	if err := mkfifo(fifo); err != nil {
		t.Skip("no FIFOs here:", err)
	}
	heldBy(t, fifo, 20*time.Second, func() error { return runner.Diff(dir, before) })
}

// `git merge -s ours` records upstream's commits as merged and takes none of their changes, so the folder holds nothing they
// brought and diff.patch has only the turn's own file. turn.patch merges their changes into the base anyway and shows the turn
// undoing every one of them, in files diff.patch does not have, which the page's comparison (files diff.patch has that turn.patch
// lacks, and files both have that differ) never names.
func TestMergeOursInventsNoChanges(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, upstream)
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "fetch", "--quiet")
	gitIn(t, work, "", "merge", "--quiet", "-s", "ours", "--no-edit", "origin/main")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	must(t, runner.Diff(dir, before))
	whole := readOut(t, dir, "diff.patch")
	own := readOut(t, dir, runner.OwnPatch)
	for _, name := range []string{"pulled.txt", "gone.txt", "shared.txt"} {
		if !strings.Contains(whole, name) && strings.Contains(own, name) {
			t.Errorf("turn.patch shows the turn changing %s, which diff.patch does not have:\n%s", name, own)
		}
	}
}

// A checkout made by Android's `repo` tool keeps each project's objects and refs in .repo/ and links them from the project's
// .git, inside the working folder. git add records each project's commit, as it did before; the scan takes the links for a .git
// git would follow outside, leaves the project out of the snapshot, and the commit the turn made in it is missing from diff.patch.
func TestRepoToolProjectWithLinkedObjectsIsRecorded(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	project := filepath.Join(work, "lib")
	must(t, os.MkdirAll(project, 0o755))
	gitIn(t, project, "", "init", "--quiet")
	write(t, filepath.Join(project, "a"), "1\n")
	gitIn(t, project, "2026-01-01T00:00:00Z", "add", "a")
	gitIn(t, project, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "1")
	store := filepath.Join(work, ".repo", "project-objects", "lib.git")
	must(t, os.MkdirAll(store, 0o755))
	for _, name := range []string{"objects", "refs"} {
		must(t, os.Rename(filepath.Join(project, ".git", name), filepath.Join(store, name)))
		must(t, os.Symlink(filepath.Join("..", "..", ".repo", "project-objects", "lib.git", name), filepath.Join(project, ".git", name)))
	}
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(project, "a"), "2\n")
	gitIn(t, project, "2026-01-01T00:00:00Z", "commit", "--quiet", "-am", "2")
	now := gitOutIn(t, project, "rev-parse", "HEAD")
	must(t, runner.Diff(dir, before))
	if whole := readOut(t, dir, "diff.patch"); !strings.Contains(whole, "+Subproject commit "+now) {
		t.Fatalf("diff.patch lacks the project's new commit %s:\n%s", now, whole)
	}
}

//go:build !windows

package runner_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/getlatentic/gusto/pkg/task"

	"github.com/getlatentic/gusto/internal/runner"
)

// heldBy runs step and fails when it takes longer than within, releasing the FIFO so git ends.
func heldBy(t *testing.T, fifo string, within time.Duration, step func() error) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- step() }()
	select {
	case err := <-done:
		if err != nil {
			t.Logf("step ended with: %v", err)
		}
	case <-time.After(within):
		for i := 0; i < 100; i++ {
			if f, err := os.OpenFile(fifo, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
				f.Close()
			}
			select {
			case <-done:
				i = 100
			case <-time.After(100 * time.Millisecond):
			}
		}
		t.Fatalf("held more than %s (until the 10-minute deadline in production) by a FIFO at %s", within, fifo)
	}
}

// A nested folder's .git that is a link to a repository outside the working folder: git add follows it and records that
// repository's HEAD commit as a gitlink, reading outside the folder.
func TestDotGitLinkOutsideIsRead(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	elsewhere := t.TempDir()
	gitIn(t, elsewhere, "", "init", "--quiet")
	write(t, filepath.Join(elsewhere, "secret"), "x\n")
	gitIn(t, elsewhere, "2026-01-01T00:00:00Z", "add", "secret")
	gitIn(t, elsewhere, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "someone else's")
	theirs := gitOutIn(t, elsewhere, "rev-parse", "HEAD")
	before, err := runner.Snapshot(dir)
	must(t, err)
	must(t, os.MkdirAll(filepath.Join(work, "sub"), 0o755))
	must(t, os.Symlink(filepath.Join(elsewhere, ".git"), filepath.Join(work, "sub", ".git")))
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	must(t, runner.Diff(dir, before))
	if patch := readOut(t, dir, "diff.patch"); strings.Contains(patch, theirs) {
		t.Fatalf("diff.patch records the HEAD of a repository outside the working folder, read through a linked .git:\n%s", patch)
	}
}

// A nested folder's .git that links to a folder outside the working folder whose HEAD is a FIFO: the scan cannot see past the
// link, so git add opens the FIFO to tell whether the folder is a repository.
func TestDotGitLinkToAFifoHeadHoldsTheTurn(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	elsewhere := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(elsewhere, "objects"), 0o755))
	must(t, os.MkdirAll(filepath.Join(elsewhere, "refs"), 0o755))
	head := filepath.Join(elsewhere, "HEAD")
	if err := mkfifo(head); err != nil {
		t.Skip("no FIFOs here:", err)
	}
	before, err := runner.Snapshot(dir)
	must(t, err)
	must(t, os.MkdirAll(filepath.Join(work, "sub"), 0o755))
	must(t, os.Symlink(elsewhere, filepath.Join(work, "sub", ".git")))
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	heldBy(t, head, 20*time.Second, func() error { return runner.Diff(dir, before) })
}

// The same through a .git file naming a folder inside the working folder that is itself a link outside.
func TestGitdirThroughALinkToAFifoHeadHoldsTheTurn(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	elsewhere := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(elsewhere, "objects"), 0o755))
	must(t, os.MkdirAll(filepath.Join(elsewhere, "refs"), 0o755))
	head := filepath.Join(elsewhere, "HEAD")
	if err := mkfifo(head); err != nil {
		t.Skip("no FIFOs here:", err)
	}
	before, err := runner.Snapshot(dir)
	must(t, err)
	must(t, os.MkdirAll(filepath.Join(work, "sub"), 0o755))
	must(t, os.Symlink(elsewhere, filepath.Join(work, "sub", "kept")))
	write(t, filepath.Join(work, "sub", ".git"), "gitdir: kept\n")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	heldBy(t, head, 20*time.Second, func() error { return runner.Diff(dir, before) })
}

// A nested repository in a folder whose name begins with ":(": check-ignore takes each path it is given as a pathspec, and
// fails on the magic, so the snapshot fails where git add -A recorded the folder.
func TestNestedRepositoryUnderAColonFolderSnapshots(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	sub := filepath.Join(work, ":(odd)", "lib")
	must(t, os.MkdirAll(sub, 0o755))
	gitIn(t, sub, "", "init", "--quiet")
	write(t, filepath.Join(sub, "a"), "1\n")
	gitIn(t, sub, "", "add", "a")
	gitIn(t, sub, "", "commit", "--quiet", "-m", "1")
	t.Cleanup(func() { review7RemoveTrees(t, dir) })
	if _, err := runner.Snapshot(dir); err != nil {
		t.Fatalf("the snapshot fails on a nested repository under a folder named \":(odd)\": %v", err)
	}
}

// A reftable repository keeps HEAD's log in its tables, not logs/HEAD: a pull from an address whose FETCH_HEAD a later fetch
// rewrote is counted as the turn's, where the same in a files repository is not.
func TestReftablePullFromAnAddressStaysBrought(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	must(t, os.RemoveAll(work))
	gitIn(t, filepath.Dir(work), "", "clone", "--quiet", "--no-hardlinks", "--ref-format=reftable", upstream, filepath.Base(work))
	fork := t.TempDir()
	gitIn(t, filepath.Dir(fork), "", "clone", "--quiet", "--no-hardlinks", upstream, filepath.Base(fork))
	write(t, filepath.Join(fork, "fork.txt"), "from a fork\n")
	gitIn(t, fork, "2026-01-02T00:00:00Z", "add", "fork.txt")
	gitIn(t, fork, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "fork")
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit", fork, "main")
	upstreamMoves(t, upstream)
	gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit", "origin", "main")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	must(t, runner.Diff(dir, before))
	own := readOut(t, dir, runner.OwnPatch)
	if strings.Contains(own, "fork.txt") {
		t.Errorf("turn.patch counts the fork's pulled commit as the turn's, and diff.patch has it the same, so the page does not say:\n%s", own)
	}
}

// A linked worktree, nested in the working folder, of a reftable repository: its gitlink is the worktree's HEAD, which a
// reftable keeps per worktree, not the main worktree's.
func TestNestedReftableWorktreeRecordsItsOwnHead(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	main := filepath.Join(work, "repo")
	must(t, os.MkdirAll(main, 0o755))
	gitIn(t, main, "", "init", "--quiet", "--ref-format=reftable", "--initial-branch=main")
	write(t, filepath.Join(main, "a"), "a\n")
	gitIn(t, main, "2026-01-01T00:00:00Z", "add", "a")
	gitIn(t, main, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "a")
	gitIn(t, main, "", "worktree", "add", "--quiet", "-b", "side", "../wt")
	wt := filepath.Join(work, "wt")
	write(t, filepath.Join(wt, "b"), "b\n")
	gitIn(t, wt, "2026-01-01T00:00:00Z", "add", "b")
	gitIn(t, wt, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "b")
	side := gitOutIn(t, wt, "rev-parse", "HEAD")
	must(t, runner.Diff(dir, before))
	patch := readOut(t, dir, "diff.patch")
	if !strings.Contains(patch, "+Subproject commit "+side) {
		t.Fatalf("diff.patch does not record the worktree's own commit %s:\n%s", side, patch)
	}
}

// A nested folder whose .git is a folder of its own with a HEAD and a commondir naming a repository outside the working folder:
// the runner takes it for no repository, so git add opens it, follows commondir, and records the outside repository's branch.
func TestCommondirOutsideIsRead(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	elsewhere := t.TempDir()
	gitIn(t, elsewhere, "", "init", "--quiet", "--initial-branch=main")
	write(t, filepath.Join(elsewhere, "secret"), "x\n")
	gitIn(t, elsewhere, "2026-01-01T00:00:00Z", "add", "secret")
	gitIn(t, elsewhere, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "someone else's")
	theirs := gitOutIn(t, elsewhere, "rev-parse", "HEAD")
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitDir := filepath.Join(work, "sub", ".git")
	must(t, os.MkdirAll(gitDir, 0o755))
	write(t, filepath.Join(gitDir, "HEAD"), "ref: refs/heads/main\n")
	write(t, filepath.Join(gitDir, "commondir"), filepath.Join(elsewhere, ".git")+"\n")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	must(t, runner.Diff(dir, before))
	if patch := readOut(t, dir, "diff.patch"); strings.Contains(patch, theirs) {
		t.Fatalf("diff.patch records a branch of a repository outside the working folder, read through commondir:\n%s", patch)
	}
}

// A nested repository inside a folder the working folder ignores is not staged, as git add -A does not stage it.
func TestNestedRepositoryInAnIgnoredFolderIsLeftOut(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(work, ".gitignore"), "build/\n")
	before, err := runner.Snapshot(dir)
	must(t, err)
	sub := filepath.Join(work, "build", "deps", "lib")
	must(t, os.MkdirAll(sub, 0o755))
	gitIn(t, sub, "", "init", "--quiet")
	gitIn(t, sub, "2026-01-01T00:00:00Z", "commit", "--quiet", "--allow-empty", "-m", "n")
	must(t, runner.Diff(dir, before))
	if patch := readOut(t, dir, "diff.patch"); strings.Contains(patch, "Subproject") {
		t.Fatalf("diff.patch stages a nested repository in an ignored folder:\n%s", patch)
	}
}

// A sparse checkout, as large monorepos use: the start's commit has files the folder lacks, which the start tree reads as
// deleted, so a pull that changes one conflicts and the turn's own changes are never told apart.
func TestSparseCheckoutThatPullsIsToldApart(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	for _, name := range []string{"app", "other"} {
		must(t, os.MkdirAll(filepath.Join(upstream, name), 0o755))
		write(t, filepath.Join(upstream, name, "f.txt"), name+"\n")
	}
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "add", "-A")
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "dirs")
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	gitIn(t, work, "", "sparse-checkout", "set", "--cone", "app")
	write(t, filepath.Join(upstream, "app", "pulled.txt"), "brought\n")
	write(t, filepath.Join(upstream, "other", "f.txt"), "other changed upstream\n")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "add", "-A")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "theirs")
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "app", "own.txt"), "mine\n")
	must(t, runner.Diff(dir, before))
	if !strings.Contains(readOut(t, dir, "diff.patch"), "app/pulled.txt") {
		t.Fatal("diff.patch lacks the pulled file")
	}
	own, err := os.ReadFile(dir.OutFile(runner.OwnPatch))
	if err != nil {
		t.Fatalf("no turn.patch, so the pulled app/pulled.txt is shown as the turn's: %v", err)
	}
	if strings.Contains(string(own), "pulled.txt") {
		t.Fatalf("turn.patch counts the pulled file as the turn's:\n%s", own)
	}
}

// A repository with more than 10,000 refs, as a large monorepo's tags make it: the runner notes none of the refs the turn began
// with, so an earlier turn's branch merged in is counted as this turn's, and diff.patch has it the same.
func TestEarlierTurnsBranchInARepositoryWithManyTagsIsLeftOut(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	gitIn(t, work, "", "checkout", "--quiet", "-b", "earlier")
	write(t, filepath.Join(work, "earlier.txt"), "an earlier turn's work\n")
	gitIn(t, work, "", "add", "earlier.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "earlier turn")
	gitIn(t, work, "", "checkout", "--quiet", "main")
	head := gitOutIn(t, work, "rev-parse", "HEAD")
	var tags strings.Builder
	for i := range 10_001 {
		tags.WriteString(head + " refs/tags/v" + itoa(i) + "\n")
	}
	f, err := os.OpenFile(filepath.Join(work, ".git", "packed-refs"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	must(t, err)
	_, err = f.WriteString(tags.String())
	must(t, err)
	must(t, f.Close())
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "merge", "--quiet", "--no-ff", "--no-edit", "earlier")
	write(t, filepath.Join(work, "own.txt"), "this turn\n")
	must(t, runner.Diff(dir, before))
	own, err := os.ReadFile(dir.OutFile(runner.OwnPatch))
	if err != nil {
		t.Fatalf("no turn.patch, so the earlier turn's earlier.txt is shown as this turn's: %v", err)
	}
	if strings.Contains(string(own), "earlier.txt") {
		t.Fatalf("turn.patch counts the earlier turn's branch as this turn's:\n%s", own)
	}
}

// A repository cloned without its submodules, the ordinary way: the start's commit has a gitlink the folder does not, which the
// start tree reads as deleted, so a pull that bumps the submodule conflicts and the turn's own changes are never told apart.
func TestPullBumpingAnUninitialisedSubmoduleIsToldApart(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	subUp := t.TempDir()
	gitIn(t, subUp, "", "init", "--quiet", "--initial-branch=main")
	write(t, filepath.Join(subUp, "a"), "1\n")
	gitIn(t, subUp, "", "add", "a")
	gitIn(t, subUp, "", "commit", "--quiet", "-m", "1")
	gitIn(t, upstream, "", "-c", "protocol.file.allow=always", "submodule", "add", "--quiet", subUp, "sub")
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "add sub")
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(subUp, "a"), "2\n")
	gitIn(t, subUp, "", "commit", "--quiet", "-am", "2")
	gitIn(t, filepath.Join(upstream, "sub"), "", "pull", "--quiet", "--ff-only")
	gitIn(t, upstream, "", "add", "sub")
	write(t, filepath.Join(upstream, "pulled.txt"), "brought\n")
	gitIn(t, upstream, "", "add", "pulled.txt")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "bump")
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	must(t, runner.Diff(dir, before))
	own, err := os.ReadFile(dir.OutFile(runner.OwnPatch))
	if err != nil {
		t.Fatalf("no turn.patch, so the pulled pulled.txt is shown as the turn's: %v", err)
	}
	if strings.Contains(string(own), "pulled.txt") {
		t.Fatalf("turn.patch counts the pulled file as the turn's:\n%s", own)
	}
}

// A brought commit whose tree names one file with a 64 MB name, a tree of a few kilobytes on disk: diff-tree's records are read by
// rawRecords, which copies all it holds of an unfinished record on every write and searches it from the start, so one long
// path costs time and memory that grow with its square, and no limit applies to a path's length.
func TestALongPathInABroughtTreeIsNotReadWhole(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	head := gitOutIn(t, work, "rev-parse", "HEAD")
	blob := strings.TrimSpace(func() string {
		command := exec.Command("git", "-C", work, "hash-object", "-w", "--stdin")
		command.Stdin = strings.NewReader("x\n")
		output, err := command.Output()
		must(t, err)
		return string(output)
	}())
	raw, err := hex.DecodeString(blob)
	must(t, err)
	var tree bytes.Buffer
	tree.WriteString("100644 ")
	tree.Write(bytes.Repeat([]byte("a"), 64<<20))
	tree.WriteByte(0)
	tree.Write(raw)
	command := exec.Command("git", "-C", work, "hash-object", "-w", "--literally", "-t", "tree", "--stdin")
	command.Stdin = &tree
	output, err := command.Output()
	must(t, err)
	long := broughtLooking(t, work, strings.TrimSpace(string(output)), head)
	write(t, filepath.Join(work, ".git", "FETCH_HEAD"), long+"\t\tbranch 'x' of elsewhere\n")
	write(t, filepath.Join(work, ".git", "MERGE_HEAD"), long+"\n")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	runtime.GC()
	var start, end runtime.MemStats
	runtime.ReadMemStats(&start)
	started := time.Now()
	must(t, runner.Diff(dir, before))
	took := time.Since(started)
	runtime.ReadMemStats(&end)
	allocated := end.TotalAlloc - start.TotalAlloc
	t.Logf("took %s, allocated %d MB", took, allocated>>20)
	if allocated > 1<<30 || took > 30*time.Second {
		t.Errorf("one 64 MB path in a brought tree took %s and %d MB of the runner's memory", took, allocated>>20)
	}
}

// review7RemoveTrees removes the runner's repository a test that never reaches Diff leaves in the temporary folder.
func review7RemoveTrees(t *testing.T, dir task.Dir) {
	path, err := filepath.Abs(dir.Path())
	must(t, err)
	sum := sha256.Sum256([]byte(path))
	os.RemoveAll(filepath.Join(os.TempDir(), "gusto-trees-"+hex.EncodeToString(sum[:8])))
}

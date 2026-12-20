//go:build !windows

package runner_test

import (
	"bufio"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

// largestGit runs fn with every git the runner starts measured, and returns the largest resident size any took, with its command.
func largestGit(t *testing.T, fn func()) (int64, string) {
	t.Helper()
	if _, err := os.Stat("/usr/bin/time"); err != nil {
		t.Skip("no /usr/bin/time")
	}
	shim := t.TempDir()
	log := filepath.Join(shim, "rss.log")
	script := "#!/bin/sh\n/usr/bin/time -l -o \"$RSSLOG.$$\" /usr/bin/git \"$@\"\ns=$?\n" +
		"printf '%s\\t%s\\n' \"$(grep 'maximum resident' \"$RSSLOG.$$\" | awk '{print $1}')\" \"$*\" | cut -c1-200 >> \"$RSSLOG\"\n" +
		"rm -f \"$RSSLOG.$$\"\nexit $s\n"
	must(t, os.WriteFile(filepath.Join(shim, "git"), []byte(script), 0o755))
	t.Setenv("RSSLOG", log)
	t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
	fn()
	file, err := os.Open(log)
	must(t, err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	var most int64
	var which string
	for scanner.Scan() {
		rss, command, _ := strings.Cut(scanner.Text(), "\t")
		if n, err := strconv.ParseInt(rss, 10, 64); err == nil && n > most {
			most, which = n, command
		}
	}
	return most, which
}

// A sparse file costs the agent no disk, yet `git diff --binary` for diff.patch reads both sides of every changed file whole into
// memory. The runner's memory grows with the size the agent claims, not what it wrote.
func TestASparseFileInTheFolderIsReadWholeForDiffPatch(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	const size = 600 << 20
	sparse := filepath.Join(work, "sparse.bin")
	must(t, os.WriteFile(sparse, nil, 0o644))
	must(t, os.Truncate(sparse, size))
	most, which := largestGit(t, func() { must(t, runner.Diff(dir, before)) })
	t.Logf("largest git: %d MB: %s", most>>20, which)
	if most > size/2 {
		t.Errorf("a git the runner ran took %d MB for a sparse file that holds no data on disk: %s", most>>20, which)
	}
}

// lfsLike gives each folder a filter that keeps files as git-lfs does: clean stores the contents and writes a pointer naming their
// SHA-256 and size, smudge writes the contents a pointer names back.
func lfsLike(t *testing.T, folders ...string) {
	t.Helper()
	store := t.TempDir()
	clean := `t=$(mktemp); cat >"$t"; s=$(shasum -a 256 <"$t" | cut -c1-64); n=$(wc -c <"$t" | tr -d " "); cp "$t" "` + store +
		`/$s"; rm "$t"; printf "version https://git-lfs.github.com/spec/v1\noid sha256:%s\nsize %s\n" "$s" "$n"`
	smudge := `s=$(sed -n "s/^oid sha256://p"); cat "` + store + `/$s"`
	for _, folder := range folders {
		gitIn(t, folder, "", "config", "filter.lfs.clean", "sh -c '"+clean+"'")
		gitIn(t, folder, "", "config", "filter.lfs.smudge", "sh -c '"+smudge+"'")
		gitIn(t, folder, "", "config", "filter.lfs.required", "true")
	}
}

// pullsAnLfsFile has upstream commit big.dat through lfsLike, takes the snapshot, and pulls it into the clone.
func pullsAnLfsFile(t *testing.T) (task.Dir, runner.Start) {
	t.Helper()
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	lfsLike(t, upstream, work)
	write(t, filepath.Join(upstream, ".gitattributes"), "*.dat filter=lfs\n")
	write(t, filepath.Join(upstream, "big.dat"), "the real contents\n")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "add", "-A")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "lfs file")
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	if got, _ := os.ReadFile(filepath.Join(work, "big.dat")); string(got) != "the real contents\n" {
		t.Fatalf("the smudge filter did not run: %q", got)
	}
	return dir, before
}

// A pull that brings a file git-lfs keeps checks out its contents, while the pulled commit holds the pointer. The runner stages
// without the agent's filters, so the file was staged as its contents and turn.patch showed the pulled file as the turn's.
func TestAPulledFilteredFileIsNotTheTurns(t *testing.T) {
	dir, before := pullsAnLfsFile(t)
	write(t, filepath.Join(dir.WorkingFolder(), "own.txt"), "mine\n")
	must(t, runner.Diff(dir, before))
	own := readOut(t, dir, runner.OwnPatch)
	if !strings.Contains(own, "own.txt") {
		t.Errorf("turn.patch lacks the turn's own file:\n%s", own)
	}
	if strings.Contains(own, "big.dat") {
		t.Errorf("turn.patch shows a file the pull brought as the turn's:\n%s", own)
	}
}

// A file git-lfs keeps that the pull brought and the agent then edited is the turn's: its contents are no longer what the pointer
// names.
func TestAPulledFilteredFileTheAgentEditsIsTheTurns(t *testing.T) {
	dir, before := pullsAnLfsFile(t)
	write(t, filepath.Join(dir.WorkingFolder(), "big.dat"), "the agent's contents\n")
	must(t, runner.Diff(dir, before))
	if own := readOut(t, dir, runner.OwnPatch); !strings.Contains(own, "big.dat") {
		t.Errorf("turn.patch leaves out the agent's edit to a file a pull brought:\n%s", own)
	}
}

// A commit made in a linked worktree is logged in that worktree's own HEAD log, not the main one. Merging that branch with a
// fast-forward reads, in the main HEAD log, as a merge that moved onto commits the agent did not make, so the agent's own work,
// done this turn, is left out of turn.patch as if a pull had brought it.
func TestWorkCommittedInAWorktreeThisTurnStaysTheTurns(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, upstream)
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	wt := filepath.Join(t.TempDir(), "wt")
	gitIn(t, work, "", "worktree", "add", "--quiet", "-b", "feature", wt)
	write(t, filepath.Join(wt, "feature.txt"), "the agent's own feature\n")
	gitIn(t, wt, "", "add", "feature.txt")
	gitIn(t, wt, "", "commit", "--quiet", "-m", "feature")
	gitIn(t, work, "", "merge", "--quiet", "--ff-only", "feature")
	gitIn(t, work, "", "worktree", "remove", wt)
	must(t, runner.Diff(dir, before))
	own := readOut(t, dir, runner.OwnPatch)
	if strings.Contains(own, "pulled.txt") {
		t.Errorf("turn.patch holds what the pull brought:\n%s", own)
	}
	if !strings.Contains(own, "feature.txt") {
		t.Errorf("turn.patch leaves out the agent's own commit, made this turn in a worktree:\n%s", own)
	}
}

// The runner's temp folder has a name anyone can work out, in a temp folder everybody may write in. Somebody else on the host (an
// agent running as a user of its own) who makes that folder first is refused rightly, but then every later snapshot of every task
// fails, so no turn is recorded until somebody removes it by hand. A folder made afresh under a name nobody can foretell is not
// taken from the runner.
func TestAFolderPlantedAtTheRunnersTempNameDoesNotStopEveryRun(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	_, dir := upstreamAndClone(t)
	planted := filepath.Join(os.TempDir(), "gusto-runner-"+strconv.Itoa(os.Getuid()))
	must(t, os.Mkdir(planted, 0o777))
	must(t, os.Chmod(planted, 0o777))
	if _, err := runner.Snapshot(dir); err != nil {
		t.Errorf("a folder somebody else made at the runner's temp name stops the snapshot of every task: %v", err)
	}
}

// A pull that stops before committing (with a conflict, or --no-commit) is committed by `git commit`, whose HEAD log entry reads
// "commit (merge)", not "Merge made". Its merged parents are then only known from FETCH_HEAD, which the next fetch writes afresh, so
// what that pull brought becomes the turn's own.
func TestACommittedPullFromAnAddressStaysBroughtAfterAnotherFetch(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	gitIn(t, filepath.Dir(elsewhere), "", "clone", "--quiet", "--bare", upstream, elsewhere)
	other := filepath.Join(t.TempDir(), "other")
	gitIn(t, filepath.Dir(other), "", "clone", "--quiet", "--bare", upstream, other)
	upstreamMoves(t, upstream)
	gitIn(t, upstream, "", "push", "--quiet", elsewhere, "main")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "the agent's\n")
	gitIn(t, work, "", "add", "mine.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-commit", elsewhere, "main")
	gitIn(t, work, "", "commit", "--quiet", "--no-edit")
	gitIn(t, work, "", "fetch", "--quiet", other, "main")
	must(t, runner.Diff(dir, before))
	own, _ := readMaybe(dir.OutFile(runner.OwnPatch))
	whole := readOut(t, dir, "diff.patch")
	if own == "" && strings.Contains(whole, "pulled.txt") {
		t.Fatalf("no turn.patch was written, so the turn's changes are diff.patch, which holds what the pull brought:\n%s", whole)
	}
	if !strings.Contains(own, "mine.txt") || strings.Contains(own, "pulled.txt") {
		t.Errorf("turn.patch is wrong:\n%s", own)
	}
}

//go:build !windows

package runner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

// With a split index (core.splitIndex), the entries live in .git/sharedindex.<hash>, and .git/index holds only a link to it.
// trackedPaths reads .git/index alone, finds no entry, and an edit to a file tracked but ignored is left out of diff.patch.
func TestSplitIndexTrackedIgnoredEditIsRecorded(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	write(t, filepath.Join(upstream, ".gitignore"), "settings.local\n")
	write(t, filepath.Join(upstream, "settings.local"), "debug = false\n")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "add", "-f", ".gitignore", "settings.local")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "settings")
	work := dir.WorkingFolder()
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	gitIn(t, work, "", "update-index", "--split-index")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "settings.local"), "debug = true\n")
	must(t, runner.Diff(dir, before))
	if whole := readOut(t, dir, "diff.patch"); !strings.Contains(whole, "+debug = true") {
		t.Errorf("diff.patch leaves out the agent's edit to a tracked file in a split index:\n%q", whole)
	}
}

// A task with no repository starts in a `git init` folder with no commit. A file the agent stages with `git add -f` is tracked, but
// addTrackedIgnored returns at once when there is no head, so the agent's edit to it is in no patch.
func TestTrackedIgnoredFileInAnUnbornRepositoryIsRecorded(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	must(t, os.RemoveAll(work))
	must(t, os.MkdirAll(work, 0o755))
	gitIn(t, work, "", "init", "--quiet")
	write(t, filepath.Join(work, ".gitignore"), "*.local\n")
	write(t, filepath.Join(work, "settings.local"), "debug = false\n")
	gitIn(t, work, "", "add", "-f", ".gitignore", "settings.local")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "settings.local"), "debug = true\n")
	must(t, runner.Diff(dir, before))
	if whole := readOut(t, dir, "diff.patch"); !strings.Contains(whole, "+debug = true") {
		t.Errorf("diff.patch leaves out the agent's edit to a file it staged with add -f:\n%q", whole)
	}
}

// An agent that can write out/ leaves a folder, with a file in it, where turn.patch goes. Diff's os.Remove fails on it, and Diff
// returns before diff.patch is written: the turn keeps no record at all.
func TestAFolderAtTurnPatchDoesNotLoseTheRecord(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	must(t, os.MkdirAll(dir.OutFile(runner.OwnPatch), 0o755))
	write(t, filepath.Join(dir.OutFile(runner.OwnPatch), "x"), "x\n")
	if err := runner.Diff(dir, before); err != nil {
		t.Errorf("Diff failed, so the turn has no record: %v", err)
	}
	if _, err := os.Stat(dir.OutFile("diff.patch")); err != nil {
		t.Errorf("no diff.patch: %v", err)
	}
}

// An agent that can write out/ leaves a FIFO where diff.patch goes. writePatch opens it for writing, which waits for a reader that
// never comes: Diff never returns, past any deadline.
func TestAFifoAtDiffPatchDoesNotHoldDiff(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	must(t, mkfifo(dir.OutFile("diff.patch")))
	done := make(chan error, 1)
	go func() { done <- runner.Diff(dir, before) }()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		// Free the goroutine so the test binary can end.
		if f, err := os.OpenFile(dir.OutFile("diff.patch"), os.O_RDONLY, 0); err == nil {
			defer f.Close()
		}
		t.Fatal("Diff still waits on a FIFO at out/diff.patch after 20s")
	}
}

// An agent that can write out/ leaves out/diff.patch as a link to a file outside the task. writePatch opens it with O_TRUNC through
// the link, so the runner overwrites the file the link names with the patch.
func TestALinkAtDiffPatchIsNotWrittenThrough(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	victim := filepath.Join(t.TempDir(), "victim")
	write(t, victim, "not the runner's\n")
	must(t, os.Symlink(victim, dir.OutFile("diff.patch")))
	_ = runner.Diff(dir, before)
	text, err := os.ReadFile(victim)
	must(t, err)
	if string(text) != "not the runner's\n" {
		t.Errorf("the runner wrote through out/diff.patch into a file outside the task:\n%s", text)
	}
}

// A working folder whose repository has core.autocrlf=true (Git for Windows' default) holds CRLF files whose commits hold LF. The
// runner stages with no configuration, so its start tree differs from the head in every line of every file, and an ordinary
// fast-forward pull that changes shared.txt conflicts with that "change": the turn is not told apart, and the reader sees the
// pull's files as the turn's.
func TestPullWithAutocrlfIsToldApart(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	gitIn(t, work, "", "config", "core.autocrlf", "true")
	must(t, os.Remove(filepath.Join(work, "shared.txt")))
	must(t, os.Remove(filepath.Join(work, "gone.txt")))
	gitIn(t, work, "", "checkout", "--quiet", "--", ".")
	if text, _ := os.ReadFile(filepath.Join(work, "shared.txt")); !strings.Contains(string(text), "\r\n") {
		t.Fatalf("the checkout did not write CRLF: %q", text)
	}
	upstreamMoves(t, upstream)
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "own.txt"), "mine\r\n")
	must(t, runner.Diff(dir, before))
	own, err := readMaybe(dir.OutFile(runner.OwnPatch))
	if err != nil {
		t.Fatalf("no %s for an ordinary pull with core.autocrlf=true: the reader is shown diff.patch, the pull's files as the turn's",
			runner.OwnPatch)
	}
	if strings.Contains(own, "pulled.txt") || strings.Contains(own, "shared.txt") || !strings.Contains(own, "own.txt") {
		t.Errorf("the turn's patch is wrong:\n%s", own)
	}
}

// A sparse checkout whose index is split keeps its entries, and their skip-worktree marks, in the shared index: the files it leaves
// out are still told apart from the turn's deletions.
func TestSparseCheckoutWithASplitIndexIsToldApart(t *testing.T) {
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
	gitIn(t, work, "", "update-index", "--split-index")
	write(t, filepath.Join(upstream, "app", "pulled.txt"), "brought\n")
	write(t, filepath.Join(upstream, "other", "f.txt"), "other changed upstream\n")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "add", "-A")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "theirs")
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	gitIn(t, work, "", "update-index", "--split-index")
	write(t, filepath.Join(work, "app", "own.txt"), "mine\n")
	must(t, runner.Diff(dir, before))
	own, err := os.ReadFile(dir.OutFile(runner.OwnPatch))
	if err != nil {
		t.Fatalf("no turn.patch with a split index: %v", err)
	}
	if strings.Contains(string(own), "pulled.txt") || strings.Contains(string(own), "other/f.txt") || !strings.Contains(string(own), "own.txt") {
		t.Fatalf("turn.patch wrong:\n%s", own)
	}
}

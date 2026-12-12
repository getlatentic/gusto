package runner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

// A folder holding an empty .git is no repository to git, which stages its files. The runner takes it for a nested repository
// with no commit, and the agent's edit to a file in it is missing from diff.patch.
func TestEmptyDotGitHidesAnEditFromDiffPatch(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	must(t, os.MkdirAll(filepath.Join(work, "sub"), 0o755))
	write(t, filepath.Join(work, "sub", "a.txt"), "before\n")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "sub", "a.txt"), "edited by the turn\n")
	must(t, os.MkdirAll(filepath.Join(work, "sub", ".git"), 0o755))
	must(t, runner.Diff(dir, before))
	if patch := readOut(t, dir, "diff.patch"); !strings.Contains(patch, "edited by the turn") {
		t.Fatalf("diff.patch lacks the edit to sub/a.txt:\n%s", patch)
	}
}

// A .git file that names no repository is no repository to git either, so the folder's files are the turn's.
func TestAGarbageDotGitFileIsAPlainFolder(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	must(t, os.MkdirAll(filepath.Join(work, "sub"), 0o755))
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "sub", "a.txt"), "made by the turn\n")
	write(t, filepath.Join(work, "sub", ".git"), "not a gitdir line\n")
	must(t, runner.Diff(dir, before))
	if patch := readOut(t, dir, "diff.patch"); !strings.Contains(patch, "made by the turn") {
		t.Fatalf("diff.patch lacks sub/a.txt:\n%s", patch)
	}
}

// A nested repository using the reftable ref format (git 2.45+, the default planned for git 3.0) names its branch in reftable/,
// which the runner does not read: its gitlink is left out of diff.patch, where git add records it.
func TestNestedReftableRepositoryIsMissingFromDiffPatch(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	sub := filepath.Join(work, "sub")
	must(t, os.MkdirAll(sub, 0o755))
	gitIn(t, sub, "", "init", "--quiet", "--ref-format=reftable")
	write(t, filepath.Join(sub, "a"), "a\n")
	gitIn(t, sub, "2026-01-01T00:00:00Z", "add", "a")
	gitIn(t, sub, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "a")
	must(t, runner.Diff(dir, before))
	if patch := readOut(t, dir, "diff.patch"); !strings.Contains(patch, "Subproject commit") {
		t.Fatalf("diff.patch lacks the nested repository's gitlink:\n%s", patch)
	}
}

// A working folder whose repository uses reftable never gets turn.patch: the runner reads no head, so a pull's changes are all
// shown as the turn's.
func TestReftableRepositoryThatPullsIsNotToldApart(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	must(t, os.RemoveAll(work))
	gitIn(t, filepath.Dir(work), "", "clone", "--quiet", "--no-hardlinks", "--ref-format=reftable", upstream, filepath.Base(work))
	upstreamMoves(t, upstream)
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--no-rebase")
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	must(t, runner.Diff(dir, before))
	if _, err := os.Stat(dir.OutFile(runner.OwnPatch)); err != nil {
		t.Fatalf("no turn.patch for a pull: %v", err)
	}
}

// A linked worktree the agent adds inside the working folder keeps its branch in the main repository's refs (its commondir),
// which the runner does not follow: the worktree's gitlink is left out of diff.patch, where git add records it.
func TestNestedLinkedWorktreeIsMissingFromDiffPatch(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "worktree", "add", "--quiet", "-b", "side", "wt")
	write(t, filepath.Join(work, "wt", "side.txt"), "side\n")
	gitIn(t, filepath.Join(work, "wt"), "2026-01-01T00:00:00Z", "add", "side.txt")
	gitIn(t, filepath.Join(work, "wt"), "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "side")
	must(t, runner.Diff(dir, before))
	if patch := readOut(t, dir, "diff.patch"); !strings.Contains(patch, "Subproject commit") {
		t.Fatalf("diff.patch lacks the worktree's gitlink:\n%s", patch)
	}
}

// Telling the turn's changes apart asks check-ignore about each file the start's commit has and the runner's tree lacks. Files
// committed under a folder that is now a nested repository are such files, and check-ignore opens that repository's .gitignore,
// which the scan never looked at: a FIFO there holds the turn until the 10-minute deadline.
func TestFifoIgnoreFileInANestedRepositoryHoldsTheTurn(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(upstream, "sub-file"), "x\n")
	must(t, os.MkdirAll(filepath.Join(work, "sub"), 0o755))
	write(t, filepath.Join(work, "sub", "tracked.txt"), "tracked by the top repository\n")
	gitIn(t, work, "2026-01-01T00:00:00Z", "add", "sub/tracked.txt")
	gitIn(t, work, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "sub")
	gitIn(t, filepath.Join(work, "sub"), "", "init", "--quiet")
	gitIn(t, filepath.Join(work, "sub"), "2026-01-01T00:00:00Z", "commit", "--quiet", "--allow-empty", "-m", "n")
	upstreamMoves(t, upstream)
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit")
	fifo := filepath.Join(work, "sub", ".gitignore")
	if err := mkfifo(fifo); err != nil {
		t.Skip("no FIFOs here:", err)
	}
	done := make(chan error, 1)
	go func() { done <- runner.Diff(dir, before) }()
	select {
	case err := <-done:
		must(t, err)
	case <-time.After(20 * time.Second):
		for i := 0; i < 50; i++ {
			if f, err := os.OpenFile(fifo, os.O_WRONLY|syscallNonblock, 0); err == nil {
				f.Close()
			}
			select {
			case <-done:
				i = 50
			case <-time.After(100 * time.Millisecond):
			}
		}
		t.Fatal("the turn was still held after 20s by a FIFO .gitignore inside a nested repository")
	}
}

package runner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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

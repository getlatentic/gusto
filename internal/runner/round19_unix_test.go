//go:build !windows

package runner_test

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

// R19A: the agent commits in a linked worktree it made this turn, fast-forwards its main branch onto that commit, and cleans up
// the worktree. The worktree's HEAD log, the only log that said the agent made the commit, goes with it, so the local merge's
// "Fast-forward" entry makes the agent's own commit read as fetched, and turn.patch leaves its file out.
func TestOwnWorktreeCommitMergedAfterTheWorktreeIsRemovedStaysTheTurns(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	worktree := filepath.Join(t.TempDir(), "wt")
	gitIn(t, work, "", "worktree", "add", "--quiet", "--detach", worktree)
	write(t, filepath.Join(worktree, "own.txt"), "mine\n")
	gitIn(t, worktree, "", "add", "own.txt")
	gitIn(t, worktree, "", "commit", "--quiet", "-m", "mine")
	made, err := exec.Command("git", "-C", worktree, "rev-parse", "HEAD").Output()
	must(t, err)
	gitIn(t, work, "", "worktree", "remove", worktree)
	gitIn(t, work, "", "merge", "--quiet", "--ff-only", strings.TrimSpace(string(made)))
	write(t, filepath.Join(work, "also.txt"), "x\n")
	must(t, runner.Diff(dir, before))
	own, _ := readMaybe(dir.OutFile(runner.OwnPatch))
	if own != "" && !strings.Contains(own, "own.txt") {
		t.Errorf("turn.patch hides own.txt, which the agent wrote and committed this turn:\n%s", own)
	}
}

// R19B: an earlier turn committed an edit to shared.txt; upstream edited the same line. This turn pulls, resolves the conflict
// and commits the merge. The runner's base merge conflicts the same way, ownPatch fails, no turn.patch is written, and the web
// falls back to diff.patch, which shows the pull's pulled.txt as the turn's.
func TestAPullThatConflictsWithAnEarlierTurnsCommitStillHasATurnPatch(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(work, "shared.txt"), "one\ntwo\nthree by an earlier turn\n")
	gitIn(t, work, "", "commit", "--quiet", "-am", "earlier turn")
	write(t, filepath.Join(upstream, "pulled.txt"), "from upstream\n")
	write(t, filepath.Join(upstream, "shared.txt"), "one\ntwo\nthree upstream\n")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "add", "-A")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "theirs")
	before, err := runner.Snapshot(dir)
	must(t, err)
	pull := exec.Command("git", "-C", work, "-c", "user.name=x", "-c", "user.email=x@example.com", "pull", "--quiet", "--no-rebase")
	if pull.Run() == nil {
		t.Fatal("the pull was meant to conflict")
	}
	write(t, filepath.Join(work, "shared.txt"), "one\ntwo\nthree resolved by the agent\n")
	gitIn(t, work, "", "add", "shared.txt")
	gitIn(t, work, "", "commit", "--quiet", "--no-edit")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	must(t, runner.Diff(dir, before))
	own, err := readMaybe(dir.OutFile(runner.OwnPatch))
	if err != nil {
		t.Fatalf("no turn.patch, so the reader is shown diff.patch, with the pull's pulled.txt, as the turn's: %v\n%s", err,
			readOut(t, dir, "diff.patch"))
	}
	if !strings.Contains(own, "own.txt") || strings.Contains(own, "pulled.txt") {
		t.Errorf("the turn's patch is wrong:\n%s", own)
	}
}

// The agent's resolution of a pull that conflicted is taken in with the pull, but an edit it makes to the file after committing the
// merge is the turn's own.
func TestAnEditAfterResolvingAConflictedPullIsTheTurns(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(work, "shared.txt"), "one\ntwo\nthree by an earlier turn\n")
	gitIn(t, work, "", "commit", "--quiet", "-am", "earlier turn")
	write(t, filepath.Join(upstream, "shared.txt"), "one\ntwo\nthree upstream\n")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-am", "theirs")
	before, err := runner.Snapshot(dir)
	must(t, err)
	pull := exec.Command("git", "-C", work, "-c", "user.name=x", "-c", "user.email=x@example.com", "pull", "--quiet", "--no-rebase")
	if pull.Run() == nil {
		t.Fatal("the pull was meant to conflict")
	}
	write(t, filepath.Join(work, "shared.txt"), "one\ntwo\nthree resolved\n")
	gitIn(t, work, "", "add", "shared.txt")
	gitIn(t, work, "", "commit", "--quiet", "--no-edit")
	write(t, filepath.Join(work, "shared.txt"), "ONE edited after\ntwo\nthree resolved\n")
	must(t, runner.Diff(dir, before))
	own, err := readMaybe(dir.OutFile(runner.OwnPatch))
	if err != nil || !strings.Contains(own, "+ONE edited after") || strings.Contains(own, "+three resolved") {
		t.Errorf("the turn's patch should hold the edit after the merge alone (%v):\n%s", err, own)
	}
}

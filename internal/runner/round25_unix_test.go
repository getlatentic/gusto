//go:build !windows

package runner_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

// A reflog expiry during the turn (git gc, or an auto gc) drops old entries and rewrites the HEAD log, no shorter than it was. The
// turn's entries are found after the entry the log ended in at the start, so the agent's own pushed commit stays the turn's.
func TestReflogExpiryHidesTheAgentsPushedCommit(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	// An earlier turn, long ago: its reflog entry is older than gc's 90 days. Its subject is as long as the turn's commit's.
	write(t, filepath.Join(work, "old.txt"), "old\n")
	gitIn(t, work, "2025-01-01T00:00:00Z", "add", "old.txt")
	gitIn(t, work, "2025-01-01T00:00:00Z", "commit", "--quiet", "-m", "olds")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "own.txt"), "written by the agent\n")
	gitIn(t, work, "", "add", "own.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	gitIn(t, work, "", "push", "--quiet", "origin", "HEAD:agent-work")
	gitIn(t, work, "", "gc", "--quiet")
	must(t, runner.Diff(dir, before))
	if own, err := readMaybe(dir.OutFile(runner.OwnPatch)); err == nil && !strings.Contains(own, "own.txt") {
		t.Errorf("turn.patch hides the agent's own pushed commit:\n%q", own)
	}
}

// The agent works on a branch in a linked worktree, removes the worktree, merges the branch with a merge commit and deletes the
// branch, as a finished feature branch is. Its commit was logged only in the worktree's HEAD log and the branch's log, both gone;
// a merge of a local branch took in the agent's own work, so it stays the turn's.
func TestWorktreeBranchMergedNoFFAndDeletedStaysTheTurns(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	worktree := filepath.Join(t.TempDir(), "wt")
	gitIn(t, work, "", "worktree", "add", "--quiet", "-b", "feat", worktree)
	write(t, filepath.Join(worktree, "own.txt"), "mine\n")
	gitIn(t, worktree, "", "add", "own.txt")
	gitIn(t, worktree, "", "commit", "--quiet", "-m", "mine")
	gitIn(t, work, "", "worktree", "remove", worktree)
	gitIn(t, work, "", "merge", "--quiet", "--no-ff", "--no-edit", "feat")
	gitIn(t, work, "", "branch", "--quiet", "-D", "feat")
	must(t, runner.Diff(dir, before))
	if own, err := readMaybe(dir.OutFile(runner.OwnPatch)); err == nil && !strings.Contains(own, "own.txt") {
		t.Errorf("turn.patch hides own.txt, which the agent wrote and committed this turn:\n%q", own)
	}
}

// The agent fetches a branch from an address, as a pull does, and fast-forwards onto it with `git merge FETCH_HEAD`, which git logs
// by the commit's name. While FETCH_HEAD names that commit, what the merge brought is not the turn's.
func TestFetchFromAnAddressThenMergeIsBrought(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	gitIn(t, filepath.Dir(elsewhere), "", "clone", "--quiet", "--bare", upstream, elsewhere)
	upstreamMoves(t, upstream)
	gitIn(t, upstream, "", "push", "--quiet", elsewhere, "main")
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "fetch", "--quiet", elsewhere, "main")
	gitIn(t, work, "", "merge", "--quiet", "--ff-only", "FETCH_HEAD")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	must(t, runner.Diff(dir, before))
	own := readOut(t, dir, runner.OwnPatch)
	if strings.Contains(own, "pulled.txt") || !strings.Contains(own, "own.txt") {
		t.Errorf("turn.patch holds what the fetch and merge brought, or not the agent's file:\n%s", own)
	}
}

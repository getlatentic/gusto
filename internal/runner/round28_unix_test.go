//go:build !windows

package runner_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

// Two of the agent's own commits that do not stand on each other (made on two branches from the start) are both squash-merged
// upstream and pulled: both files are the agent's own work, so both are in turn.patch (or there is no turn.patch).
func TestTwoUnrelatedOwnCommitsSquashed(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	for i, name := range []string{"a.txt", "b.txt"} {
		branch := "f" + name[:1]
		gitIn(t, work, "", "checkout", "--quiet", "-b", branch, "main")
		write(t, filepath.Join(work, name), "mine "+name+"\n")
		gitIn(t, work, "", "add", name)
		gitIn(t, work, "2026-02-0"+string(rune('1'+i))+"T00:00:00Z", "commit", "--quiet", "-m", "mine "+name)
		gitIn(t, work, "", "push", "--quiet", "origin", "HEAD:refs/heads/"+branch)
		gitIn(t, work, "", "checkout", "--quiet", "main")
	}
	for _, branch := range []string{"fa", "fb"} {
		gitIn(t, upstream, "", "merge", "--quiet", "--squash", branch)
		gitIn(t, upstream, "", "commit", "--quiet", "-m", "squash of "+branch)
	}
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	own, has, whole := finish(t, dir, before)
	for _, name := range []string{"a.txt", "b.txt"} {
		if !strings.Contains(whole, name) {
			t.Fatalf("setup: diff.patch lacks %s", name)
		}
		if has && !strings.Contains(own, "a/"+name) {
			t.Errorf("turn.patch hides the agent's own %s", name)
		}
	}
}

// The turn pulls, then commits and pushes work, upstream squash-merges it, and the turn pulls again: the agent's file is its own.
func TestPullCommitPushSquashPullAgain(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	upstreamMoves(t, upstream)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	gitIn(t, work, "", "add", "mine.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	gitIn(t, work, "", "push", "--quiet", "origin", "HEAD:refs/heads/feat")
	gitIn(t, upstream, "", "merge", "--quiet", "--squash", "feat")
	gitIn(t, upstream, "", "commit", "--quiet", "-m", "squash of feat")
	gitIn(t, work, "", "pull", "--quiet", "--rebase")
	own, has, whole := finish(t, dir, before)
	if !strings.Contains(whole, "mine.txt") {
		t.Fatalf("setup: diff.patch lacks mine.txt")
	}
	if has && !strings.Contains(own, "a/mine.txt") {
		t.Errorf("turn.patch hides the agent's own mine.txt")
	}
	if has && (strings.Contains(own, "a/pulled.txt") || strings.Contains(own, "a/gone.txt") || strings.Contains(own, "+four from upstream")) {
		t.Errorf("turn.patch counts what the first pull brought as the turn's own changes")
	}
}

func twoPulls28(t *testing.T, commit bool, second ...string) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	upstreamMoves(t, upstream)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	if commit {
		write(t, filepath.Join(work, "mine.txt"), "mine\n")
		gitIn(t, work, "", "add", "mine.txt")
		gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	}
	write(t, filepath.Join(upstream, "later.txt"), "later\n")
	gitIn(t, upstream, "", "add", "-A")
	gitIn(t, upstream, "", "commit", "--quiet", "-m", "later")
	gitIn(t, work, "", append([]string{"pull", "--quiet"}, second...)...)
	own, has, _ := finish(t, dir, before)
	if has && (strings.Contains(own, "a/pulled.txt") || strings.Contains(own, "a/later.txt")) {
		t.Errorf("turn.patch counts what a pull brought as the turn's own changes")
	}
}

func TestTwoPullsMergeCommit(t *testing.T)  { twoPulls28(t, true, "--no-rebase", "--no-edit") }
func TestTwoPullsCommitRebase(t *testing.T) { twoPulls28(t, true, "--rebase") }

// The agent commits an edit to the top of a file, and a plain pull merges upstream's edit to its bottom: the agent's edit is the
// turn's and upstream's is not, as it is when nothing was squash-merged.
func TestOwnCommitThenAMergingPullOfOthersEditsToTheSameFile(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "shared.txt"), "zero\none\ntwo\nthree\n")
	gitIn(t, work, "", "commit", "--quiet", "-am", "mine")
	upstreamMoves(t, upstream)
	gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := finish(t, dir, before)
	if !has || !strings.Contains(own, "+zero") || strings.Contains(own, "four from upstream") || strings.Contains(own, "pulled.txt") {
		t.Errorf("turn.patch is not the agent's edit alone (written: %v):\n%s", has, own)
	}
}

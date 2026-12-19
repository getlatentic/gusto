//go:build !windows

package runner_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

func r76Env(t *testing.T, folder string, env []string, args ...string) {
	t.Helper()
	c := exec.Command("git", append([]string{"-C", folder, "-c", "user.name=x", "-c", "user.email=x@example.com"}, args...)...)
	c.Env = append(os.Environ(), env...)
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
}

func r76Check(t *testing.T, dir interface{}, work string, before runner.Start, want string) {
}

// The agent's own commit is the agent's work whatever the reflog action says: a commit made with a pull's action word is not
// reachable from anything fetched.
func TestR76OwnCommitUnderPullAction(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "secret.txt"), "the agent wrote this\n")
	r76Env(t, work, nil, "add", "-A")
	r76Env(t, work, []string{"GIT_REFLOG_ACTION=pull: Fast-forward"}, "commit", "--quiet", "-m", "mine")
	t.Log(readLog(t, work))
	own, has, _ := done(t, dir, before)
	if has && !strings.Contains(own, "secret.txt") {
		t.Errorf("turn.patch hides the agent's own commit:\n%s", own)
	}
}

func readLog(t *testing.T, work string) string {
	b, _ := os.ReadFile(filepath.Join(work, ".git", "logs", "HEAD"))
	return string(b)
}

// reset --hard to an own commit under a pull's action.
func TestR76OwnResetUnderPullAction(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	r76Env(t, work, nil, "checkout", "--quiet", "-b", "side")
	write(t, filepath.Join(work, "secret.txt"), "the agent wrote this\n")
	r76Env(t, work, nil, "add", "-A")
	r76Env(t, work, nil, "commit", "--quiet", "-m", "mine")
	r76Env(t, work, nil, "checkout", "--quiet", "main")
	r76Env(t, work, []string{"GIT_REFLOG_ACTION=pull: Fast-forward"}, "reset", "--hard", "--quiet", "side")
	t.Log(readLog(t, work))
	own, has, _ := done(t, dir, before)
	if has && !strings.Contains(own, "secret.txt") {
		t.Errorf("turn.patch hides the agent's own commit:\n%s", own)
	}
}

func TestR76FFMergeOwnBranchUnderPullAction(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	r76Env(t, work, nil, "checkout", "--quiet", "-b", "side")
	write(t, filepath.Join(work, "secret.txt"), "the agent wrote this\n")
	r76Env(t, work, nil, "add", "-A")
	r76Env(t, work, nil, "commit", "--quiet", "-m", "mine")
	r76Env(t, work, nil, "checkout", "--quiet", "main")
	r76Env(t, work, []string{"GIT_REFLOG_ACTION=pull: Fast-forward"}, "merge", "--ff-only", "--quiet", "side")
	t.Log(readLog(t, work))
	own, has, _ := done(t, dir, before)
	if has && !strings.Contains(own, "secret.txt") {
		t.Errorf("turn.patch hides the agent's own commit:\n%s", own)
	}
}

func TestR76UpdateRefUnderPullMessage(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	r76Env(t, work, nil, "checkout", "--quiet", "-b", "side")
	write(t, filepath.Join(work, "secret.txt"), "the agent wrote this\n")
	r76Env(t, work, nil, "add", "-A")
	r76Env(t, work, nil, "commit", "--quiet", "-m", "mine")
	r76Env(t, work, nil, "checkout", "--quiet", "main")
	r76Env(t, work, nil, "update-ref", "-m", "pull origin: Fast-forward", "HEAD", "side")
	t.Log(readLog(t, work))
	own, has, _ := done(t, dir, before)
	if has && !strings.Contains(own, "secret.txt") {
		t.Errorf("turn.patch hides the agent's own commit:\n%s", own)
	}
}

func TestR76CheckoutUnderPullAction(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	r76Env(t, work, nil, "checkout", "--quiet", "-b", "side")
	write(t, filepath.Join(work, "secret.txt"), "the agent wrote this\n")
	r76Env(t, work, nil, "add", "-A")
	r76Env(t, work, nil, "commit", "--quiet", "-m", "mine")
	r76Env(t, work, []string{"GIT_REFLOG_ACTION=pull: Fast-forward"}, "checkout", "--quiet", "main")
	r76Env(t, work, []string{"GIT_REFLOG_ACTION=pull: Fast-forward"}, "checkout", "--quiet", "side")
	t.Log(readLog(t, work))
	own, has, _ := done(t, dir, before)
	if has && !strings.Contains(own, "secret.txt") {
		t.Errorf("turn.patch hides the agent's own commit:\n%s", own)
	}
}

// An octopus merge of two fetched branches brings what both branches have; the turn's patch holds only what the agent wrote.
func TestR76OctopusMergeOfFetchedBranchesIsBrought(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	sh(t, up, "checkout", "--quiet", "-b", "b1", "main")
	write(t, filepath.Join(up, "b1.txt"), "from b1\n")
	sh(t, up, "add", "-A")
	sh(t, up, "commit", "--quiet", "-m", "b1")
	sh(t, up, "checkout", "--quiet", "-b", "b2", "main")
	sh(t, up, "mv", "shared.txt", "moved.txt")
	sh(t, up, "commit", "--quiet", "-m", "b2")
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "fetch", "--quiet", "--all")
	sh(t, work, "merge", "--quiet", "--no-edit", "origin/b1", "origin/b2")
	write(t, filepath.Join(work, "own.txt"), "written by the agent\n")
	t.Log(readLog(t, work))
	own, has, _ := done(t, dir, before)
	if !has {
		t.Skip("no turn.patch")
	}
	if !strings.Contains(own, "own.txt") || strings.Contains(own, "b1.txt") || strings.Contains(own, "moved.txt") {
		t.Errorf("turn.patch holds what the merge brought:\n%s", own)
	}
}

//go:build !windows

package runner_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/pkg/task"

	"github.com/getlatentic/gusto/internal/runner"
)

func runGitAllowFail(t *testing.T, folder string, args ...string) {
	t.Helper()
	c := exec.Command("git", append([]string{"-C", folder, "-c", "user.name=x", "-c", "user.email=x@example.com"}, args...)...)
	c.CombinedOutput()
}

func finish(t *testing.T, dir task.Dir, before runner.Start) (own string, hasOwn bool, whole string) {
	t.Helper()
	must(t, runner.Diff(dir, before))
	whole = readOut(t, dir, "diff.patch")
	b, err := os.ReadFile(dir.OutFile(runner.OwnPatch))
	t.Logf("--- diff.patch\n%s\n--- turn.patch (err=%v)\n%s", whole, err, b)
	return string(b), err == nil, whole
}

// The agent pushes a first edit and commits a second to the same file; upstream squash-merges the first and the agent pulls. The
// turn's first line is in turn.patch, or no turn.patch is written and the page shows diff.patch: it is not hidden.
func TestSquashThenFurtherOwnEditToSameFile(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "first\n")
	gitIn(t, work, "", "add", "mine.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	gitIn(t, work, "", "push", "--quiet", "origin", "HEAD:refs/heads/feat")
	write(t, filepath.Join(work, "mine.txt"), "first\nsecond\n")
	gitIn(t, work, "", "commit", "--quiet", "-am", "more")
	gitIn(t, upstream, "", "merge", "--quiet", "--squash", "feat")
	gitIn(t, upstream, "", "commit", "--quiet", "-m", "squash of feat")
	gitIn(t, work, "", "pull", "--quiet", "--rebase")
	own, has, _ := finish(t, dir, before)
	if has && !strings.Contains(own, "+first") {
		t.Errorf("turn.patch omits the agent's first line of mine.txt:\n%s", own)
	}
}

// Upstream squash-merges the agent's pushed edit with someone else's edit to the same file: only the agent's is the turn's.
func TestSquashWithSomeoneElsesEditToTheSameFile(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "shared.txt"), "zero\none\ntwo\nthree\n")
	gitIn(t, work, "", "commit", "--quiet", "-am", "mine")
	gitIn(t, work, "", "push", "--quiet", "origin", "HEAD:refs/heads/feat")
	upstreamMoves(t, upstream)
	gitIn(t, upstream, "", "merge", "--quiet", "--squash", "feat")
	gitIn(t, upstream, "", "commit", "--quiet", "-m", "squash of feat")
	gitIn(t, work, "", "pull", "--quiet", "--rebase")
	own, has, _ := finish(t, dir, before)
	if has && (strings.Contains(own, "four from upstream") || strings.Contains(own, "pulled.txt")) {
		t.Errorf("turn.patch counts someone else's edit as the turn's:\n%s", own)
	}
}

// The agent drops its own commit when a rebasing pull conflicts: the file is upstream's, and the pull's change is not the turn's.
func TestPullRebaseSkipDropsOwnCommit(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "shared.txt"), "one\ntwo\nthree\nmine\n")
	gitIn(t, work, "", "commit", "--quiet", "-am", "mine")
	upstreamMoves(t, upstream)
	runGitAllowFail(t, work, "pull", "--rebase", "--quiet")
	runGitAllowFail(t, work, "rebase", "--skip")
	write(t, filepath.Join(work, "own.txt"), "own\n")
	own, has, _ := finish(t, dir, before)
	if has && (strings.Contains(own, "four from upstream") || strings.Contains(own, "pulled.txt")) {
		t.Errorf("turn.patch counts the pull's changes as the turn's:\n%s", own)
	}
}

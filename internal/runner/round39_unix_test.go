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

// The agent commits mine.txt and pushes it, so a remote-tracking ref names its own commit. Whatever the HEAD log does not say the
// agent made is taken for a fetched, brought commit; with no usable log entry the turn's own file is left out of turn.patch, and
// an empty turn.patch is written beside a diff.patch that holds it. Either no turn.patch is written or it holds mine.txt.
func pushedOwnCommit(t *testing.T, prepare, commit func(t *testing.T, work string)) {
	t.Helper()
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	gitIn(t, up, "", "config", "receive.denyCurrentBranch", "ignore")
	prepare(t, work)
	before, err := runner.Snapshot(dir)
	must(t, err)
	commit(t, work)
	gitIn(t, work, "", "push", "--quiet", "origin", "HEAD:refs/heads/main")
	own, has, whole := finish(t, dir, before)
	if !strings.Contains(whole, "mine.txt") {
		t.Fatalf("diff.patch does not hold mine.txt:\n%s", whole)
	}
	if has && !strings.Contains(own, "mine.txt") {
		t.Errorf("turn.patch is written and leaves out the agent's own pushed file mine.txt:\n%q", own)
	}
}

// A repository that keeps no reflog (core.logAllRefUpdates=false, as `git clone -c core.logAllRefUpdates=false` makes) has no
// logs/HEAD at the start or the end, so logsCut says nothing was cut and no commit is known to be the agent's.
func TestNoReflogPushedOwnCommitIsNotHiddenFromTurnPatch(t *testing.T) {
	pushedOwnCommit(t, func(t *testing.T, work string) {
		// The clone's one log entry is removed, as a clone made with the setting has none.
		gitIn(t, work, "", "config", "core.logAllRefUpdates", "false")
		must(t, os.RemoveAll(filepath.Join(work, ".git", "logs")))
	}, func(t *testing.T, work string) {
		write(t, filepath.Join(work, "mine.txt"), "mine\n")
		gitIn(t, work, "", "add", "-A")
		gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	})
}

// `git update-ref` with no -m writes a HEAD log line with no tab and no message; logEntry drops it, so the commit made with
// commit-tree is never one the agent made.
func TestMessagelessReflogLinePushedOwnCommitIsNotHiddenFromTurnPatch(t *testing.T) {
	pushedOwnCommit(t, func(*testing.T, string) {}, func(t *testing.T, work string) {
		write(t, filepath.Join(work, "mine.txt"), "mine\n")
		gitIn(t, work, "", "add", "-A")
		tree, err := exec.Command("git", "-C", work, "write-tree").Output()
		must(t, err)
		made, err := exec.Command("git", "-C", work, "-c", "user.name=x", "-c", "user.email=x@x", "commit-tree", "-p", "HEAD", "-m", "mine",
			strings.TrimSpace(string(tree))).Output()
		must(t, err)
		gitIn(t, work, "", "update-ref", "HEAD", strings.TrimSpace(string(made)))
	})
}

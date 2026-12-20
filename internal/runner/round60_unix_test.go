//go:build !windows

package runner_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

// Upstream force-pushes away a commit the agent pulled in an earlier turn (it resets to before that commit and makes another one,
// which touches only other.txt), and the agent, which has a commit of its own on top, runs `git pull --rebase`. Git replays only the
// agent's commit, and the pull takes back what the dropped commit changed: pulled.txt goes, gone.txt returns, shared.txt loses a
// line. Those are the pull's changes, and turn.patch must not hold them. (The agent's commit is not in the turn's patch either way:
// the pull does not change its file.)
func TestR60PullRebaseOverADroppedCommitIsNotTheTurns(t *testing.T) {
	for _, when := range []string{"commit-before-the-turn", "commit-in-the-turn"} {
		t.Run(when, func(t *testing.T) {
			up, dir := upstreamAndClone(t)
			work := dir.WorkingFolder()
			upstreamMoves(t, up)
			sh(t, work, "pull", "--quiet", "--ff-only")
			commit := func() {
				write(t, filepath.Join(work, "mine.txt"), "mine\n")
				sh(t, work, "add", "-A")
				sh(t, work, "commit", "--quiet", "-m", "mine")
			}
			if when == "commit-before-the-turn" {
				commit()
			}
			sh(t, up, "reset", "--quiet", "--hard", "HEAD~1")
			write(t, filepath.Join(up, "other.txt"), "other\n")
			gitIn(t, up, "2026-01-03T00:00:00Z", "add", "-A")
			gitIn(t, up, "2026-01-03T00:00:00Z", "commit", "--quiet", "-m", "other")
			before, err := runner.Snapshot(dir)
			must(t, err)
			if when == "commit-in-the-turn" {
				commit()
			}
			sh(t, work, "pull", "--quiet", "--rebase")
			own, has, whole := done(t, dir, before)
			if !has {
				return
			}
			for _, pulled := range []string{"pulled.txt", "gone.txt", "four from upstream"} {
				if strings.Contains(own, pulled) {
					t.Errorf("turn.patch holds %q, which only the pull changed\nturn.patch:\n%s\ndiff.patch:\n%s", pulled, own, whole)
				}
			}
		})
	}
}

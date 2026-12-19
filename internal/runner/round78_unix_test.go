//go:build !windows

package runner_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

// An honest `git pull <path> main` writes the HEAD log message "pull <path> main: Fast-forward". When the folder's name holds
// "Fast-forward: " the message reads as a commit made under a pull's action, and the pull's files become the turn's.
func TestR78PullFromPathWithPullActionWords(t *testing.T) {
	for _, name := range []string{"plain", "Fast-forward: x"} {
		t.Run(name, func(t *testing.T) {
			up, dir := upstreamAndClone(t)
			work := dir.WorkingFolder()
			other := filepath.Join(t.TempDir(), name)
			gitIn(t, filepath.Dir(other), "", "clone", "--quiet", up, filepath.Base(other))
			write(t, filepath.Join(other, "pulled.txt"), "from the pull\n")
			gitIn(t, other, "2026-01-02T00:00:00Z", "add", "-A")
			gitIn(t, other, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "theirs")
			before, err := runner.Snapshot(dir)
			must(t, err)
			gitIn(t, work, "", "pull", "--quiet", other, "main")
			write(t, filepath.Join(work, "mine.txt"), "agent\n")
			gitIn(t, work, "", "add", "-A")
			gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
			own, has, _ := done(t, dir, before)
			t.Logf("has=%v\n%s", has, own)
			if has && strings.Contains(own, "pulled.txt") {
				t.Errorf("turn.patch counts the pull's file as the turn's:\n%s", own)
			}
		})
	}
}

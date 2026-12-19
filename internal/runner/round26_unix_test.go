//go:build !windows

package runner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

// The agent commits and pushes a branch; a reviewer squash-merges it upstream during the turn; the agent pulls.
// The agent's own new file is in turn.patch, though the squash commit the pull brought holds the same file.
func squashedOwnWork(t *testing.T, pull ...string) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	gitIn(t, work, "", "add", "mine.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	gitIn(t, work, "", "push", "--quiet", "origin", "HEAD:refs/heads/feat")
	gitIn(t, upstream, "", "merge", "--quiet", "--squash", "feat")
	gitIn(t, upstream, "", "commit", "--quiet", "-m", "squash of feat")
	gitIn(t, work, "", append([]string{"pull", "--quiet"}, pull...)...)
	must(t, runner.Diff(dir, before))
	whole := readOut(t, dir, "diff.patch")
	if !strings.Contains(whole, "mine.txt") {
		t.Fatalf("setup: diff.patch lacks mine.txt:\n%s", whole)
	}
	own, err := os.ReadFile(dir.OutFile(runner.OwnPatch))
	if err == nil && !strings.Contains(string(own), "mine.txt") {
		t.Errorf("turn.patch exists but omits the agent's own mine.txt (the turn looks empty):\n%q", own)
	}
}

func TestSquashMergedOwnWorkRebasePull(t *testing.T) { squashedOwnWork(t, "--rebase") }
func TestSquashMergedOwnWorkMergePull(t *testing.T) {
	squashedOwnWork(t, "--no-rebase", "--no-edit")
}

//go:build !windows

package runner_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

// The agent commits a new file; the same change reaches upstream (a push taken by cherry-pick); the agent runs `git fetch`, or a
// `git pull --ff-only` that refuses, and nothing else. The working folder never took in anything, so turn.patch, when written,
// must hold the agent's file. It is written empty: the fetched copy is read as a squash merge the agent made.
func TestR51FetchOfTakenOwnCommit(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "own.txt"), "A-1\n")
	sh(t, work, "add", "-A")
	gitIn(t, work, "2026-03-02T00:00:00Z", "commit", "--quiet", "-m", "a")
	sh(t, up, "fetch", "--quiet", work, "HEAD")
	gitIn(t, up, "2026-03-03T00:00:00Z", "cherry-pick", "FETCH_HEAD")
	gitIn(t, work, "2026-03-04T00:00:00Z", "fetch", "--quiet")
	own, has, whole := done(t, dir, before)
	if has && !strings.Contains(own, "+A-1") {
		t.Errorf("turn.patch is written but lacks the agent's file; diff.patch has it:\nturn:\n%q\nwhole:\n%s", own, whole)
	}
}

//go:build !windows

package runner_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

// A pulled commit is fast-forwarded onto; the agent then makes a branch from the commit before it, commits there, returns, and
// rebases the pulled branch onto its own branch. The replayed pulled commit is what the pull brought, not the agent's change.
func TestR50RebaseOntoLocalBranchReplaysPulled(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "up1.txt"), "U-1\n")
	sh(t, up, "add", "-A")
	gitIn(t, up, "2026-03-02T00:00:00Z", "commit", "--quiet", "-m", "u")
	sh(t, work, "pull", "--quiet", "--ff-only")
	sh(t, work, "checkout", "--quiet", "-b", "lb", "HEAD~1")
	write(t, filepath.Join(work, "own.txt"), "A-1\n")
	sh(t, work, "add", "-A")
	gitIn(t, work, "2026-03-03T00:00:00Z", "commit", "--quiet", "-m", "lb")
	sh(t, work, "checkout", "--quiet", "-")
	gitIn(t, work, "2026-03-04T00:00:00Z", "rebase", "--quiet", "lb")
	own, has, whole := done(t, dir, before)
	if has && strings.Contains(own, "U-1") {
		t.Errorf("turn.patch shows the pulled line as the turn's:\n%s\nwhole:\n%s", own, whole)
	}
	if has && !strings.Contains(own, "A-1") {
		t.Errorf("turn.patch lacks the agent's line:\n%s", own)
	}
}

// r50gitCalls is how many times Diff ran git for a turn of n pulls that each rebase one own commit onto what upstream moved.
func r50gitCalls(t *testing.T, n int) int {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	for i := 0; i < n; i++ {
		write(t, filepath.Join(up, fmt.Sprintf("u%d.txt", i)), fmt.Sprintf("U-%d\n", i))
		sh(t, up, "add", "-A")
		gitIn(t, up, "2026-03-02T00:00:00Z", "commit", "--quiet", "-m", "u")
		write(t, filepath.Join(work, fmt.Sprintf("a%d.txt", i)), fmt.Sprintf("A-%d\n", i))
		sh(t, work, "add", "-A")
		gitIn(t, work, "2026-03-03T00:00:00Z", "commit", "--quiet", "-m", "a")
		sh(t, work, "pull", "--quiet", "--rebase")
	}
	real, err := exec.LookPath("git")
	must(t, err)
	bin, count := t.TempDir(), filepath.Join(t.TempDir(), "count")
	wrapper := fmt.Sprintf("#!/bin/sh\necho x >> %q\nexec %q \"$@\"\n", count, real)
	must(t, os.WriteFile(filepath.Join(bin, "git"), []byte(wrapper), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	own, has, _ := done(t, dir, before)
	if has && strings.Contains(own, "U-") {
		t.Errorf("turn.patch holds a pulled line (n=%d)", n)
	}
	data, _ := os.ReadFile(count)
	return strings.Count(string(data), "x")
}

// Diff's work grows with the length of the turn: six times the pulls must not cost near thirty-six times the git runs.
func TestR50RebasingPullsCostLinear(t *testing.T) {
	small, large := r50gitCalls(t, 4), r50gitCalls(t, 24)
	t.Logf("git runs: n=4 -> %d, n=24 -> %d (x%.1f)", small, large, float64(large)/float64(small))
	if float64(large) > 7*float64(small) {
		t.Errorf("6x the pulls cost %.1fx the git runs (%d -> %d): not linear", float64(large)/float64(small), small, large)
	}
}

// r50forgedLogCalls is how many times Diff ran git when the agent's HEAD log, which it can write, names n pulls and then n rebase
// starts, all of the commit the head is on.
func r50forgedLogCalls(t *testing.T, n int) int {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "up1.txt"), "U-1\n")
	sh(t, up, "add", "-A")
	gitIn(t, up, "2026-03-02T00:00:00Z", "commit", "--quiet", "-m", "u")
	sh(t, work, "pull", "--quiet", "--ff-only")
	logPath := filepath.Join(work, ".git", "logs", "HEAD")
	data, err := os.ReadFile(logPath)
	must(t, err)
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	last := lines[len(lines)-1]
	entry, _, _ := strings.Cut(last, "\t")
	forged := lines[:len(lines)-1]
	for i := 0; i < n; i++ {
		forged = append(forged, entry+"\tpull: Fast-forward")
	}
	for i := 0; i < n; i++ {
		forged = append(forged, entry+"\trebase (start): checkout main")
	}
	forged = append(forged, last)
	must(t, os.WriteFile(logPath, []byte(strings.Join(forged, "\n")+"\n"), 0o644))

	real, err := exec.LookPath("git")
	must(t, err)
	bin, count := t.TempDir(), filepath.Join(t.TempDir(), "count")
	wrapper := fmt.Sprintf("#!/bin/sh\necho x >> %q\nexec %q \"$@\"\n", count, real)
	must(t, os.WriteFile(filepath.Join(bin, "git"), []byte(wrapper), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	done(t, dir, before)
	counted, _ := os.ReadFile(count)
	return strings.Count(string(counted), "x")
}

// A HEAD log of many pulls and rebase starts costs git runs in proportion to its length, not to the product of pulls and rebases.
func TestR50ForgedLogCostLinear(t *testing.T) {
	small, large := r50forgedLogCalls(t, 5), r50forgedLogCalls(t, 15)
	t.Logf("git runs: n=5 -> %d, n=15 -> %d (x%.1f)", small, large, float64(large)/float64(small))
	if float64(large) > 4.5*float64(small) {
		t.Errorf("3x the entries cost %.1fx the git runs (%d -> %d): not linear", float64(large)/float64(small), small, large)
	}
}

//go:build !windows

package runner_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

func TestR62RefusedPullOverAnUntrackedFileIsNotTheTurnsDeletion(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "c1.txt"), "U-1\nU-2\n")
	sh(t, up, "add", "-A")
	gitIn(t, up, "2026-03-05T00:00:00Z", "commit", "--quiet", "-m", "u")
	write(t, filepath.Join(work, "c1.txt"), "A-1\nA-2\n")
	sh(t, work, "fetch", "--quiet")
	if r55Git(work, "", "merge", "--quiet", "origin/main") {
		t.Skip("git did not refuse")
	}
	own, has, whole := done(t, dir, before)
	if has && strings.Contains(own, "-U-1") {
		t.Errorf("turn.patch shows the turn removing a line it never had:\n%s\nwhole:\n%s", own, whole)
	}
}

func r62WorktreePull(t *testing.T, clash, merge bool) (own string, has bool, whole string) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "c1.txt"), "U-1\nU-2\n")
	sh(t, up, "add", "-A")
	gitIn(t, up, "2026-03-05T00:00:00Z", "commit", "--quiet", "-m", "u")
	if clash {
		write(t, filepath.Join(work, "c1.txt"), "A-1\nA-2\n")
	}
	wt := filepath.Join(t.TempDir(), "wt")
	sh(t, work, "worktree", "add", "--quiet", "-b", "wtb", wt)
	sh(t, wt, "pull", "--quiet", "--no-rebase", "--no-edit", "origin", "main")
	if merge {
		if r55Git(work, "", "merge", "--quiet", "--no-edit", "wtb") == clash {
			t.Fatalf("merge result %v with clash=%v", !clash, clash)
		}
	}
	return done(t, dir, before)
}

func TestR62RefusedMergeOfAWorktreePullIsNotTheTurnsRewrite(t *testing.T) {
	own, has, whole := r62WorktreePull(t, true, true)
	if has && strings.Contains(own, "-U-1") {
		t.Errorf("turn.patch shows the turn removing a line it never had:\n%s\nwhole:\n%s", own, whole)
	}
}

func TestR62UnmergedWorktreePullIsNotInTheTurn(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "c1.txt"), "U-1\nU-2\n")
	sh(t, up, "add", "-A")
	gitIn(t, up, "2026-03-05T00:00:00Z", "commit", "--quiet", "-m", "u")
	wt := filepath.Join(t.TempDir(), "wt")
	sh(t, work, "worktree", "add", "--quiet", "-b", "wtb", wt)
	sh(t, wt, "pull", "--quiet", "--no-rebase", "--no-edit", "origin", "main")
	write(t, filepath.Join(work, "own.txt"), "A-1\n")
	own, has, whole := done(t, dir, before)
	if has && (strings.Contains(own, "c1.txt") || strings.Contains(own, "U-1")) {
		t.Errorf("turn.patch mentions the file the worktree's pull brought:\n%s\nwhole:\n%s", own, whole)
	}
}

func TestR62WorktreePullWithoutMergeOverAnUntrackedFile(t *testing.T) {
	own, has, whole := r62WorktreePull(t, true, false)
	if has && strings.Contains(own, "-U-1") {
		t.Errorf("turn.patch shows the turn removing a line it never had:\n%s\nwhole:\n%s", own, whole)
	}
}

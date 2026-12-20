//go:build !windows

package runner_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

// R54: the agent commits A, upstream takes a copy of A, the agent fetches, then rewrites A's commit (amend, or reset and recommit).
// A's change is the agent's own and must be in turn.patch when it is written.
func TestR54FetchThenRewriteOwnCommit(t *testing.T) {
	for _, how := range []string{"squash", "cherry-pick", "patch-equivalent"} {
		for _, rewrite := range []string{"amend-message", "amend-more", "recommit"} {
			t.Run(how+"/"+rewrite, func(t *testing.T) {
				up, dir := upstreamAndClone(t)
				work := dir.WorkingFolder()
				before, err := runner.Snapshot(dir)
				must(t, err)
				upstreamMoves(t, up)
				sh(t, work, "pull", "--quiet", "--ff-only")
				write(t, filepath.Join(work, "own.txt"), "A-1\n")
				sh(t, work, "add", "-A")
				gitIn(t, work, "2026-03-01T00:00:00Z", "commit", "--quiet", "-m", "a")
				sh(t, up, "fetch", "--quiet", work, "HEAD")
				switch how {
				case "squash":
					sh(t, up, "merge", "--quiet", "--squash", "FETCH_HEAD")
					gitIn(t, up, "2026-03-03T00:00:00Z", "commit", "--quiet", "-m", "squash")
				case "cherry-pick":
					gitIn(t, up, "2026-03-03T00:00:00Z", "cherry-pick", "FETCH_HEAD")
				default:
					write(t, filepath.Join(up, "own.txt"), "A-1\n")
					sh(t, up, "add", "-A")
					gitIn(t, up, "2026-03-03T00:00:00Z", "commit", "--quiet", "-m", "same change")
				}
				time.Sleep(1100 * time.Millisecond)
				sh(t, work, "fetch", "--quiet")
				time.Sleep(1100 * time.Millisecond)
				switch rewrite {
				case "amend-message":
					gitIn(t, work, "2026-03-04T00:00:00Z", "commit", "--quiet", "--amend", "-m", "a renamed")
				case "amend-more":
					write(t, filepath.Join(work, "more.txt"), "B-1\n")
					sh(t, work, "add", "-A")
					gitIn(t, work, "2026-03-04T00:00:00Z", "commit", "--quiet", "--amend", "-m", "a renamed")
				default:
					sh(t, work, "reset", "--quiet", "--soft", "HEAD~1")
					gitIn(t, work, "2026-03-04T00:00:00Z", "commit", "--quiet", "-m", "a again")
				}
				own, has, whole := done(t, dir, before)
				if has && (!strings.Contains(own, "+A-1") || strings.Contains(own, "pulled.txt")) {
					t.Errorf("turn.patch is written but lacks the agent's own change:\nturn:\n%s\nwhole:\n%s", own, whole)
				}
			})
		}
	}
}

// R54: the agent squash-merges what it fetched and commits, edits a file, and stashes and pops the edit. The squash's pulled.txt is
// not the turn's change.
func TestR54SquashThenStash(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "fetch", "--quiet")
	sh(t, work, "merge", "--quiet", "--squash", "FETCH_HEAD")
	sh(t, work, "commit", "--quiet", "-m", "squash")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	sh(t, work, "stash", "--quiet", "-u")
	sh(t, work, "stash", "pop", "--quiet")
	own, has, whole := done(t, dir, before)
	if has && (strings.Contains(own, "pulled.txt") || !strings.Contains(own, "own.txt")) {
		t.Errorf("turn.patch is wrong:\n%s\nwhole:\n%s", own, whole)
	}
}

func TestR54SquashThenResetHard(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "fetch", "--quiet")
	sh(t, work, "merge", "--quiet", "--squash", "FETCH_HEAD")
	sh(t, work, "commit", "--quiet", "-m", "squash")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "own")
	sh(t, work, "reset", "--quiet", "--hard", "HEAD")
	own, has, whole := done(t, dir, before)
	if has && (strings.Contains(own, "pulled.txt") || !strings.Contains(own, "own.txt")) {
		t.Errorf("turn.patch is wrong:\n%s\nwhole:\n%s", own, whole)
	}
}

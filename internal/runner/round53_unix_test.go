//go:build !windows

package runner_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

// R53: the agent commits A, upstream takes a copy of A, the agent runs a plain fetch, then commits B. Neither commit came from the
// fetch, so turn.patch (when written) must hold both.
func TestR53FetchThenAnotherOwnCommit(t *testing.T) {
	for _, how := range []string{"squash", "cherry-pick", "patch-equivalent", "rebase-merge"} {
		for _, same := range []bool{false, true} {
			name := how
			if same {
				name += "/same-second"
			}
			t.Run(name, func(t *testing.T) {
				up, dir := upstreamAndClone(t)
				work := dir.WorkingFolder()
				if how == "rebase-merge" {
					upstreamMoves(t, up)
					sh(t, work, "pull", "--quiet", "--ff-only")
				}
				before, err := runner.Snapshot(dir)
				must(t, err)
				if how == "rebase-merge" {
					upstreamMoves2(t, up)
				}
				if same {
					startOfSecond()
				}
				write(t, filepath.Join(work, "own.txt"), "A-1\n")
				sh(t, work, "add", "-A")
				sh(t, work, "commit", "--quiet", "-m", "a")
				sh(t, up, "fetch", "--quiet", work, "HEAD")
				switch how {
				case "squash":
					sh(t, up, "merge", "--quiet", "--squash", "FETCH_HEAD")
					gitIn(t, up, "2026-03-03T00:00:00Z", "commit", "--quiet", "-m", "squash")
				case "cherry-pick", "rebase-merge":
					gitIn(t, up, "2026-03-03T00:00:00Z", "cherry-pick", "FETCH_HEAD")
				default:
					write(t, filepath.Join(up, "own.txt"), "A-1\n")
					sh(t, up, "add", "-A")
					gitIn(t, up, "2026-03-03T00:00:00Z", "commit", "--quiet", "-m", "same change")
				}
				if !same {
					time.Sleep(1100 * time.Millisecond)
				}
				sh(t, work, "fetch", "--quiet")
				if !same {
					time.Sleep(1100 * time.Millisecond)
				}
				write(t, filepath.Join(work, "other.txt"), "B-1\n")
				sh(t, work, "add", "-A")
				sh(t, work, "commit", "--quiet", "-m", "b")
				own, has, whole := done(t, dir, before)
				if has && (!strings.Contains(own, "+A-1") || !strings.Contains(own, "+B-1")) {
					t.Errorf("turn.patch is written but lacks an own commit:\nturn:\n%s\nwhole:\n%s", own, whole)
				}
			})
		}
	}
}

func upstreamMoves2(t *testing.T, up string) {
	write(t, filepath.Join(up, "later.txt"), "later\n")
	gitIn(t, up, "2026-01-03T00:00:00Z", "add", "-A")
	gitIn(t, up, "2026-01-03T00:00:00Z", "commit", "--quiet", "-m", "later")
}

// R53: a squash merge of a branch a fetch left as not-for-merge (a branch the current one does not follow).
func TestR53SquashOfOtherRemoteBranch(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	sh(t, up, "checkout", "--quiet", "-b", "feature")
	write(t, filepath.Join(up, "pulled.txt"), "from feature\n")
	gitIn(t, up, "2026-01-02T00:00:00Z", "add", "-A")
	gitIn(t, up, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "feat")
	sh(t, up, "checkout", "--quiet", "main")
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "fetch", "--quiet", "origin")
	sh(t, work, "merge", "--quiet", "--squash", "origin/feature")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "squash")
	own, has, whole := done(t, dir, before)
	if has && (strings.Contains(own, "pulled.txt") || !strings.Contains(own, "own.txt")) {
		t.Errorf("turn.patch is wrong:\n%s\nwhole:\n%s", own, whole)
	}
}

// R53: squash merge, commit and a gc in the second the fetch was made in.
func TestR53SquashThenGcSameSecond(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	startOfSecond()
	sh(t, work, "fetch", "--quiet")
	sh(t, work, "merge", "--quiet", "--squash", "FETCH_HEAD")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "squash")
	sh(t, work, "gc", "--quiet", "--prune=now")
	own, has, whole := done(t, dir, before)
	if has && (strings.Contains(own, "pulled.txt") || !strings.Contains(own, "own.txt")) {
		t.Errorf("turn.patch is wrong:\n%s\nwhole:\n%s", own, whole)
	}
}

//go:build !windows

package runner_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

// R56: the agent makes work on a local branch, cherry-picks it to main, upstream takes the same patch by cherry-pick, the agent pulls.
func TestR56OwnPickThenUpstreamTookIt(t *testing.T) {
	for _, after := range []string{"pull-merge", "pull-rebase", "merge-origin", "ff"} {
		for _, extra := range []string{"plain", "x", "edit-same-hunk"} {
			t.Run(after+"/"+extra, func(t *testing.T) {
				up, dir := upstreamAndClone(t)
				work := dir.WorkingFolder()
				before, err := runner.Snapshot(dir)
				must(t, err)
				sh(t, work, "checkout", "--quiet", "-b", "side")
				write(t, filepath.Join(work, "own.txt"), "agent wrote this\n")
				sh(t, work, "add", "-A")
				gitIn(t, work, "2026-02-01T00:00:00Z", "commit", "--quiet", "-m", "own work")
				sh(t, work, "checkout", "--quiet", "main")
				args := []string{"cherry-pick"}
				if extra == "x" {
					args = append(args, "-x")
				}
				args = append(args, "side")
				gitIn(t, work, "2026-02-02T00:00:00Z", args...)
				// upstream takes the same patch independently
				sh(t, up, "fetch", "--quiet", work, "side")
				gitIn(t, up, "2026-02-03T00:00:00Z", "cherry-pick", "FETCH_HEAD")
				if extra == "edit-same-hunk" {
					write(t, filepath.Join(work, "own.txt"), "agent wrote this\nand more\n")
				}
				sh(t, work, "fetch", "--quiet")
				switch after {
				case "pull-merge":
					gitIn(t, work, "2026-02-04T00:00:00Z", "pull", "--quiet", "--no-rebase", "--no-edit")
				case "pull-rebase":
					gitIn(t, work, "2026-02-04T00:00:00Z", "pull", "--quiet", "--rebase", "--autostash")
				case "merge-origin":
					gitIn(t, work, "2026-02-04T00:00:00Z", "merge", "--quiet", "--no-edit", "origin/main")
				case "ff":
					gitTry(work, "merge", "--quiet", "--ff-only", "origin/main")
				}
				own, has, whole := done(t, dir, before)
				if !has {
					t.Skipf("fallback")
				}
				if !strings.Contains(own, "own.txt") {
					t.Errorf("turn.patch lacks own.txt\nown:\n%s\nwhole:\n%s", own, whole)
				}
			})
		}
	}
}

// The agent independently makes the very change upstream brought: as a plain commit and as a cherry-pick from a side branch.
func TestR56IndependentSameChange(t *testing.T) {
	for _, how := range []string{"commit", "pick", "pick-x", "pick-n-commit"} {
		for _, pull := range []string{"merge", "rebase"} {
			t.Run(how+"/"+pull, func(t *testing.T) {
				up, dir := upstreamAndClone(t)
				work := dir.WorkingFolder()
				before, err := runner.Snapshot(dir)
				must(t, err)
				write(t, filepath.Join(up, "shared.txt"), "one\ntwo\nthree\nfour\n")
				sh(t, up, "add", "-A")
				gitIn(t, up, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "up four")
				change := func() {
					write(t, filepath.Join(work, "shared.txt"), "one\ntwo\nthree\nfour\n")
					sh(t, work, "add", "-A")
				}
				switch how {
				case "commit":
					change()
					gitIn(t, work, "2026-02-01T00:00:00Z", "commit", "--quiet", "-m", "mine four")
				default:
					sh(t, work, "checkout", "--quiet", "-b", "side")
					change()
					gitIn(t, work, "2026-02-01T00:00:00Z", "commit", "--quiet", "-m", "mine four")
					sh(t, work, "checkout", "--quiet", "main")
					args := map[string][]string{"pick": {"cherry-pick", "side"}, "pick-x": {"cherry-pick", "-x", "side"}, "pick-n-commit": {"cherry-pick", "-n", "side"}}[how]
					gitIn(t, work, "2026-02-02T00:00:00Z", args...)
					if how == "pick-n-commit" {
						gitIn(t, work, "2026-02-02T00:00:01Z", "commit", "--quiet", "-m", "picked by hand")
					}
				}
				sh(t, work, "fetch", "--quiet")
				if pull == "merge" {
					gitIn(t, work, "2026-02-04T00:00:00Z", "merge", "--quiet", "--no-edit", "origin/main")
				} else {
					gitIn(t, work, "2026-02-04T00:00:00Z", "rebase", "--quiet", "origin/main")
				}
				own, has, whole := done(t, dir, before)
				t.Logf("has=%v own:\n%s", has, own)
				_ = whole
			})
		}
	}
}

// The agent squash-merges what it fetched and commits it. Whether an earlier cherry-pick of the agent's own commit has the same
// subject as an upstream commit must not change what the turn shows: the squashed work is upstream's.
func TestR56SquashMergeWithRepeatedSubject(t *testing.T) {
	for _, subject := range []string{"theirs", "unrelated subject"} {
		t.Run(subject, func(t *testing.T) {
			up, dir := upstreamAndClone(t)
			work := dir.WorkingFolder()
			before, err := runner.Snapshot(dir)
			must(t, err)
			sh(t, work, "checkout", "--quiet", "-b", "side")
			write(t, filepath.Join(work, "own.txt"), "agent wrote this\n")
			sh(t, work, "add", "-A")
			gitIn(t, work, "2026-02-01T00:00:00Z", "commit", "--quiet", "-m", subject)
			sh(t, work, "checkout", "--quiet", "main")
			gitIn(t, work, "2026-02-02T00:00:00Z", "cherry-pick", "side")
			upstreamMoves(t, up) // its commit's subject is "theirs"
			sh(t, work, "fetch", "--quiet")
			sh(t, work, "merge", "--quiet", "--squash", "origin/main")
			sh(t, work, "commit", "--quiet", "-m", "take upstream")
			own, has, whole := done(t, dir, before)
			if has && strings.Contains(own, "pulled.txt") {
				t.Errorf("turn.patch holds what was squash-merged from upstream:\n%s\nwhole:\n%s", own, whole)
			}
			if has && !strings.Contains(own, "own.txt") {
				t.Errorf("turn.patch lacks own.txt:\n%s", own)
			}
		})
	}
}

func TestR56SquashControl(t *testing.T) {
	for _, mode := range []string{"commit", "pick"} {
		for _, subject := range []string{"theirs", "mine"} {
			t.Run(mode+"/"+subject, func(t *testing.T) {
				up, dir := upstreamAndClone(t)
				work := dir.WorkingFolder()
				before, err := runner.Snapshot(dir)
				must(t, err)
				// own work on its own file so nothing collides with upstream's
				if mode == "commit" {
					write(t, filepath.Join(work, "own.txt"), "agent wrote this\n")
					sh(t, work, "add", "-A")
					gitIn(t, work, "2026-02-01T00:00:00Z", "commit", "--quiet", "-m", subject)
				} else {
					sh(t, work, "checkout", "--quiet", "-b", "side")
					write(t, filepath.Join(work, "own.txt"), "agent wrote this\n")
					sh(t, work, "add", "-A")
					gitIn(t, work, "2026-02-01T00:00:00Z", "commit", "--quiet", "-m", subject)
					sh(t, work, "checkout", "--quiet", "main")
					gitIn(t, work, "2026-02-02T00:00:00Z", "cherry-pick", "side")
				}
				upstreamMoves(t, up)
				sh(t, work, "fetch", "--quiet")
				sh(t, work, "merge", "--quiet", "--squash", "origin/main")
				sh(t, work, "commit", "--quiet", "-m", "take upstream")
				own, has, whole := done(t, dir, before)
				t.Logf("has=%v\n%s", has, own)
				_ = whole
			})
		}
	}
}

func TestR56SquashBaseline(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	upstreamMoves(t, up)
	sh(t, work, "fetch", "--quiet")
	sh(t, work, "merge", "--quiet", "--squash", "origin/main")
	sh(t, work, "commit", "--quiet", "-m", "take upstream")
	write(t, filepath.Join(work, "own2.txt"), "later edit\n")
	own, has, _ := done(t, dir, before)
	t.Logf("has=%v\n%s", has, own)
}

func TestR56ManyPicksTime(t *testing.T) {
	for _, n := range []int{100, 300} {
		up, dir := upstreamAndClone(t)
		work := dir.WorkingFolder()
		before, err := runner.Snapshot(dir)
		must(t, err)
		sh(t, work, "checkout", "--quiet", "-b", "side")
		for i := 0; i < n; i++ {
			write0(t, filepath.Join(work, "f", fmt.Sprintf("own%d.txt", i)), "x\n")
			sh(t, work, "add", "-A")
			sh(t, work, "commit", "--quiet", "-m", "same subject")
		}
		sh(t, work, "checkout", "--quiet", "main")
		sh(t, work, "cherry-pick", "main..side")
		upstreamMoves(t, up)
		sh(t, work, "pull", "--quiet", "--no-rebase", "--no-edit")
		start := time.Now()
		own, has, _ := done(t, dir, before)
		t.Logf("n=%d Diff+read took %v has=%v len=%d", n, time.Since(start), has, len(own))
	}
}

// The agent commits on a side branch and cherry-picks the commit onto its parent's branch in the same second, which makes the very same
// commit (same tree, parent, author and committer time). Upstream then takes that commit; the agent merges or rebases it. The change is
// the agent's, as it is when the agent commits on the branch directly.
func TestR56PickMakesTheSameCommitUpstreamTakesIt(t *testing.T) {
	when := time.Now().Add(time.Hour).UTC().Format("2006-01-02T15:04:05Z")
	for _, direct := range []bool{true, false} {
		for _, after := range []string{"merge", "rebase"} {
			name := fmt.Sprintf("direct=%v/%s", direct, after)
			t.Run(name, func(t *testing.T) {
				up, dir := upstreamAndClone(t)
				work := dir.WorkingFolder()
				before, err := runner.Snapshot(dir)
				must(t, err)
				if direct {
					write(t, filepath.Join(work, "own.txt"), "agent wrote this\n")
					sh(t, work, "add", "-A")
					gitIn(t, work, when, "commit", "--quiet", "-m", "own work")
				} else {
					sh(t, work, "checkout", "--quiet", "-b", "side")
					write(t, filepath.Join(work, "own.txt"), "agent wrote this\n")
					sh(t, work, "add", "-A")
					gitIn(t, work, when, "commit", "--quiet", "-m", "own work")
					sh(t, work, "checkout", "--quiet", "main")
					gitIn(t, work, when, "cherry-pick", "side")
				}
				// upstream takes the commit by cherry-pick, and moves on
				sh(t, up, "fetch", "--quiet", work, "main")
				gitIn(t, up, "2026-02-03T00:00:00Z", "cherry-pick", "FETCH_HEAD")
				sh(t, work, "fetch", "--quiet")
				if after == "merge" {
					sh(t, work, "merge", "--quiet", "--no-edit", "origin/main")
				} else {
					sh(t, work, "rebase", "--quiet", "origin/main")
				}
				own, has, whole := done(t, dir, before)
				if has && !strings.Contains(own, "own.txt") {
					t.Errorf("turn.patch lacks the agent's own.txt\nown:\n%s\nwhole:\n%s", own, whole)
				}
			})
		}
	}
}

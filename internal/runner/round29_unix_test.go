//go:build !windows

package runner_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

// squashedPushed has the agent commit on feat, push it, upstream squash-merge it and then do more upstream, and ends with the
// agent's own steps. It returns turn.patch when one was written.
func squashedPushed(t *testing.T, commit func(work string), upstreamMore func(upstream string), end func(work string)) (string, bool) {
	t.Helper()
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "checkout", "--quiet", "-b", "feat")
	commit(work)
	gitIn(t, work, "", "push", "--quiet", "origin", "HEAD:refs/heads/feat")
	gitIn(t, upstream, "", "merge", "--quiet", "--squash", "feat")
	gitIn(t, upstream, "", "commit", "--quiet", "-m", "squash")
	upstreamMore(upstream)
	end(work)
	own, has, _ := finish(t, dir, before)
	return own, has
}

func squashedMine(t *testing.T, work, name string) {
	write(t, filepath.Join(work, name), "mine "+name+"\n")
	gitIn(t, work, "", "add", "-A")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine "+name)
}

func squashedFetched(t *testing.T, end func(work string)) {
	own, has := squashedPushed(t,
		func(w string) { squashedMine(t, w, "m1.txt") },
		func(u string) { upstreamMoves(t, u) },
		func(w string) { gitIn(t, w, "", "fetch", "--quiet"); end(w) })
	if has && !strings.Contains(own, "a/m1.txt") {
		t.Errorf("turn.patch hides the agent's own m1.txt:\n%q", own)
	}
}

// The agent's pushed work was squash-merged; the agent then moves its head onto the fetched squash commit by a command that is not a
// pull or merge, as a reset or a rebase: the work is the turn's, and is in turn.patch or there is none.
func TestResetHardToFetchedSquash(t *testing.T) {
	squashedFetched(t, func(w string) {
		gitIn(t, w, "", "checkout", "--quiet", "main")
		gitIn(t, w, "", "reset", "--quiet", "--hard", "origin/main")
	})
}
func TestCheckoutBToFetchedSquash(t *testing.T) {
	squashedFetched(t, func(w string) { gitIn(t, w, "", "checkout", "--quiet", "-B", "main", "origin/main") })
}
func TestRebaseOntoFetchedSquash(t *testing.T) {
	squashedFetched(t, func(w string) { gitIn(t, w, "", "rebase", "--quiet", "origin/main") })
}

// Two pushed commits edit one file; both are squash-merged and pulled. turn.patch must hold the whole of the agent's edit
// (+x and +y), or not be written.
func TestTwoPushedCommitsToOneFileSquashed(t *testing.T) {
	own, has := squashedPushed(t,
		func(w string) {
			write(t, filepath.Join(w, "shared.txt"), "one\ntwo\nthree\nx\n")
			gitIn(t, w, "", "commit", "--quiet", "-am", "c1")
			write(t, filepath.Join(w, "shared.txt"), "one\ntwo\nthree\nx\ny\n")
			gitIn(t, w, "", "commit", "--quiet", "-am", "c2")
		},
		func(string) {},
		func(w string) {
			gitIn(t, w, "", "checkout", "--quiet", "main")
			gitIn(t, w, "", "pull", "--quiet", "--ff-only")
		})
	if has && !(strings.Contains(own, "+x") && strings.Contains(own, "+y")) {
		t.Errorf("turn.patch holds part of the agent's edit only:\n%s", own)
	}
}

// The same with both commits changing one line.
func TestTwoPushedCommitsToOneLineSquashed(t *testing.T) {
	own, has := squashedPushed(t,
		func(w string) {
			write(t, filepath.Join(w, "shared.txt"), "ONE\ntwo\nthree\n")
			gitIn(t, w, "", "commit", "--quiet", "-am", "c1")
			write(t, filepath.Join(w, "shared.txt"), "UNO\ntwo\nthree\n")
			gitIn(t, w, "", "commit", "--quiet", "-am", "c2")
		},
		func(string) {},
		func(w string) {
			gitIn(t, w, "", "checkout", "--quiet", "main")
			gitIn(t, w, "", "pull", "--quiet", "--ff-only")
		})
	if has && !(strings.Contains(own, "-one") && strings.Contains(own, "+UNO")) {
		t.Errorf("turn.patch is not the agent's change from the original line:\n%s", own)
	}
}

// One pushed commit adds g.txt and f.txt; upstream squash-merges it and a reviewer then edits f.txt. The agent pulls. g.txt is the
// agent's, untouched by anyone: it is in turn.patch, or there is none.
func TestReviewerEditsOneFileOfASquashedCommit(t *testing.T) {
	own, has := squashedPushed(t,
		func(w string) {
			write(t, filepath.Join(w, "g.txt"), "g mine\n")
			write(t, filepath.Join(w, "f.txt"), "f mine\n")
			gitIn(t, w, "", "add", "-A")
			gitIn(t, w, "", "commit", "--quiet", "-m", "mine")
		},
		func(u string) {
			write(t, filepath.Join(u, "f.txt"), "f mine\nreviewer\n")
			gitIn(t, u, "", "commit", "--quiet", "-am", "tweak")
		},
		func(w string) {
			gitIn(t, w, "", "checkout", "--quiet", "main")
			gitIn(t, w, "", "pull", "--quiet", "--ff-only")
		})
	if has && !strings.Contains(own, "a/g.txt") {
		t.Errorf("turn.patch hides the agent's g.txt:\n%q", own)
	}
}

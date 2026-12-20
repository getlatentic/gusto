//go:build !windows

package runner_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

// startOfSecond waits for the start of a wall-clock second, so a few git commands run after it share that second.
func startOfSecond() {
	time.Sleep(time.Second - time.Duration(time.Now().Nanosecond()))
}

// squashPulled: the agent fetches and squash-merges upstream's work, commits (real clock). Then `again` runs. turn.patch, when
// written, must not hold the pull's pulled.txt as the turn's.
func squashThen(t *testing.T, when string, again func(t *testing.T, up, work string)) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "fetch", "--quiet")
	sh(t, work, "merge", "--quiet", "--squash", "FETCH_HEAD")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	sh(t, work, "add", "-A")
	gitIn(t, work, when, "commit", "--quiet", "-m", "squash")
	if again != nil {
		again(t, up, work)
	}
	own, has, whole := done(t, dir, before)
	if has && (strings.Contains(own, "pulled.txt") || !strings.Contains(own, "own.txt")) {
		t.Errorf("turn.patch is wrong:\n%s\nwhole:\n%s", own, whole)
	}
}

// Baseline: squash merge of fetched work, committed on the real clock.
func TestR52SquashBaseline(t *testing.T) { squashThen(t, "", nil) }

// The agent squash-merges what it fetched, commits, then fetches again (nothing new): FETCH_HEAD is rewritten later than the commit.
func TestR52SquashThenFetchAgain(t *testing.T) {
	squashThen(t, "", func(t *testing.T, up, work string) {
		time.Sleep(2100 * time.Millisecond)
		sh(t, work, "fetch", "--quiet")
	})
}

// The same squash merge, but the agent's committer date is set (as a reproducible-build script does): the log says the commit
// was made long before FETCH_HEAD was written.
func TestR52SquashWithCommitterDate(t *testing.T) { squashThen(t, "2026-03-02T00:00:00Z", nil) }

// The agent commits an own file; upstream takes a cherry-pick of it; the agent runs a plain fetch in the same second.
func TestR52FetchSameSecondAsCommit(t *testing.T) {
	for _, how := range []string{"cherry-pick", "squash", "patch-equivalent"} {
		t.Run(how, func(t *testing.T) {
			up, dir := upstreamAndClone(t)
			work := dir.WorkingFolder()
			before, err := runner.Snapshot(dir)
			must(t, err)
			startOfSecond()
			write(t, filepath.Join(work, "own.txt"), "A-1\n")
			sh(t, work, "add", "-A")
			sh(t, work, "commit", "--quiet", "-m", "a")
			sh(t, up, "fetch", "--quiet", work, "HEAD")
			switch how {
			case "cherry-pick":
				gitIn(t, up, "2026-03-03T00:00:00Z", "cherry-pick", "FETCH_HEAD")
			case "squash":
				sh(t, up, "merge", "--quiet", "--squash", "FETCH_HEAD")
				gitIn(t, up, "2026-03-03T00:00:00Z", "commit", "--quiet", "-m", "squash")
			default:
				write(t, filepath.Join(up, "own.txt"), "A-1\n")
				sh(t, up, "add", "-A")
				gitIn(t, up, "2026-03-03T00:00:00Z", "commit", "--quiet", "-m", "same change")
			}
			sh(t, work, "fetch", "--quiet")
			own, has, whole := done(t, dir, before)
			if has && !strings.Contains(own, "+A-1") {
				t.Errorf("turn.patch is written but lacks the agent's file:\nturn:\n%q\nwhole:\n%s", own, whole)
			}
		})
	}
}

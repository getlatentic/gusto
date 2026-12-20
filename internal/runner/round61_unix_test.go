//go:build !windows

package runner_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

// Upstream drops a commit the agent pulled in an earlier turn and the agent brings the rewrite in by each way git has. Whatever the
// way, turn.patch (when there is one) holds nothing that only the pull changed.
func r61DropOwn(t *testing.T, pullAfter string, extraAbove bool, upstreamMovesFirst bool) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	commit := func(n string) {
		write(t, filepath.Join(work, n), n+"\n")
		sh(t, work, "add", "-A")
		sh(t, work, "commit", "--quiet", "-m", n)
	}
	commit("a.txt")
	if extraAbove {
		commit("b.txt")
	}
	if upstreamMovesFirst {
		upstreamMoves(t, up)
		sh(t, work, "fetch", "--quiet")
	}
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "rebase", "--quiet", "--onto", "HEAD~"+map[bool]string{true: "2", false: "1"}[extraAbove], "HEAD~"+map[bool]string{true: "1", false: "0"}[extraAbove])
	if pullAfter != "" {
		sh(t, work, "pull", "--quiet", pullAfter)
	}
	own, has, whole := done(t, dir, before)
	if has && !strings.Contains(own, "a.txt") {
		t.Errorf("the agent dropped its own commit a.txt in this turn; turn.patch lacks it\nturn.patch:\n%s\ndiff.patch:\n%s", own, whole)
	}
}

func r61Seq(t *testing.T, verb string) string {
	// A script for GIT_SEQUENCE_EDITOR that drops (or keeps) the commit named "mine2".
	return verb
}

func r61ManyCommits(t *testing.T, n int) (up string, dirWork string, st runner.Start, secs float64) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	var sb strings.Builder
	for i := 0; i < n; i++ {
		body := fmt.Sprintf("line%d\n", i)
		fmt.Fprintf(&sb, "commit refs/heads/main\ncommitter x <x@example.com> %d +0000\ndata 2\nc\nfrom refs/heads/main^0\nM 100644 inline f%d.txt\ndata %d\n%s\n", 1800000000+i, i%50, len(body), body)
	}
	cmd := exec.Command("git", "-C", up, "fast-import", "--quiet")
	cmd.Stdin = strings.NewReader(sb.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	sh(t, up, "reset", "--quiet", "--hard", "main")
	write(t, filepath.Join(work, "mine0.txt"), "mine0\n")
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "--quiet", "-m", "mine0")
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "pull", "--quiet", "--rebase")
	start := time.Now()
	must(t, runner.Diff(dir, before))
	secs = time.Since(start).Seconds()
	t.Logf("n=%d Diff took %.1fs; turn.patch files %v", n, secs, listOf(func() string { b, _ := os.ReadFile(dir.OutFile(runner.OwnPatch)); return string(b) }()))
	return up, work, before, secs
}

func r61Up(t *testing.T, up, file, text, msg string) {
	write(t, filepath.Join(up, file), text)
	gitIn(t, up, "2026-01-05T00:00:00Z", "add", "-A")
	gitIn(t, up, "2026-01-05T00:00:00Z", "commit", "--quiet", "-m", msg)
}

// The turn pulls a commit and upstream's revert of it; upstream then drops the revert and adds another commit, and the agent rebases
// onto that (git replays the revert, which upstream no longer has). Nothing the agent wrote is in the turn, so turn.patch may not
// delete what the pull brought and the replayed revert took out again.
func TestR61ARevertTheRebaseReplaysIsThePullsNotTheTurns(t *testing.T) {
	// Two new files that are mostly alike, as v1 and v2 of a file are: git reads the second as the first moved.
	const up5Text, up7Text = "a\nb\nc\nd\ne\nf\ng\nh\nUP5\n", "a\nb\nc\nd\ne\nf\ng\nh\nUP7\n"
	for _, pull := range []string{"--ff-only", "--rebase", "--rebase=merges", "--no-rebase"} {
		for _, again := range []string{"fetch-rebase", "pull-rebase"} {
			t.Run(pull+"/"+again, func(t *testing.T) {
				up, dir := upstreamAndClone(t)
				work := dir.WorkingFolder()
				r61Up(t, up, "up5.txt", up5Text, "up5")
				sh(t, up, "revert", "--no-edit", "HEAD")
				before, err := runner.Snapshot(dir)
				must(t, err)
				sh(t, work, "pull", "--quiet", pull, "--no-edit")
				sh(t, up, "reset", "--quiet", "--hard", "HEAD~1")
				r61Up(t, up, "up7.txt", up7Text, "up7")
				if again == "fetch-rebase" {
					sh(t, work, "fetch", "--quiet")
					sh(t, work, "rebase", "--quiet", "origin/main")
				} else {
					sh(t, work, "pull", "--quiet", "--rebase")
				}
				own, has, whole := done(t, dir, before)
				if has && (strings.Contains(own, "UP5") || strings.Contains(own, "up5")) {
					t.Errorf("turn.patch holds up5, which only pulls brought or removed\nturn.patch:\n%s\ndiff.patch:\n%s", own, whole)
				}
			})
		}
	}
}

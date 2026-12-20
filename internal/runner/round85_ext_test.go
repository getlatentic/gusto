//go:build !windows

package runner_test

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

// A harness that ends leaving a process of its own running leaves nothing running once the run is over: the runner writes the record
// of the working folder, and a process that goes on writing there makes the record not what the folder holds. In a box the agent's
// processes are all ended; run as the runner's own user, the harness's own group is.
func TestReview85AProcessTheHarnessLeftRunningIsEndedWithTheRun(t *testing.T) {
	harnesses := t.TempDir()
	write(t, filepath.Join(harnesses, "leaves.json"), `{
  "name": "leaves",
  "program": "sh",
  "argv": ["-c", "sleep 40 >/dev/null 2>&1 & echo $! > child.pid; echo done"],
  "needs": "nothing",
  "stream": "plain"
}`)
	t.Setenv("GUSTO_HARNESSES", harnesses)
	dir := task.Dir(t.TempDir())
	if err := dir.Make(); err != nil {
		t.Fatal(err)
	}
	spec := task.Spec{Brief: "x", Repo: repo(t), Harness: "leaves", Budget: task.Budget{Turns: 1, Seconds: 120}}
	if err := spec.Write(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := runner.InsideContext(context.Background(), dir, runner.Place{}); err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(filepath.Join(dir.WorkingFolder(), "child.pid"))
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(text)))
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.Kill(pid, syscall.SIGKILL)
	deadline := time.Now().Add(3 * time.Second)
	for syscall.Kill(pid, 0) == nil {
		if time.Now().After(deadline) {
			t.Fatalf("process %d, which the harness left running, is still running after the run ended", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// r85fixup is a turn that pulls a commit of somebody else's and then folds the agent's own edit into it, by the way given.
func r85fixup(t *testing.T, fold func(t *testing.T, work string)) (own string, has bool, whole string) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(up, "theirs.txt"), "U-1\n")
	sh(t, up, "add", "-A")
	gitIn(t, up, "2026-03-05T00:00:00Z", "commit", "--quiet", "-m", "theirs")
	sh(t, work, "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "shared.txt"), "one\ntwo\nthree\nA-1\n")
	fold(t, work)
	return done(t, dir, before)
}

// An edit of the agent's folded into the commit a pull brought, by amend, leaves the pull's file out of the turn's own changes.
func TestReview85FoldingAnEditIntoAPulledCommitByAmendKeepsThePullOut(t *testing.T) {
	own, has, whole := r85fixup(t, func(t *testing.T, work string) {
		sh(t, work, "commit", "--quiet", "-a", "--amend", "--no-edit")
	})
	if has && strings.Contains(own, "U-1") {
		t.Errorf("turn.patch shows the pulled file as the turn's:\n%s\nwhole:\n%s", own, whole)
	}
}

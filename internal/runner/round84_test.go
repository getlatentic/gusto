//go:build !windows

package runner

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/getlatentic/gusto/pkg/harness"
	"github.com/getlatentic/gusto/pkg/task"
)

// agentThatLeavesAChild is an ACP agent that answers its prompt, then ends leaving a process of its own that holds its
// standard error open for the seconds given.
func agentThatLeavesAChild(seconds string) *exec.Cmd {
	script := `while IFS= read -r line; do
  id=$(printf '%s' "$line" | sed -n 's/.*"id":\([0-9]*\).*/\1/p')
  case "$line" in
    *'"initialize"'*) echo '{"jsonrpc":"2.0","id":'"$id"',"result":{"protocolVersion":1,"agentCapabilities":{},"authMethods":[]}}' ;;
    *'"session/new"'*) echo '{"jsonrpc":"2.0","id":'"$id"',"result":{"sessionId":"s1"}}' ;;
    *'"session/prompt"'*) echo '{"jsonrpc":"2.0","id":'"$id"',"result":{"stopReason":"end_turn"}}'; sleep ` + seconds + ` >&2 & exit 0 ;;
  esac
done`
	return exec.Command("sh", "-c", script)
}

// Once the turn is answered the harness is given hangUp to end and is killed after it; the runner then waits for its standard error to
// close, which a process the harness left behind holds open: the turn does not end while that process lives, which is until the
// budget, though the harness is gone.
func TestReview84AnAnsweredTurnDoesNotWaitForAProcessTheHarnessLeftBehind(t *testing.T) {
	dir := task.Dir(t.TempDir())
	if err := dir.Make(); err != nil {
		t.Fatal(err)
	}
	adapter, err := harness.Load("", "dsh")
	if err != nil {
		t.Fatal(err)
	}
	record, err := Open(dir, adapter)
	if err != nil {
		t.Fatal(err)
	}
	defer record.Close()
	started := time.Now()
	exit, err := converse(context.Background(), agentThatLeavesAChild("13"), t.TempDir(), task.Spec{Brief: "go"}, nil, "", record)
	took := time.Since(started)
	if err != nil || exit != 0 {
		t.Fatalf("the turn exited %d (%v), want 0", exit, err)
	}
	if took > 5*time.Second {
		t.Errorf("the answered turn took %v to end: the runner waited for a process the harness left holding its standard error", took)
	}
}

// A harness that ends leaving a process holding its output open ends its turn only when that process does: the lines are read until
// the pipes close, and the process is waited for after.
func TestReview84AStreamedTurnDoesNotWaitForAProcessTheHarnessLeftBehind(t *testing.T) {
	dir := task.Dir(t.TempDir())
	if err := dir.Make(); err != nil {
		t.Fatal(err)
	}
	record, err := Open(dir, harness.Adapter{Stream: harness.Plain})
	if err != nil {
		t.Fatal(err)
	}
	defer record.Close()
	command := exec.Command("sh", "-c", "sleep 13 & echo done")
	started := time.Now()
	exit, err := stream(context.Background(), command, record)
	took := time.Since(started)
	if err != nil || exit != 0 {
		t.Fatalf("the turn exited %d (%v), want 0", exit, err)
	}
	if took > 5*time.Second {
		t.Errorf("the harness ended at once and its turn took %v to end: the runner waited for a process it left holding its output", took)
	}
}

// A line the record cannot keep ends the stream with an error, and the two readers of the pipes, which wait to hand lines on, are
// left blocked for good with the harness's pipes unread.
func TestReview84AFailedRecordLeavesNoReadersBehind(t *testing.T) {
	dir := task.Dir(t.TempDir())
	if err := dir.Make(); err != nil {
		t.Fatal(err)
	}
	record, err := Open(dir, harness.Adapter{Stream: harness.Plain})
	if err != nil {
		t.Fatal(err)
	}
	record.raw.Close()
	defer record.Close()
	before := runtime.NumGoroutine()
	command := exec.Command("sh", "-c", "i=0; while [ $i -lt 2000 ]; do echo line $i; i=$((i+1)); done")
	if _, err := stream(context.Background(), command, record); err == nil {
		t.Fatal("a record that cannot be written did not fail the stream")
	}
	time.Sleep(500 * time.Millisecond)
	if left := runtime.NumGoroutine() - before; left > 0 {
		t.Errorf("%d goroutines are left blocked after the stream failed", left)
	}
}

// A check that ends leaving a process holding its output open is not over until that process is: the check's answer is known when
// it exits, and what it left running is ended by the caller after.
func TestReview84ACheckDoesNotWaitForAProcessItLeftBehind(t *testing.T) {
	dir := task.Dir(t.TempDir())
	if err := dir.Make(); err != nil {
		t.Fatal(err)
	}
	spec := task.Spec{Check: []string{"sh", "-c", "sleep 13 & exit 0"}}
	started := time.Now()
	verdict, err := checkWith(context.Background(), spec, dir, nil, nil, agent{})
	took := time.Since(started)
	if err != nil || !verdict.Passed {
		t.Fatalf("the check gave %+v (%v), want a pass", verdict, err)
	}
	if took > 5*time.Second {
		t.Errorf("a check that exited at once took %v: the runner waited for a process it left holding its output", took)
	}
}

// quadraticLog is a HEAD log of pulls that fast-forwarded onto distinct commits, then of as many checkouts of other commits.
func quadraticLog(each int) []byte {
	var log bytes.Buffer
	line := func(n int, message string) {
		fmt.Fprintf(&log, "%040x %040x A <a@b> 1700000000 +0000\t%s\n", n-1, n, message)
	}
	for n := 1; n <= each; n++ {
		line(n, "pull: Fast-forward")
	}
	for n := each + 1; n <= 2*each; n++ {
		line(n, "checkout: moving from main to feature")
	}
	return log.Bytes()
}

// The agent's HEAD log is read by the runner whole, up to 64 MiB, and each of its checkouts is looked for among each commit a pull moved
// the head onto, so the time grows with the square of the log's length: 30,000 pulls and as many checkouts (8 MiB) take seconds, and
// the largest log the runner reads (240,000 of each, 62 MiB) minutes, in the runner's own code, which no git deadline limits.
func TestReview84ALongHeadLogIsReadInTimeProportionalToItsLength(t *testing.T) {
	folder := t.TempDir()
	if out, err := exec.Command("git", "-C", folder, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if err := os.MkdirAll(filepath.Join(folder, ".git", "logs"), 0o755); err != nil {
		t.Fatal(err)
	}
	log := quadraticLog(30_000)
	if err := os.WriteFile(filepath.Join(folder, ".git", "logs", "HEAD"), log, 0o644); err != nil {
		t.Fatal(err)
	}
	repo, ok := openAgentRepo(folder)
	if !ok {
		t.Fatal("no repository")
	}
	defer repo.close()
	started := time.Now()
	read := repo.headLogSince(context.Background(), Start{}, filepath.Join(folder, ".git", "objects"))
	if took := time.Since(started); took > 2*time.Second {
		t.Errorf("reading a %d MiB HEAD log of %d pulls took %v", len(log)>>20, len(read.movedOnto), took)
	}
}

// A person's kept home is what their agents made, so a link in it is the agent's. Giving the home the image's harness settings, and
// removing the skills of the last task, go through such a link and write and remove where it leads.
func TestReview84AKeptHomeLinkLeadsNothingOutsideTheHome(t *testing.T) {
	home, image, outside := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	old := harnessSettings
	harnessSettings = image
	t.Cleanup(func() { harnessSettings = old })
	if err := os.MkdirAll(filepath.Join(image, "tool"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(image, "tool", "settings.json"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(home, ".config", "tool")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(outside, "skills", "precious"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(home, ".dot")); err != nil {
		t.Fatal(err)
	}
	as := agent{keptHome: true, skills: filepath.Join(home, ".dot", "skills")}
	if err := as.freshenHome(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(outside, "settings.json")); err == nil {
		t.Error("the image's settings were written outside the home, through a link the agent made")
	}
	if _, err := os.Stat(filepath.Join(outside, "skills", "precious")); err != nil {
		t.Error("a folder outside the home was removed, through a link the agent made")
	}
}

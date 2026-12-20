//go:build !windows

package runner

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/getlatentic/gusto/pkg/harness"
	"github.com/getlatentic/gusto/pkg/task"
)

// A single line of the agent's output past 4 MiB ends the reader of that pipe, which is then never read again: the agent blocks on a
// full pipe until the budget ends, and every line after the long one is missing from the record.
func TestReview83AnOverlongLineDoesNotStopTheRecordOrBlockTheAgent(t *testing.T) {
	dir := task.Dir(t.TempDir())
	if err := dir.Make(); err != nil {
		t.Fatal(err)
	}
	recorder, err := Open(dir, harness.Adapter{Stream: harness.Plain})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "sh", "-c", "head -c 6000000 /dev/zero | tr '\\0' a; echo; echo second-line")
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }
	started := time.Now()
	_, _ = stream(ctx, command, recorder)
	recorder.Close()
	if took := time.Since(started); took > 5*time.Second {
		t.Errorf("the agent was blocked for %v on a pipe nobody reads", took)
	}
	log, _ := os.ReadFile(dir.OutFile("harness.log"))
	if !strings.Contains(string(log), "second-line") {
		t.Errorf("the line after an overlong one is not in the record (harness.log is %d bytes)", len(log))
	}
}

// The check runs the repository's own code. Its output is held whole in memory before it is written, so a check that prints a lot
// holds the runner's memory for it, and twice over while the buffer grows.
func TestReview83ACheckThatPrintsMuchDoesNotHoldItAllInMemory(t *testing.T) {
	dir := task.Dir(t.TempDir())
	if err := dir.Make(); err != nil {
		t.Fatal(err)
	}
	const printed = 200 << 20
	spec := task.Spec{Check: []string{"sh", "-c", "head -c 209715200 /dev/zero | tr '\\0' a"}}
	var peak atomic.Uint64
	stop := make(chan struct{})
	go func() {
		var stats runtime.MemStats
		for {
			select {
			case <-stop:
				return
			case <-time.After(5 * time.Millisecond):
				runtime.ReadMemStats(&stats)
				if stats.HeapAlloc > peak.Load() {
					peak.Store(stats.HeapAlloc)
				}
			}
		}
	}()
	_, output, err := Ask(context.Background(), spec, dir)
	close(stop)
	if err != nil {
		t.Fatal(err)
	}
	if len(output) != printed {
		t.Logf("the check printed %d bytes", len(output))
	}
	if held := peak.Load(); held > printed/2 {
		t.Errorf("the runner held %d MiB of heap for a check that printed %d MiB", held>>20, printed>>20)
	}
}

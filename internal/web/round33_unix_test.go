//go:build !windows

package web

import (
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/instance"
	"github.com/getlatentic/gusto/internal/tasks"
)

// A named pipe an agent left as the turn's transcript does not hold the server: the mail a routine's run sends is made from what
// the transcript says, and is made without waiting for a writer.
func TestRoutineEventDoesNotWaitOnATranscriptPipe(t *testing.T) {
	site := open(t)
	record := tasks.Record{ID: "20261218-0000-pipe", State: tasks.Passed}
	dir := record.Dir(site.server.index.Root())
	if err := os.MkdirAll(dir.Out(), 0o755); err != nil {
		t.Fatal(err)
	}
	pipe := dir.OutFile("transcript.log")
	if err := syscall.Mkfifo(pipe, 0o644); err != nil {
		t.Skip(err)
	}
	done := make(chan struct{})
	go func() {
		site.server.routineEvent("some-instance", instance.Routine{}, record)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Error("routineEvent waits on a named pipe as transcript.log")
		if release, _ := os.OpenFile(pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0); release != nil {
			release.Close()
		}
	}
}

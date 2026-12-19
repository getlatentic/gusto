//go:build !windows

package task

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A pipe at a record's name answers at once, and a link out of out/ is not followed.
func TestOpenOutRefusesAPipeAndALinkOut(t *testing.T) {
	dir := Dir(t.TempDir())
	if err := os.MkdirAll(dir.Out(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(dir.OutFile("turn.patch"), 0o644); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(outside, []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, dir.OutFile("diff.patch")); err != nil {
		t.Fatal(err)
	}
	if err := dir.WriteOut("ok.txt", []byte("ok")); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := dir.OpenOut("turn.patch")
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Error("a pipe was opened as a record file")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("opening a pipe held the reader")
	}
	if _, err := dir.ReadOut("diff.patch", 1<<20); err == nil {
		t.Error("a link out of out/ was followed")
	}
	if text, err := dir.ReadOut("ok.txt", 1<<20); err != nil || string(text) != "ok" {
		t.Errorf("a plain file reads %q, %v", text, err)
	}
}

// A file larger than the reader allows is refused without reading it, and its end can be read alone.
func TestReadOutRefusesALargeFileAndReadsItsEnd(t *testing.T) {
	dir := Dir(t.TempDir())
	if err := os.MkdirAll(dir.Out(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := dir.WriteOut("big.log", []byte("0123456789")); err != nil {
		t.Fatal(err)
	}
	if _, err := dir.ReadOut("big.log", 4); !errors.Is(err, ErrOutTooLarge) {
		t.Errorf("a file of 10 bytes read with a limit of 4: %v", err)
	}
	text, skipped, err := dir.ReadOutEnd("big.log", 4)
	if err != nil || string(text) != "6789" || skipped != 6 {
		t.Errorf("the end of the file is %q with %d bytes unread, %v", text, skipped, err)
	}
	if text, err := dir.ReadOut("big.log", 10); err != nil || string(text) != "0123456789" {
		t.Errorf("a file at the limit reads %q, %v", text, err)
	}
}

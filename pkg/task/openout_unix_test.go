//go:build !windows

package task

import (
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
	if _, err := dir.ReadOut("diff.patch"); err == nil {
		t.Error("a link out of out/ was followed")
	}
	if text, err := dir.ReadOut("ok.txt"); err != nil || string(text) != "ok" {
		t.Errorf("a plain file reads %q, %v", text, err)
	}
}

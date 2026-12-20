//go:build !windows

package web

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A path a turn changed can later be a named pipe in the agent's folder; the conversation's file chip must not wait on it.
func TestFileChipOfPipeDoesNotHang(t *testing.T) {
	root := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(root, "notes.txt"), 0o644); err != nil {
		t.Skip(err)
	}
	done := make(chan fileChip, 1)
	go func() { done <- fileChipOf(root, "notes.txt", false) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("fileChipOf is waiting on a named pipe in the agent's folder")
	}
	_ = os.Remove(filepath.Join(root, "notes.txt"))
}

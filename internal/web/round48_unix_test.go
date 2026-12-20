//go:build !windows

package web

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/tasks"
	"github.com/getlatentic/gusto/pkg/task"
)

// A run's page reads its manifest with os.ReadFile, which opens a pipe an agent left at out/manifest.json and waits on it for ever.
func TestJobPageManifestPipeDoesNotHang(t *testing.T) {
	site := open(t)
	site.signIn(t)
	site.leave(t, "piped", leftBehind{state: tasks.Failed})
	dir := task.Dir(filepath.Join(site.index.Root(), "piped"))
	if err := syscall.Mkfifo(dir.OutFile("manifest.json"), 0o644); err != nil {
		t.Skip(err)
	}
	done := make(chan int, 1)
	go func() { done <- site.ask(t, "GET", "/app/api/jobs/piped", nil).Code }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("the job page is waiting on a named pipe at out/manifest.json")
	}
}

// The bundle checks for a manifest the same way.
func TestBundleManifestPipeDoesNotHang(t *testing.T) {
	site := open(t)
	site.signIn(t)
	site.leave(t, "piped2", leftBehind{state: tasks.Failed})
	dir := task.Dir(filepath.Join(site.index.Root(), "piped2"))
	if err := syscall.Mkfifo(dir.OutFile("manifest.json"), 0o644); err != nil {
		t.Skip(err)
	}
	done := make(chan int, 1)
	go func() { done <- site.ask(t, "GET", "/jobs/piped2/bundle", nil).Code }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("the bundle is waiting on a named pipe at out/manifest.json")
	}
}

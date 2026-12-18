//go:build !windows

package audit_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/audit"
	"github.com/getlatentic/gusto/pkg/task"
)

// Verify runs record.Check, which names a pipe in out/ ("not a plain file") and goes on; filesIn skips it. Summarize then opens
// out/diff.patch by name with os.Open, which waits for a writer, so verifying an export that holds a pipe there never returns.
func TestVerifyDoesNotWaitOnAPipeLeftAsThePatch(t *testing.T) {
	from := ran(t)
	to := filepath.Join(t.TempDir(), "export")
	if _, err := audit.Export(from, to, audit.Options{Now: func() int64 { return 0 }}); err != nil {
		t.Fatal(err)
	}
	patch := filepath.Join(to, "out", "diff.patch")
	if err := os.Remove(patch); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(patch, 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		audit.Verify(task.Dir(to), nil)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Verify is waiting on the pipe at out/diff.patch")
	}
}

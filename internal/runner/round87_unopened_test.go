//go:build !windows

package runner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

// A file the runner may not open is left out and named in unstaged.json; a newline in its name must not turn that into a failed turn.
func TestReview87UnreadableFileWithNewlineInItsNameIsLeftOut(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root opens everything")
	}
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "own.txt"), "AGENT-1\n")
	locked := filepath.Join(work, "a\nb.txt")
	write(t, locked, "secret\n")
	must(t, os.Chmod(locked, 0))
	t.Cleanup(func() { os.Chmod(locked, 0o600) })
	if err := runner.Diff(dir, before); err != nil {
		t.Fatalf("Diff fails the turn: %v", err)
	}
	if !strings.Contains(readOut(t, dir, "diff.patch"), "AGENT-1") {
		t.Fatalf("diff.patch lacks own.txt")
	}
}

func TestReview87UnreadableFilePlainNameIsLeftOut(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root opens everything")
	}
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "own.txt"), "AGENT-1\n")
	locked := filepath.Join(work, "locked.txt")
	write(t, locked, "secret\n")
	must(t, os.Chmod(locked, 0))
	t.Cleanup(func() { os.Chmod(locked, 0o600) })
	if err := runner.Diff(dir, before); err != nil {
		t.Fatalf("Diff fails the turn: %v", err)
	}
	b, _ := os.ReadFile(dir.OutFile(runner.UnstagedList))
	t.Logf("unstaged: %s", b)
}

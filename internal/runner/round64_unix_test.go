//go:build !windows

package runner_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

// A file the agent's repository ignores through .git/info/exclude is not a change git shows (git status lists nothing), so
// neither diff.patch nor turn.patch should name it, as they do not name a file a .gitignore ignores.
func TestR64InfoExcludeFileIsNotShown(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	must(t, os.WriteFile(filepath.Join(work, ".git", "info", "exclude"), []byte("private.txt\ncache/\n"), 0o644))
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "private.txt"), "mine\n")
	must(t, os.MkdirAll(filepath.Join(work, "cache"), 0o755))
	write(t, filepath.Join(work, "cache", "x.bin"), "x\n")
	write(t, filepath.Join(work, "real.txt"), "real\n")
	status, err := exec.Command("git", "-C", work, "status", "--short").Output()
	must(t, err)
	if strings.TrimSpace(string(status)) != "?? real.txt" {
		t.Fatalf("git status = %q", status)
	}
	_, _, whole := done(t, dir, before)
	if strings.Contains(whole, "private.txt") || strings.Contains(whole, "cache/") {
		t.Errorf("diff.patch names files .git/info/exclude ignores (git status shows only real.txt):\n%s", whole)
	}
}

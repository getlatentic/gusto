//go:build !windows

package runner_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

// A pull that brings more CRLF files than the runner compares leaves the turn with no turn.patch, so the page shows diff.patch,
// rather than showing the pulled files it could not tell apart as the turn's.
func TestAPullOfMoreCRLFFilesThanTheRunnerComparesWritesNoTurnPatch(t *testing.T) {
	isolateGit(t)
	upstream := t.TempDir()
	gitIn(t, upstream, "", "init", "--quiet", "--initial-branch=main")
	write(t, filepath.Join(upstream, ".gitattributes"), "* text=auto\n")
	write(t, filepath.Join(upstream, "shared.txt"), "one\n")
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "add", "-A")
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "first")
	dir := task.Dir(t.TempDir())
	t.Cleanup(func() { removeTrees(t, dir) })
	must(t, dir.Make())
	must(t, os.Remove(dir.WorkingFolder()))
	gitIn(t, filepath.Dir(dir.WorkingFolder()), "", "clone", "--quiet", "--no-hardlinks", upstream, filepath.Base(dir.WorkingFolder()))
	work := dir.WorkingFolder()

	blob := exec.Command("git", "-C", upstream, "hash-object", "-w", "--no-filters", "--stdin")
	blob.Stdin = strings.NewReader("one\r\ntwo\r\n")
	out, err := blob.Output()
	must(t, err)
	for i := 0; i < 300; i++ {
		gitIn(t, upstream, "", "update-index", "--add", "--cacheinfo", fmt.Sprintf("100644,%s,legacy%d.txt", strings.TrimSpace(string(out)), i))
	}
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "theirs")

	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	own, has, _ := done(t, dir, before)
	if has {
		t.Errorf("a turn.patch was written though 300 pulled CRLF files could not be told from the turn's:\n%.400s", own)
	}
}

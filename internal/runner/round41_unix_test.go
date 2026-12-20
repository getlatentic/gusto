//go:build !windows

package runner_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

// `git symbolic-ref HEAD refs/heads/main` writes a HEAD log line with no message that moves nothing (old and new commit alike);
// the turn that then pulls still has its own patch.
func TestR41SymbolicRefLineDoesNotHideTheTurnPatch(t *testing.T) {
	flow(t, nil, func(t *testing.T, up, w string) {
		gitIn(t, w, "", "symbolic-ref", "HEAD", "refs/heads/main")
		gitIn(t, w, "", "pull", "--quiet", "--ff-only")
	})
}

// An agent that shares the runner's user can leave a folder it made unreadable or unwritable at a record's name; the runner still
// keeps the record.
func TestR41UnremovableFolderAtRecordName(t *testing.T) {
	for _, name := range []string{"turn.patch", "diff.patch", "unstaged.json"} {
		for _, mode := range []os.FileMode{0o000, 0o500} {
			t.Run(name+"-"+mode.String(), func(t *testing.T) {
				_, dir := upstreamAndClone(t)
				before, err := runner.Snapshot(dir)
				must(t, err)
				write(t, filepath.Join(dir.WorkingFolder(), "own.txt"), "mine\n")
				planted := dir.OutFile(name)
				must(t, os.MkdirAll(planted, 0o755))
				write(t, filepath.Join(planted, "x"), "x")
				must(t, os.Chmod(planted, mode))
				t.Cleanup(func() { os.Chmod(planted, 0o755) })
				if err := runner.Diff(dir, before); err != nil {
					t.Fatalf("Diff: %v", err)
				}
			})
		}
	}
}

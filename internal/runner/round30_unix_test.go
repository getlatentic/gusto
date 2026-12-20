//go:build !windows

package runner_test

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

// An agent that made 70 commits before a pull made fewer than the 128 the runner reads one by one, so turn.patch is written. The
// runner counts each commit once, though HEAD's log and its branch's both name it.
func TestSeventyCommitsBeforePullAreReadOneByOne(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	for i := 0; i < 70; i++ {
		write(t, filepath.Join(work, fmt.Sprintf("f%d.txt", i)), "x\n")
		gitIn(t, work, "", "add", "-A")
		gitIn(t, work, "", "commit", "--quiet", "-m", "c")
	}
	upstreamMoves(t, upstream)
	gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit")
	if _, has, _ := finish(t, dir, before); !has {
		t.Error("70 commits (under the 128 limit) before a pull gave no turn.patch: the limit counts each commit once per log it is in")
	}
}

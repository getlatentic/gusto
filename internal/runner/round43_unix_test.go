//go:build !windows

package runner_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

func r43Commit(t *testing.T, dir, name, text, msg string) {
	t.Helper()
	write(t, filepath.Join(dir, name), text)
	gitIn(t, dir, "", "add", "-A")
	gitIn(t, dir, "", "commit", "--quiet", "-m", msg)
}

func r43Lines(n int, edits map[int]string) string {
	var sb strings.Builder
	for i := 1; i <= n; i++ {
		if e, ok := edits[i]; ok {
			sb.WriteString(e + "\n")
		} else {
			fmt.Fprintf(&sb, "l%02d\n", i)
		}
	}
	return sb.String()
}

// r43Setup is a clone whose working folder also holds m.txt, 40 lines, as upstream does.
func r43Setup(t *testing.T) (string, task.Dir) {
	up, dir := upstreamAndClone(t)
	r43Commit(t, up, "m.txt", r43Lines(40, nil), "m")
	sh(t, dir.WorkingFolder(), "pull", "--quiet", "--ff-only")
	return up, dir
}

// r43AppendCommits makes n commits, each appending a line to a file the agent created in the first, pulls an upstream that added
// the same file with the first four lines, keeps the agent's version, and returns how long Diff took.
func r43AppendCommits(t *testing.T, n int) time.Duration {
	up, dir := r43Setup(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	var sb strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&sb, "line %d\n", i)
		write(t, filepath.Join(work, "big.txt"), sb.String())
		sh(t, work, "add", "-A")
		sh(t, work, "commit", "--quiet", "-m", fmt.Sprint("c", i))
	}
	r43Commit(t, up, "big.txt", "line 0\nline 1\nline 2\nline 3\n", "their big")
	gitAllow(t, work, "pull", "--quiet", "--no-rebase", "--no-edit", "-X", "ours")
	start := time.Now()
	must(t, runner.Diff(dir, before))
	return time.Since(start)
}

// The time Diff takes after a pull grows with the number of the agent's own commits, not with its square.
func TestR43AppendCommitsConflictingPullIsLinear(t *testing.T) {
	small := r43AppendCommits(t, 8)
	large := r43AppendCommits(t, 24)
	t.Logf("8 commits: %v, 24 commits: %v", small, large)
	if large > 5*small {
		t.Errorf("Diff took %v for 24 own commits and %v for 8: more than 5x for 3x the commits", large, small)
	}
}

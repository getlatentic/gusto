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

func r72crlfUpstream(t *testing.T) (string, task.Dir) {
	isolateGit(t)
	upstream := t.TempDir()
	gitIn(t, upstream, "", "init", "--quiet", "--initial-branch=main")
	write(t, filepath.Join(upstream, ".gitattributes"), "* text=auto\n")
	write(t, filepath.Join(upstream, "shared.txt"), "one\n")
	gitIn(t, upstream, "", "add", "-A")
	gitIn(t, upstream, "", "commit", "--quiet", "-m", "first")
	dir := task.Dir(t.TempDir())
	t.Cleanup(func() { removeTrees(t, dir) })
	must(t, dir.Make())
	must(t, os.Remove(dir.WorkingFolder()))
	gitIn(t, filepath.Dir(dir.WorkingFolder()), "", "clone", "--quiet", "--no-hardlinks", upstream, filepath.Base(dir.WorkingFolder()))
	return upstream, dir
}

// A second Diff of the same turn that cannot tell the pull apart leaves no turn.patch of the first, and no .part file.
func TestReview72RetriedDiffRemovesTheEarlierTurnPatch(t *testing.T) {
	upstream, dir := r72crlfUpstream(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	write(t, filepath.Join(upstream, "pulled.txt"), "p\n")
	gitIn(t, upstream, "", "add", "-A")
	gitIn(t, upstream, "", "commit", "--quiet", "-m", "theirs")
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	_, has, _ := done(t, dir, before)
	if !has {
		t.Fatal("setup: no turn.patch on the first Diff")
	}
	before, err = runner.Snapshot(dir)
	must(t, err)
	blob := exec.Command("git", "-C", upstream, "hash-object", "-w", "--no-filters", "--stdin")
	blob.Stdin = strings.NewReader("one\r\ntwo\r\n")
	out, err := blob.Output()
	must(t, err)
	for i := 0; i < 300; i++ {
		gitIn(t, upstream, "", "update-index", "--add", "--cacheinfo", fmt.Sprintf("100644,%s,legacy%d.txt", strings.TrimSpace(string(out)), i))
	}
	gitIn(t, upstream, "", "commit", "--quiet", "-m", "more")
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	own, has, _ := done(t, dir, before)
	if has {
		t.Errorf("a stale or new turn.patch was left:\n%.300s", own)
	}
	ents, _ := os.ReadDir(dir.Out())
	for _, e := range ents {
		if task.IsPart(e.Name()) {
			t.Errorf("left %s", e.Name())
		}
	}
	if _, err := os.Stat(dir.OutFile("unstaged.json")); err == nil {
		t.Errorf("unstaged.json written for nothing")
	}
	if w := readOut(t, dir, "diff.patch"); !strings.Contains(w, "legacy299.txt") || strings.Contains(w, "mine.txt") {
		t.Errorf("diff.patch lacks the files")
	}
}

func r72lines(prefix string, n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "%s%d\n", prefix, i)
	}
	return b.String()
}

// A file the agent removed before the turn and wrote back during it, then pulled a change of and edited, has its edit in turn.patch.
func TestReview72RestoredFileEditedAfterAPullIsTheTurnsChange(t *testing.T) {
	for _, pull := range [][]string{{"pull", "--quiet", "--ff-only"}, {"pull", "--quiet", "--no-rebase", "--no-edit"}, {"pull", "--quiet", "--rebase"}} {
		t.Run(pull[len(pull)-1], func(t *testing.T) {
			up, dir := upstreamAndClone(t)
			work := dir.WorkingFolder()
			write(t, filepath.Join(up, "s5.txt"), r72lines("S", 18))
			gitIn(t, up, "", "add", "-A")
			gitIn(t, up, "", "commit", "--quiet", "-m", "s5")
			gitIn(t, work, "", "pull", "--quiet", "--ff-only")
			must(t, os.Remove(filepath.Join(work, "s5.txt")))
			before, err := runner.Snapshot(dir)
			must(t, err)
			write(t, filepath.Join(work, "s5.txt"), r72lines("S", 18))
			write(t, filepath.Join(up, "s5.txt"), strings.Replace(r72lines("S", 18), "S3\n", "S3\nU1\n", 1))
			gitIn(t, up, "", "commit", "--quiet", "-am", "u")
			gitIn(t, work, "", pull...)
			write(t, filepath.Join(work, "s5.txt"), strings.Replace(strings.Replace(r72lines("S", 18), "S3\n", "S3\nU1\n", 1), "S9\n", "S9\nA1\n", 1))
			own, has, _ := done(t, dir, before)
			if !has || !strings.Contains(own, "+A1") {
				t.Errorf("turn.patch lacks the agent's +A1 (has=%v):\n%s", has, own)
			}
		})
	}
}

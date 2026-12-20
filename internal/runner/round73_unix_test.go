//go:build !windows

package runner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

func r73lines(prefix string, n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString(prefix)
		b.WriteString(string(rune('a' + i%26)))
		b.WriteString("\n")
	}
	return b.String()
}

func TestReview73SoftResetAfterDetachedCheckoutOfFetchedTip(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	r73write(t, filepath.Join(up, "a.txt"), r73lines("S", 30))
	r73write(t, filepath.Join(up, "b.txt"), r73lines("S", 30))
	gitIn(t, up, "", "add", "-A")
	gitIn(t, up, "", "commit", "--quiet", "-m", "a")
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	must(t, os.Remove(filepath.Join(work, "b.txt")))
	gitIn(t, work, "", "commit", "--quiet", "-am", "start delete")
	before, err := runner.Snapshot(dir)
	must(t, err)
	r73write(t, filepath.Join(up, "other.txt"), "o\n")
	gitIn(t, up, "", "add", "-A")
	gitIn(t, up, "", "commit", "--quiet", "-m", "other")
	gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit")
	r73write(t, filepath.Join(up, "a.txt"), strings.Replace(r73lines("S", 30), "Sm\n", "Sm\nU2\n", 1))
	gitIn(t, up, "", "commit", "--quiet", "-am", "u2")
	gitIn(t, work, "", "fetch", "--quiet")
	gitIn(t, work, "", "checkout", "--quiet", "--detach", "origin/main")
	gitIn(t, work, "", "reset", "--quiet", "--soft", "HEAD~1")
	r73write(t, filepath.Join(work, "a.txt"), strings.Replace(strings.Replace(r73lines("S", 30), "Sm\n", "Sm\nU2\n", 1), "Sd\n", "Sd\nAF1\n", 1))
	own, has, _ := done(t, dir, before)
	if has && strings.Contains(own, "\n+U2\n") {
		t.Errorf("turn.patch shows the pull's U2:\n%s", own)
	}
}

// A pull's tip that the agent checked out by hand from the fetch, then left the head below (the files stay), is still what a pull brought.
func TestReview73HeadLeftBelowAFetchedTipKeepsItsFilesOutOfTheTurn(t *testing.T) {
	for _, ops := range [][][]string{
		{{"reset", "--hard", "origin/main"}, {"reset", "--soft", "HEAD~1"}},
		{{"reset", "--hard", "origin/main"}, {"reset", "--mixed", "HEAD~1"}},
		{{"checkout", "--detach", "origin/main"}, {"reset", "--soft", "HEAD~1"}},
	} {
		up, dir := upstreamAndClone(t)
		work := dir.WorkingFolder()
		r73write(t, filepath.Join(up, "a.txt"), r73lines("S", 30))
		gitIn(t, up, "", "add", "-A")
		gitIn(t, up, "", "commit", "--quiet", "-m", "a")
		gitIn(t, work, "", "pull", "--quiet", "--ff-only")
		before, err := runner.Snapshot(dir)
		must(t, err)
		r73write(t, filepath.Join(up, "other.txt"), "o\n")
		gitIn(t, up, "", "add", "-A")
		gitIn(t, up, "", "commit", "--quiet", "-m", "other")
		gitIn(t, work, "", "pull", "--quiet", "--ff-only")
		r73write(t, filepath.Join(up, "a.txt"), strings.Replace(r73lines("S", 30), "Sm\n", "Sm\nU2\n", 1))
		gitIn(t, up, "", "commit", "--quiet", "-am", "u2")
		gitIn(t, work, "", "fetch", "--quiet")
		for _, op := range ops {
			gitIn(t, work, "", op...)
		}
		data, err := os.ReadFile(filepath.Join(work, "a.txt"))
		must(t, err)
		r73write(t, filepath.Join(work, "a.txt"), strings.Replace(string(data), "Sd\n", "Sd\nAF1\n", 1))
		own, has, _ := done(t, dir, before)
		if has && strings.Contains(own, "\n+U2\n") {
			t.Errorf("%v: turn.patch shows the pull's +U2:\n%s", ops, own)
		}
	}
}

// A file the agent restored after the start lost it, whose name git writes raw and a pathspec would read, stays the pull's.
func TestReview73RestoredFileWithAnOddNameKeepsThePullOut(t *testing.T) {
	for _, name := range []string{"nl\nname.txt", "-dash.txt", "gl*b[1].txt", "q\"uote.txt", "sp ace.txt", "d/in dir/x:y.txt", ":(top)x.txt", "\\back.txt", "tab\tname.txt"} {
		up, dir := upstreamAndClone(t)
		work := dir.WorkingFolder()
		r73write(t, filepath.Join(up, name), r73lines("S", 30))
		gitIn(t, up, "", "add", "-A")
		gitIn(t, up, "", "commit", "--quiet", "-m", "s")
		gitIn(t, work, "", "pull", "--quiet", "--ff-only")
		must(t, os.Remove(filepath.Join(work, name)))
		before, err := runner.Snapshot(dir)
		must(t, err)
		r73write(t, filepath.Join(work, name), r73lines("S", 30))
		r73write(t, filepath.Join(up, name), strings.Replace(r73lines("S", 30), "Sm\n", "Sm\nU1\n", 1))
		gitIn(t, up, "", "commit", "--quiet", "-am", "u")
		gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit")
		data, err := os.ReadFile(filepath.Join(work, name))
		must(t, err)
		r73write(t, filepath.Join(work, name), strings.Replace(string(data), "Sd\n", "Sd\nAF1\n", 1))
		own, has, _ := done(t, dir, before)
		if !has || !strings.Contains(own, "\n+AF1\n") || strings.Contains(own, "\n+U1\n") {
			t.Errorf("%q: has=%v turn.patch:\n%s", name, has, own)
		}
	}
}

func r73write(t *testing.T, path, text string) {
	t.Helper()
	must(t, os.MkdirAll(filepath.Dir(path), 0o755))
	must(t, os.WriteFile(path, []byte(text), 0o644))
}

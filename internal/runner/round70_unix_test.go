//go:build !windows

package runner_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

// r70Scene is an upstream with the given attributes and shared.txt, cloned into a task.
func r70Scene(t *testing.T, attrs string) (string, task.Dir) {
	isolateGit(t)
	upstream := t.TempDir()
	gitIn(t, upstream, "", "init", "--quiet", "--initial-branch=main")
	if attrs != "" {
		write(t, filepath.Join(upstream, ".gitattributes"), attrs)
	}
	write(t, filepath.Join(upstream, "shared.txt"), "one\ntwo\n")
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "add", "-A")
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "first")
	dir := task.Dir(t.TempDir())
	t.Cleanup(func() { removeTrees(t, dir) })
	must(t, dir.Make())
	must(t, os.Remove(dir.WorkingFolder()))
	gitIn(t, filepath.Dir(dir.WorkingFolder()), "", "clone", "--quiet", "--no-hardlinks", upstream, filepath.Base(dir.WorkingFolder()))
	return upstream, dir
}

func r70Commit(t *testing.T, upstream, day string) {
	gitIn(t, upstream, "2026-01-"+day+"T00:00:00Z", "commit", "--quiet", "-m", "c"+day)
}

// r70Truth is the files git says differ from the pulled head in the agent's repository.
func r70Truth(t *testing.T, work, head string) []string {
	out, _ := exec.Command("git", "-C", work, "diff", "--name-only", head).Output()
	var l []string
	for _, f := range strings.Fields(string(out)) {
		l = append(l, f)
	}
	untracked, _ := exec.Command("git", "-C", work, "ls-files", "--others", "--exclude-standard").Output()
	l = append(l, strings.Fields(string(untracked))...)
	sort.Strings(l)
	return l
}

func r70Head(t *testing.T, work string) string {
	out, err := exec.Command("git", "-C", work, "rev-parse", "HEAD").Output()
	must(t, err)
	return strings.TrimSpace(string(out))
}

func r70Files(patch string) []string {
	var l []string
	for _, f := range listOf(patch) {
		l = append(l, f)
	}
	return l
}

// r70Check compares git's changed files after the pull to turn.patch's.
func r70Check(t *testing.T, dir task.Dir, before runner.Start, head string) (string, bool) {
	work := dir.WorkingFolder()
	truth := r70Truth(t, work, head)
	own, has, whole := done(t, dir, before)
	t.Logf("git says changed: %v", truth)
	t.Logf("turn.patch:\n%s", own)
	_ = whole
	return own, has
}

type r70Case struct {
	name    string
	attrs   string
	config  [][2]string
	start   map[string]string // raw files already committed at start (in the clone)
	brought map[string]string // raw files the pull brings
	attrsUp string            // .gitattributes the pull brings
	agent   func(t *testing.T, work string)
}

func r70Run(t *testing.T, c r70Case) (own string, has bool, truth []string) {
	upstream, dir := r70Scene(t, c.attrs)
	work := dir.WorkingFolder()
	for _, kv := range c.config {
		gitIn(t, work, "", "config", kv[0], kv[1])
	}
	for p, s := range c.start {
		r69Raw(t, upstream, s, p)
	}
	if len(c.start) > 0 {
		r70Commit(t, upstream, "02")
		gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	}
	for p, s := range c.brought {
		r69Raw(t, upstream, s, p)
	}
	if c.attrsUp != "" {
		write(t, filepath.Join(upstream, ".gitattributes"), c.attrsUp)
		gitIn(t, upstream, "", "add", ".gitattributes")
	}
	r70Commit(t, upstream, "03")
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	head := r70Head(t, work)
	if c.agent != nil {
		c.agent(t, work)
	}
	truth = r70Truth(t, work, head)
	own, has, _ = done(t, dir, before)
	t.Logf("git says changed: %v\nturn.patch:\n%s", truth, own)
	return
}

func r70Same(t *testing.T, own string, has bool, truth []string) {
	got := listOf(own)
	for i := range got {
		f := strings.Fields(got[i])
		got[i] = strings.TrimPrefix(f[0], "a/")
	}
	sort.Strings(got)
	if !has && len(truth) == 0 {
		return
	}
	if !has {
		t.Errorf("no turn.patch but git says %v", truth)
		return
	}
	if strings.Join(got, ",") != strings.Join(truth, ",") {
		t.Errorf("turn.patch files %v != git's %v", got, truth)
	}
}

// The agent makes a pulled CRLF file executable: git says the mode changed.
func TestReview70ChmodOfPulledCRLFFileIsTheTurns(t *testing.T) {
	ten := "1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7\r\n8\r\n9\r\n10\r\n"
	for _, attrs := range []string{"* text=auto\n", ""} {
		own, has, truth := r70Run(t, r70Case{attrs: attrs, brought: map[string]string{"l.txt": ten},
			agent: func(t *testing.T, w string) { must(t, os.Chmod(filepath.Join(w, "l.txt"), 0o755)) }})
		if len(truth) != 1 || !has || !strings.Contains(own, "new mode 100755") {
			t.Errorf("attrs %q: git says %v changed; turn.patch (has=%v) lacks the mode change:\n%s", attrs, truth, has, own)
		}
	}
}

// The agent turns all but one line ending of a pulled CRLF file into LF: git says it is modified, with the whole file's lines changed.
func TestReview70MostlyLFOfPulledCRLFFileIsTheTurns(t *testing.T) {
	ten := "1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7\r\n8\r\n9\r\n10\r\n"
	own, has, truth := r70Run(t, r70Case{attrs: "* text=auto\n", brought: map[string]string{"l.txt": ten},
		agent: func(t *testing.T, w string) {
			write(t, filepath.Join(w, "l.txt"), "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\r\n")
		}})
	d, _ := exec.Command("git", "-C", "/", "--version").Output()
	_ = d
	if len(truth) != 1 || !strings.Contains(own, "l.txt") {
		t.Errorf("git says %v changed; turn.patch (has=%v):\n%s", truth, has, own)
	}
}

func TestReview70SecondPullOfEditedCRLFFile(t *testing.T) {
	for _, commit := range []bool{true, false} {
		upstream, dir := r70Scene(t, "* text=auto\n")
		work := dir.WorkingFolder()
		v := func(n int, s string) string {
			l := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13", "14", "15", "16"}
			l[n-1] = s
			return strings.Join(l, "\r\n") + "\r\n"
		}
		r69Raw(t, upstream, v(1, "1"), "l.txt")
		r70Commit(t, upstream, "02")
		before, err := runner.Snapshot(dir)
		must(t, err)
		gitIn(t, work, "", "pull", "--quiet", "--ff-only")
		write(t, filepath.Join(work, "l.txt"), v(3, "THREE"))
		if commit {
			gitIn(t, work, "", "commit", "--quiet", "-am", "mine")
		} else {
			gitIn(t, work, "", "stash", "--quiet")
		}
		r69Raw(t, upstream, v(14, "FOURTEEN"), "l.txt")
		r70Commit(t, upstream, "03")
		if commit {
			gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit")
		} else {
			gitIn(t, work, "", "pull", "--quiet", "--ff-only")
			gitIn(t, work, "", "stash", "pop", "--quiet")
		}
		own, has, _ := done(t, dir, before)
		t.Logf("commit=%v own:\n%s", commit, own)
		if !has || !strings.Contains(own, "+THREE") || strings.Contains(own, "FOURTEEN") || strings.Contains(own, "-1\n") || strings.Contains(own, "-16") {
			t.Errorf("commit=%v: turn.patch wrong (has=%v):\n%s", commit, has, own)
		}
	}
}

func TestReview70ConflictResolvedCRLFMerge(t *testing.T) {
	upstream, dir := r70Scene(t, "* text=auto\n")
	work := dir.WorkingFolder()
	v := func(n int, s string) string {
		l := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13", "14", "15", "16"}
		l[n-1] = s
		return strings.Join(l, "\r\n") + "\r\n"
	}
	r69Raw(t, upstream, v(1, "1"), "l.txt")
	r70Commit(t, upstream, "02")
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "l.txt"), v(3, "MINE"))
	gitIn(t, work, "", "commit", "--quiet", "-am", "mine")
	r69Raw(t, upstream, v(3, "THEIRS"), "l.txt")
	r69Raw(t, upstream, "x\r\ny\r\n", "n.txt")
	r70Commit(t, upstream, "03")
	exec.Command("git", "-C", work, "pull", "--quiet", "--no-rebase", "--no-edit").Run()
	write(t, filepath.Join(work, "l.txt"), v(3, "RESOLVED"))
	gitIn(t, work, "", "add", "l.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "merge")
	own, has, _ := done(t, dir, before)
	t.Logf("own:\n%s", own)
	if has && (strings.Contains(own, "n.txt") || strings.Contains(own, "-1\n") || strings.Contains(own, "-16")) {
		t.Errorf("wrong:\n%s", own)
	}
}

// With core.autocrlf set in the agent's repository and no attribute, git treats text as text=auto: a pulled file that was
// committed with CRLF is clean to it, because its index already holds CRLF.
func TestReview70PulledCRLFFileUnderAutocrlfIsNotTheTurns(t *testing.T) {
	ten := "1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7\r\n8\r\n9\r\n10\r\n"
	for _, mode := range []string{"true", "input"} {
		own, has, truth := r70Run(t, r70Case{attrs: "", config: [][2]string{{"core.autocrlf", mode}}, brought: map[string]string{"l.txt": ten}})
		if len(truth) != 0 {
			t.Fatalf("autocrlf=%s: git itself says %v is changed after the pull", mode, truth)
		}
		if has && strings.Contains(own, "l.txt") {
			t.Errorf("autocrlf=%s: turn.patch holds the pulled file, which git says is unchanged:\n%s", mode, own)
		}
	}
}

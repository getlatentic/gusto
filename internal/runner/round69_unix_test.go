//go:build !windows

package runner_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

func r69Upstream(t *testing.T) (string, task.Dir) {
	isolateGit(t)
	upstream := t.TempDir()
	gitIn(t, upstream, "", "init", "--quiet", "--initial-branch=main")
	write(t, filepath.Join(upstream, ".gitattributes"), "* text=auto\n")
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

func r69Raw(t *testing.T, repo, text, path string) {
	blob := exec.Command("git", "-C", repo, "hash-object", "-w", "--no-filters", "--stdin")
	blob.Stdin = strings.NewReader(text)
	out, err := blob.Output()
	must(t, err)
	gitIn(t, repo, "", "update-index", "--add", "--cacheinfo", "100644,"+strings.TrimSpace(string(out))+","+path)
}

// The agent runs dos2unix on a pulled CRLF file under text=auto: git says it is modified, so it is the turn's.
func TestReview69Dos2unixAfterPullIsTheTurns(t *testing.T) {
	upstream, dir := r69Upstream(t)
	work := dir.WorkingFolder()
	r69Raw(t, upstream, "one\r\ntwo\r\n", "legacy.txt")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "theirs")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "legacy.txt"), "one\ntwo\n") // dos2unix
	status, _ := exec.Command("git", "-C", work, "status", "--porcelain", "--", "legacy.txt").Output()
	t.Logf("git status: %q", status)
	if len(status) == 0 {
		t.Skip("git does not call it modified")
	}
	own, has, _ := done(t, dir, before)
	if !has || !strings.Contains(own, "legacy.txt") {
		t.Errorf("agent's dos2unix of legacy.txt hidden from turn.patch (has=%v):\n%s", has, own)
	}
}

// A pulled binary file (NUL bytes) holding CRLF is not converted by git; the agent rewriting it with LF is a change git sees.
func TestReview69BinaryCRLFRewrittenIsTheTurns(t *testing.T) {
	upstream, dir := r69Upstream(t)
	work := dir.WorkingFolder()
	r69Raw(t, upstream, "\x00a\r\nb\r\n", "blob.bin")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "theirs")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "blob.bin"), "\x00a\nb\n")
	status, _ := exec.Command("git", "-C", work, "status", "--porcelain", "--", "blob.bin").Output()
	t.Logf("git status: %q", status)
	if len(status) == 0 {
		t.Skip("git does not call it modified")
	}
	own, has, _ := done(t, dir, before)
	if !has || !strings.Contains(own, "blob.bin") {
		t.Errorf("agent's rewrite of blob.bin hidden (has=%v):\n%s", has, own)
	}
}

// The agent edits one line of a pulled CRLF file under text=auto: the turn's patch holds that line, not the whole file.
func TestReview69EditOfPulledCRLFFileShowsOneHunk(t *testing.T) {
	upstream, dir := r69Upstream(t)
	work := dir.WorkingFolder()
	r69Raw(t, upstream, "1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7\r\n8\r\n9\r\n10\r\n", "legacy.txt")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "theirs")
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "legacy.txt"), "1\r\n2\r\n3\r\n4\r\nFIVE\r\n6\r\n7\r\n8\r\n9\r\n10\r\n")
	own, has, whole := done(t, dir, before)
	t.Logf("own:\n%s\nwhole:\n%s", own, whole)
	if !has || strings.Contains(own, "-1\n") || strings.Contains(own, "-10") {
		t.Errorf("turn.patch rewrites the whole file for a one-line edit (has=%v):\n%s", has, own)
	}
}

// An agent pre-creates the .part names of the records as a folder, symlink, pipe or hardlink; Diff writes them whole and touches nothing outside.
func TestReview69PartNamesPreCreatedByTheAgent(t *testing.T) {
	_, dir := r69Upstream(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	write(t, filepath.Join(work, "locked.txt"), "x\n")
	must(t, os.Chmod(filepath.Join(work, "locked.txt"), 0))
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret")
	write(t, secret, "keep\n")
	out := filepath.Dir(dir.OutFile("x"))
	must(t, os.MkdirAll(out, 0o755))
	must(t, os.MkdirAll(filepath.Join(out, "diff.patch.part", "deep"), 0o755))
	must(t, os.Chmod(filepath.Join(out, "diff.patch.part", "deep"), 0o000))
	must(t, os.Chmod(filepath.Join(out, "diff.patch.part"), 0o000))
	t.Cleanup(func() { os.Chmod(filepath.Join(out, "diff.patch.part"), 0o700) })
	must(t, os.Symlink(secret, filepath.Join(out, "turn.patch.part")))
	must(t, syscall.Mkfifo(filepath.Join(out, "unstaged.json.part"), 0o644))
	must(t, os.Link(secret, filepath.Join(out, "diff.patch")))
	done2 := make(chan error, 1)
	go func() { done2 <- runner.Diff(dir, before) }()
	select {
	case err := <-done2:
		must(t, err)
	case <-time.After(20 * time.Second):
		t.Fatal("Diff hangs")
	}
	if b, _ := os.ReadFile(secret); string(b) != "keep\n" {
		t.Errorf("outside file written: %q", b)
	}
	for _, n := range []string{"diff.patch", "unstaged.json"} {
		if _, err := os.Stat(dir.OutFile(n)); err != nil {
			t.Errorf("%s missing: %v", n, err)
		}
	}
}

//go:build !windows

package runner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

// A task whose repository is a local path, as a server's local roots allow, is cloned with its objects copied, not hard-linked,
// so a turn that pulls in it has its own changes told apart.
func TestALocallyClonedWorkspaceThatPullsIsToldApart(t *testing.T) {
	isolateGit(t)
	upstream := t.TempDir()
	gitIn(t, upstream, "", "init", "--quiet", "--initial-branch=main")
	write(t, filepath.Join(upstream, "shared.txt"), "one\ntwo\nthree\n")
	write(t, filepath.Join(upstream, "gone.txt"), "soon removed\n")
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "add", "-A")
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "first")
	dir := task.Dir(t.TempDir())
	t.Cleanup(func() { removeTrees(t, dir) })
	must(t, dir.Make())
	must(t, os.Remove(dir.WorkingFolder()))
	must(t, runner.Fill(task.Spec{Repo: upstream, Ref: "main"}, dir))
	work := dir.WorkingFolder()
	upstreamMoves(t, upstream)
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	must(t, runner.Diff(dir, before))
	own, err := readMaybe(dir.OutFile(runner.OwnPatch))
	if err != nil {
		t.Fatalf("no %s: the reader is shown diff.patch, with the pulled files as the turn's own", runner.OwnPatch)
	}
	if !strings.Contains(own, "own.txt") || strings.Contains(own, "pulled.txt") {
		t.Errorf("the turn's patch is wrong:\n%s", own)
	}
}

// A file the start staged that the agent replaces with a FIFO (or a socket), which git add -A refuses, is left out, and the turn
// keeps its record.
func TestATrackedFileReplacedByAFifoKeepsARecord(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	must(t, os.Remove(filepath.Join(work, "shared.txt")))
	must(t, mkfifo(filepath.Join(work, "shared.txt")))
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	done := make(chan error, 1)
	go func() { done <- runner.Diff(dir, before) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Diff kept no record: %v", err)
		}
	case <-time.After(60 * time.Second):
		t.Fatal("Diff is held by the FIFO")
	}
	if whole := readOut(t, dir, "diff.patch"); !strings.Contains(whole, "+mine") {
		t.Errorf("diff.patch lacks the agent's new file:\n%s", whole)
	}
}

// A nested .git whose HEAD is long is judged, as git judges it, by HEAD's start: the folder is a repository, kept out of staging,
// and the turn keeps its record.
func TestANestedRepositoryWithALongHeadKeepsARecord(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitDir := filepath.Join(work, "sub", ".git")
	for _, folder := range []string{"objects", "refs"} {
		must(t, os.MkdirAll(filepath.Join(gitDir, folder), 0o755))
	}
	write(t, filepath.Join(gitDir, "HEAD"), "ref: refs/heads/main\n"+strings.Repeat("\n", 8<<10))
	write(t, filepath.Join(work, "sub", "inside.txt"), "inside\n")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	if err := runner.Diff(dir, before); err != nil {
		t.Fatalf("Diff kept no record: %v", err)
	}
	if whole := readOut(t, dir, "diff.patch"); !strings.Contains(whole, "+mine") {
		t.Errorf("diff.patch lacks the agent's new file:\n%s", whole)
	}
}

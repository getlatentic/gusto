//go:build !windows

package runner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
)

// R18H: the pull deletes gone.txt; the turn puts it back as it found it.
func TestRestoringAFileThePullDeletedIsTheTurns(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, upstream)
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "gone.txt"), "soon removed\n")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	must(t, runner.Diff(dir, before))
	own := readOut(t, dir, runner.OwnPatch)
	if !strings.Contains(own, "+soon removed") {
		t.Errorf("turn.patch leaves out the turn restoring gone.txt, which the pull deleted:\n%s", own)
	}
}

// R18K: the agent commits and pushes to main; somebody commits on top of it upstream; the agent pulls.
func TestOwnPushedCommitUnderAPulledOneStaysTheTurns(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	gitIn(t, upstream, "", "config", "receive.denyCurrentBranch", "ignore")
	gitIn(t, upstream, "", "checkout", "--quiet", "--detach")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "own.txt"), "written by the agent\n")
	gitIn(t, work, "", "add", "own.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	gitIn(t, work, "", "push", "--quiet", "origin", "HEAD:main")
	gitIn(t, upstream, "", "checkout", "--quiet", "main")
	gitIn(t, upstream, "", "reset", "--quiet", "--hard")
	write(t, filepath.Join(upstream, "pulled.txt"), "from upstream\n")
	gitIn(t, upstream, "", "add", "pulled.txt")
	gitIn(t, upstream, "", "commit", "--quiet", "-m", "theirs, on top of the agent's")
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	must(t, runner.Diff(dir, before))
	own, err := readMaybe(dir.OutFile(runner.OwnPatch))
	if err != nil || !strings.Contains(own, "own.txt") || strings.Contains(own, "pulled.txt") {
		t.Errorf("the turn's patch is wrong (%v):\n%s", err, own)
	}
}

// R18L: a nested repository made a plain folder, with a repository of its own made inside it.
func TestRepositoryInsideANestedOneMadePlainKeepsARecord(t *testing.T) {
	sub, diff := nestedClone(t)
	must(t, os.RemoveAll(filepath.Join(sub, ".git")))
	inner := filepath.Join(sub, "inner")
	must(t, os.MkdirAll(inner, 0o755))
	gitIn(t, inner, "", "init", "--quiet")
	write(t, filepath.Join(inner, "b"), "2\n")
	gitIn(t, inner, "", "add", "b")
	gitIn(t, inner, "", "commit", "--quiet", "-m", "2")
	if whole := diff(); !strings.Contains(whole, "vendor/lib/a") {
		t.Errorf("diff.patch does not record the folder's files:\n%q", whole)
	}
}

// R18N: the agent removes its whole working folder.
func TestRemovingTheWorkingFolderKeepsARecord(t *testing.T) {
	_, dir := upstreamAndClone(t)
	before, err := runner.Snapshot(dir)
	must(t, err)
	must(t, os.RemoveAll(dir.WorkingFolder()))
	if err := runner.Diff(dir, before); err != nil {
		t.Fatalf("Diff failed, so the turn has no record: %v", err)
	}
	if whole := readOut(t, dir, "diff.patch"); !strings.Contains(whole, "deleted file mode") {
		t.Errorf("diff.patch does not record the folder's files deleted:\n%s", whole)
	}
}

// R18O: the agent makes its working folder unreadable.
func TestAnUnreadableWorkingFolderKeepsARecord(t *testing.T) {
	_, dir := upstreamAndClone(t)
	before, err := runner.Snapshot(dir)
	must(t, err)
	must(t, os.Chmod(dir.WorkingFolder(), 0))
	t.Cleanup(func() { os.Chmod(dir.WorkingFolder(), 0o755) })
	if err := runner.Diff(dir, before); err != nil {
		t.Fatalf("Diff failed, so the turn has no record: %v", err)
	}
}

// R18P: the agent leaves a file nobody may read.
func TestAnUnreadableFileKeepsARecord(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	write(t, filepath.Join(work, "secret.txt"), "x\n")
	must(t, os.Chmod(filepath.Join(work, "secret.txt"), 0))
	if err := runner.Diff(dir, before); err != nil {
		t.Fatalf("Diff failed, so the turn has no record: %v", err)
	}
}

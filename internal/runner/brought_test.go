package runner_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

// gitIn runs git in a folder as somebody who commits, at a time when given one.
func gitIn(t *testing.T, folder, when string, args ...string) {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", folder, "-c", "user.name=x", "-c", "user.email=x@example.com"}, args...)...)
	command.Env = os.Environ()
	if when != "" {
		command.Env = append(command.Env, "GIT_COMMITTER_DATE="+when, "GIT_AUTHOR_DATE="+when)
	}
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v: %s", args, err, output)
	}
}

// upstreamAndClone is a repository with one commit and a task whose working folder is a clone of it.
func upstreamAndClone(t *testing.T) (string, task.Dir) {
	t.Helper()
	isolateGit(t)
	upstream := t.TempDir()
	gitIn(t, upstream, "", "init", "--quiet", "--initial-branch=main")
	write(t, filepath.Join(upstream, "shared.txt"), "one\ntwo\nthree\n")
	write(t, filepath.Join(upstream, "gone.txt"), "soon removed\n")
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "add", "-A")
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "first")
	dir := task.Dir(t.TempDir())
	if err := dir.Make(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(dir.WorkingFolder()); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	gitIn(t, filepath.Dir(dir.WorkingFolder()), "", "clone", "--quiet", upstream, filepath.Base(dir.WorkingFolder()))
	return upstream, dir
}

// upstreamMoves is somebody else's work landing upstream before the turn began.
func upstreamMoves(t *testing.T, upstream string) {
	t.Helper()
	write(t, filepath.Join(upstream, "pulled.txt"), "from upstream\n")
	write(t, filepath.Join(upstream, "shared.txt"), "one\ntwo\nthree\nfour from upstream\n")
	gitIn(t, upstream, "", "rm", "--quiet", "gone.txt")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "add", "-A")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "theirs")
}

func readOut(t *testing.T, dir task.Dir, name string) string {
	t.Helper()
	patch, err := os.ReadFile(dir.OutFile(name))
	if err != nil {
		t.Fatal(err)
	}
	return string(patch)
}

// A turn that pulls has its own changes told apart from what the pull brought: the turn's patch holds what the agent wrote,
// including its edit to a file the pull also changed, and nothing the pull alone brought. diff.patch still holds everything.
func TestATurnThatPullsShowsOnlyWhatItWroteItself(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, upstream)
	before, err := runner.Snapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "own.txt"), "written by the agent\n")
	write(t, filepath.Join(work, "shared.txt"), "ONE by the agent\ntwo\nthree\nfour from upstream\n")
	if err := runner.Diff(dir, before); err != nil {
		t.Fatal(err)
	}
	own := readOut(t, dir, runner.OwnPatch)
	for _, want := range []string{"own.txt", "+ONE by the agent", "-one"} {
		if !strings.Contains(own, want) {
			t.Errorf("the turn's patch lacks %q:\n%s", want, own)
		}
	}
	for _, unwanted := range []string{"pulled.txt", "gone.txt", "+four from upstream"} {
		if strings.Contains(own, unwanted) {
			t.Errorf("the turn's patch holds %q, which the pull brought:\n%s", unwanted, own)
		}
	}
	whole := readOut(t, dir, "diff.patch")
	for _, want := range []string{"pulled.txt", "gone.txt", "own.txt"} {
		if !strings.Contains(whole, want) {
			t.Errorf("diff.patch lacks %q:\n%s", want, whole)
		}
	}
}

// A merge the agent makes is its own work, with what it resolved; the commits it merged in are not.
func TestATurnThatMergesKeepsItsOwnCommitAndNotTheMergedOnes(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, upstream)
	before, err := runner.Snapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(work, "mine.txt"), "committed by the agent\n")
	gitIn(t, work, "", "add", "mine.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit")
	if err := runner.Diff(dir, before); err != nil {
		t.Fatal(err)
	}
	own := readOut(t, dir, runner.OwnPatch)
	if !strings.Contains(own, "mine.txt") {
		t.Errorf("the turn's patch lacks the agent's own commit:\n%s", own)
	}
	if strings.Contains(own, "pulled.txt") || strings.Contains(own, "gone.txt") {
		t.Errorf("the turn's patch holds what the merge brought:\n%s", own)
	}
}

// A turn whose repository stays on its commit writes no second patch: diff.patch is already the turn's own.
func TestATurnThatDoesNotMoveItsRepositoryWritesOnlyTheOnePatch(t *testing.T) {
	_, dir := upstreamAndClone(t)
	before, err := runner.Snapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir.WorkingFolder(), "own.txt"), "written by the agent\n")
	if err := runner.Diff(dir, before); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir.OutFile(runner.OwnPatch)); !os.IsNotExist(err) {
		t.Errorf("a turn that pulled nothing wrote %s: %v", runner.OwnPatch, err)
	}
}

// Reading where the repository stands runs nothing its configuration names, as staging does not.
func TestReadingTheRepositorysCommitRunsNothingItsConfigurationNames(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	marker := filepath.Join(t.TempDir(), "ran")
	gitIn(t, work, "", "config", "core.fsmonitor", "sh -c 'touch "+marker+"; exit 1'")
	gitIn(t, work, "", "config", "core.pager", "sh -c 'touch "+marker+"; cat'")
	gitIn(t, work, "", "config", "diff.external", "sh -c 'touch "+marker+"'")
	upstreamMoves(t, upstream)
	before, err := runner.Snapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command("git", "-C", work, "-c", "core.fsmonitor=false", "pull", "--quiet", "--ff-only")
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("git pull: %v: %s", err, output)
	}
	if err := runner.Diff(dir, before); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the runner ran a program the working folder's git configuration named")
	}
	if _, err := os.Stat(dir.OutFile(runner.OwnPatch)); err != nil {
		t.Errorf("the pull was not told apart: %v", err)
	}
}

// A working folder whose repository is kept elsewhere, as a gitdir file can say, is not read: on a host running several
// people's turns, that repository could be somebody else's.
func TestARepositoryKeptOutsideTheWorkingFolderIsNotRead(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	elsewhere := filepath.Join(t.TempDir(), "git")
	if err := os.Rename(filepath.Join(work, ".git"), elsewhere); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(work, ".git"), "gitdir: "+elsewhere+"\n")
	upstreamMoves(t, upstream)
	before, err := runner.Snapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	if err := runner.Diff(dir, before); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir.OutFile(runner.OwnPatch)); !os.IsNotExist(err) {
		t.Errorf("a repository outside the working folder was read: %v", err)
	}
}

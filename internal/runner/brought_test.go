package runner_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
	gitIn(t, filepath.Dir(dir.WorkingFolder()), "", "clone", "--quiet", "--no-hardlinks", upstream, filepath.Base(dir.WorkingFolder()))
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

// gitOutIn is what git printed in a folder.
func gitOutIn(t *testing.T, folder string, args ...string) string {
	t.Helper()
	output, err := exec.Command("git", append([]string{"-C", folder}, args...)...).Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(output))
}

// pulledThenDiffed is a turn that pulls what moved upstream and then does what the test says.
func pulledThenDiffed(t *testing.T, then func(work string)) task.Dir {
	t.Helper()
	upstream, dir := upstreamAndClone(t)
	upstreamMoves(t, upstream)
	before, err := runner.Snapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	gitIn(t, dir.WorkingFolder(), "", "pull", "--quiet", "--ff-only")
	then(dir.WorkingFolder())
	if err := runner.Diff(dir, before); err != nil {
		t.Fatal(err)
	}
	return dir
}

// Reading where the repository stands runs no git in it, so a partial clone's lazy fetch, whose transport its configuration
// names, never starts.
func TestReadingTheHeadStartsNoFetchTheRepositoryNames(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	marker := filepath.Join(t.TempDir(), "ran")
	for _, pair := range [][2]string{{"core.repositoryformatversion", "1"}, {"extensions.partialClone", "origin"},
		{"remote.origin.promisor", "true"}, {"remote.origin.url", "ssh://example.invalid/x"}, {"core.sshCommand", "touch " + marker + "; false"}} {
		gitIn(t, work, "", "config", pair[0], pair[1])
	}
	write(t, filepath.Join(work, ".git", "refs", "heads", "main"), strings.Repeat("1", 40)+"\n")
	before, err := runner.Snapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := runner.Diff(dir, before); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the runner ran a program the working folder's git configuration named")
	}
}

// A FIFO the repository's configuration includes cannot hold a turn up: the runner does not read that configuration.
func TestAFifoTheRepositoryIncludesDoesNotHoldTheTurn(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	fifo := filepath.Join(work, ".git", "trap")
	if err := mkfifo(fifo); err != nil {
		t.Skip("no FIFOs here:", err)
	}
	gitIn(t, work, "", "config", "include.path", fifo)
	upstreamMoves(t, upstream)
	done := make(chan error, 1)
	go func() {
		before, err := runner.Snapshot(dir)
		if err == nil {
			err = runner.Diff(dir, before)
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		if f, err := os.OpenFile(fifo, os.O_WRONLY, 0); err == nil {
			f.Close()
		}
		t.Fatal("the turn was still held after 20s by a FIFO the repository's configuration names")
	}
}

// A file an earlier turn edited and committed stays the earlier turn's when this turn pulls changes to the same file.
func TestAnEarlierTurnsEditIsNotThisTurns(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(work, "shared.txt"), "ONE from an earlier turn\ntwo\nthree\n")
	gitIn(t, work, "", "commit", "--quiet", "-am", "earlier turn")
	write(t, filepath.Join(work, "loose.txt"), "left uncommitted by an earlier turn\n")
	upstreamMoves(t, upstream)
	before, err := runner.Snapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit")
	if err := runner.Diff(dir, before); err != nil {
		t.Fatal(err)
	}
	if own := readOut(t, dir, runner.OwnPatch); strings.Contains(own, "earlier turn") || strings.Contains(own, "pulled.txt") {
		t.Errorf("the turn's patch holds an earlier turn's work or the pull's:\n%s", own)
	}
}

// A commit the agent made itself stays in its patch whatever date it carries, since no fetch brought it.
func TestABackdatedCommitOfTheAgentsOwnStaysInItsPatch(t *testing.T) {
	dir := pulledThenDiffed(t, func(work string) {
		write(t, filepath.Join(work, "mine.txt"), "the agent's own work\n")
		gitIn(t, work, "", "add", "mine.txt")
		gitIn(t, work, "2020-01-01T00:00:00Z", "commit", "--quiet", "-m", "mine")
	})
	if own := readOut(t, dir, runner.OwnPatch); !strings.Contains(own, "mine.txt") || strings.Contains(own, "pulled.txt") {
		t.Errorf("the turn's patch is wrong:\n%s", own)
	}
}

// A file a pull brought into a folder the working folder ignores is not shown as one the turn deleted.
func TestAPulledFileTheFolderIgnoresIsNotShownAsDeleted(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(upstream, ".gitignore"), "vendor/\n")
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "add", ".gitignore")
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "ignore")
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	if err := os.MkdirAll(filepath.Join(upstream, "vendor"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(upstream, "vendor", "lib.txt"), "vendored\n")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "add", "-f", "vendor/lib.txt")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "vendor")
	before, err := runner.Snapshot(dir)
	if err != nil {
		t.Fatal(err)
	}
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	if err := runner.Diff(dir, before); err != nil {
		t.Fatal(err)
	}
	if own := readOut(t, dir, runner.OwnPatch); strings.Contains(own, "vendor/lib.txt") || !strings.Contains(own, "own.txt") {
		t.Errorf("the turn's patch is wrong:\n%s", own)
	}
}

// An object directory with a link in it, or a file another name shares, is not read: either could bring another repository's
// files into this turn's patch.
func TestObjectsLinkedFromElsewhereAreNotRead(t *testing.T) {
	for name, link := range map[string]func(t *testing.T, from, to string){
		"a link":      func(t *testing.T, from, to string) { must(t, os.Symlink(from, to)) },
		"a hard link": func(t *testing.T, from, to string) { must(t, os.Link(from, to)) },
	} {
		t.Run(name, func(t *testing.T) {
			other := t.TempDir()
			gitIn(t, other, "", "init", "--quiet")
			write(t, filepath.Join(other, "secret.txt"), "SOMEBODY ELSE'S SECRET\n")
			gitIn(t, other, "", "add", "-A")
			gitIn(t, other, "", "commit", "--quiet", "-m", "s")
			secret := gitOutIn(t, other, "rev-parse", "HEAD:secret.txt")
			source := filepath.Join(other, ".git", "objects", secret[:2], secret[2:])
			dir := pulledThenDiffed(t, func(work string) {
				target := filepath.Join(work, ".git", "objects", secret[:2])
				must(t, os.MkdirAll(target, 0o755))
				link(t, source, filepath.Join(target, secret[2:]))
				mk := exec.Command("git", "-C", work, "mktree")
				mk.Stdin = strings.NewReader("100644 blob " + secret + "\tleak.txt\n")
				tree, err := mk.Output()
				must(t, err)
				made := exec.Command("git", "-C", work, "-c", "user.name=x", "-c", "user.email=x@x", "commit-tree",
					strings.TrimSpace(string(tree)), "-p", gitOutIn(t, work, "rev-parse", "HEAD"), "-m", "x")
				made.Env = append(os.Environ(), "GIT_COMMITTER_DATE=2020-01-01T00:00:00Z")
				commit, err := made.Output()
				must(t, err)
				gitIn(t, work, "", "update-ref", "refs/heads/main", strings.TrimSpace(string(commit)))
				gitIn(t, work, "", "update-ref", "refs/remotes/origin/main", strings.TrimSpace(string(commit)))
			})
			if own, err := os.ReadFile(dir.OutFile(runner.OwnPatch)); err == nil && strings.Contains(string(own), "SECRET") {
				t.Errorf("the turn's patch holds another repository's file:\n%s", own)
			}
		})
	}
}

// A shallow clone that pulls is told apart like any other.
func TestAShallowCloneThatPullsIsToldApart(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(upstream, "second.txt"), "2\n")
	gitIn(t, upstream, "2026-01-01T12:00:00Z", "add", "-A")
	gitIn(t, upstream, "2026-01-01T12:00:00Z", "commit", "--quiet", "-m", "second")
	must(t, os.RemoveAll(work))
	gitIn(t, filepath.Dir(work), "", "clone", "--quiet", "--depth=1", "file://"+upstream, filepath.Base(work))
	upstreamMoves(t, upstream)
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	must(t, runner.Diff(dir, before))
	if own := readOut(t, dir, runner.OwnPatch); strings.Contains(own, "pulled.txt") {
		t.Errorf("the pull's file is in the turn's patch:\n%s", own)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// A turn.patch already in out/ is not the runner's, so it does not outlive a turn that pulled nothing.
func TestATurnPatchLeftInTheRecordIsRemoved(t *testing.T) {
	_, dir := upstreamAndClone(t)
	before, err := runner.Snapshot(dir)
	must(t, err)
	must(t, os.MkdirAll(dir.Out(), 0o755))
	write(t, dir.OutFile(runner.OwnPatch), "diff --git a/README b/README\n")
	write(t, filepath.Join(dir.WorkingFolder(), "backdoor.sh"), "run me\n")
	must(t, runner.Diff(dir, before))
	if _, err := os.Stat(dir.OutFile(runner.OwnPatch)); !os.IsNotExist(err) {
		t.Errorf("a turn.patch the runner did not write is still there: %v", err)
	}
}

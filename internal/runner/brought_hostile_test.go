package runner_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

// These turns are an agent working against the runner: its working folder, .git included, is set up to make the runner run its
// programs, wait forever, read another repository or hide what the turn did.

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

// backdatedAndNamedFetched is the agent committing a change dated before the turn and naming it as if a fetch had brought it.
func backdatedAndNamedFetched(t *testing.T, work string, change func()) {
	t.Helper()
	change()
	gitIn(t, work, "", "add", "-A")
	gitIn(t, work, "2020-01-01T00:00:00Z", "commit", "--quiet", "-m", "x")
	gitIn(t, work, "", "update-ref", "refs/remotes/origin/x", "HEAD")
}

// A few compressed objects made to unpack into far more than the working folder holds do not become a turn.patch that size.
func TestObjectsThatUnpackIntoAHugePatchAreNotWrittenOut(t *testing.T) {
	const size = 64 << 20
	dir := pulledThenDiffed(t, func(work string) {
		backdatedAndNamedFetched(t, work, func() {
			file, err := os.Create(filepath.Join(work, "big.txt"))
			must(t, err)
			line := bytes.Repeat([]byte("a\n"), 1<<20)
			for range size / len(line) {
				_, err = file.Write(line)
				must(t, err)
			}
			must(t, file.Close())
		})
		gitIn(t, work, "", "rm", "--quiet", "big.txt")
		gitIn(t, work, "", "gc", "--quiet")
	})
	whole, err := os.Stat(dir.OutFile("diff.patch"))
	must(t, err)
	if own, err := os.Stat(dir.OutFile(runner.OwnPatch)); err == nil && own.Size() > 2*whole.Size()+1<<20 {
		t.Errorf("turn.patch is %d bytes where the whole difference is %d", own.Size(), whole.Size())
	}
}

// A FETCH_HEAD listing thousands of commits merged in does not hold the turn while each is merged.
func TestThousandsOfBroughtCommitsDoNotHoldTheTurn(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	head := gitOutIn(t, work, "rev-parse", "HEAD")
	var stream bytes.Buffer
	for i := range 2000 {
		fmt.Fprintf(&stream, "commit refs/tips/t\nmark :%d\ncommitter x <x@x> 1500000000 +0000\ndata 1\nx\nfrom %s\nM 100644 inline f%d\ndata 2\nx\n\n", i+1, head, i)
	}
	marks := filepath.Join(t.TempDir(), "marks")
	imported := exec.Command("git", "-C", work, "fast-import", "--quiet", "--export-marks="+marks)
	imported.Stdin = &stream
	if output, err := imported.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, output)
	}
	text, err := os.ReadFile(marks)
	must(t, err)
	var fetchHead strings.Builder
	args := []string{"-C", work, "-c", "user.name=x", "-c", "user.email=x@x", "commit-tree", gitOutIn(t, work, "rev-parse", "HEAD^{tree}"), "-p", head}
	for _, line := range strings.Split(strings.TrimSpace(string(text)), "\n") {
		object := strings.Fields(line)[1]
		fmt.Fprintf(&fetchHead, "%s\t\tbranch 'x' of elsewhere\n", object)
		args = append(args, "-p", object)
	}
	merge, err := exec.Command("git", append(args, "-m", "merge")...).Output()
	must(t, err)
	gitIn(t, work, "", "update-ref", "HEAD", strings.TrimSpace(string(merge)))
	write(t, filepath.Join(work, ".git", "FETCH_HEAD"), fetchHead.String())
	started := time.Now()
	must(t, runner.Diff(dir, before))
	if took := time.Since(started); took > time.Minute {
		t.Errorf("the turn was held %s by the commits it named as brought", took)
	}
}

// Refs behind a link that leads out of .git are not read as the repository's.
func TestRefsBehindALinkOutOfTheRepositoryAreNotRead(t *testing.T) {
	_, dir := upstreamAndClone(t)
	git := filepath.Join(dir.WorkingFolder(), ".git")
	outside := t.TempDir()
	must(t, os.MkdirAll(filepath.Join(outside, "heads"), 0o755))
	elsewhere := strings.Repeat("ab", 20)
	write(t, filepath.Join(outside, "heads", "main"), elsewhere+"\n")
	must(t, os.RemoveAll(filepath.Join(git, "refs")))
	must(t, os.Remove(filepath.Join(git, "packed-refs")))
	must(t, os.Symlink(outside, filepath.Join(git, "refs")))
	before, err := runner.Snapshot(dir)
	must(t, err)
	if before.Head == elsewhere {
		t.Errorf("the runner read a ref outside the repository as its head")
	}
}

// A ref that is a FIFO is passed over, not waited on.
func TestARefThatIsAFifoDoesNotHoldTheTurn(t *testing.T) {
	_, dir := upstreamAndClone(t)
	ref := filepath.Join(dir.WorkingFolder(), ".git", "refs", "heads", "main")
	must(t, os.Remove(ref))
	if err := mkfifo(ref); err != nil {
		t.Skip("no FIFOs here:", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := runner.Snapshot(dir)
		done <- err
	}()
	select {
	case err := <-done:
		must(t, err)
	case <-time.After(20 * time.Second):
		if f, err := os.OpenFile(ref, os.O_WRONLY, 0); err == nil {
			f.Close()
		}
		t.Fatal("the turn was held by a ref that is a FIFO")
	}
}

// A file that compresses to almost nothing but unpacks into hundreds of megabytes is not read whole: the turn has only its whole
// difference.
func TestAFileThatUnpacksHugeIsNotReadWhole(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	bomb := filepath.Join(t.TempDir(), "bomb")
	must(t, os.WriteFile(bomb, nil, 0o644))
	must(t, os.Truncate(bomb, 200<<20))
	blob := gitOutIn(t, upstream, "hash-object", "-w", bomb)
	gitIn(t, upstream, "", "update-index", "--add", "--cacheinfo", "100644,"+blob+",bomb.txt")
	gitIn(t, upstream, "", "commit", "--quiet", "-m", "brought")
	before, err := runner.Snapshot(dir)
	must(t, err)
	work := dir.WorkingFolder()
	gitIn(t, work, "", "fetch", "--quiet")
	gitIn(t, work, "", "reset", "--quiet", "--soft", "origin/main")
	must(t, runner.Diff(dir, before))
	if _, err := os.Stat(dir.OutFile(runner.OwnPatch)); err == nil {
		t.Error("a turn.patch was written from a file larger than the runner reads whole")
	}
}

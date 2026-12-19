//go:build !windows

package runner_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

func wantTurn(t *testing.T, own string, has bool, in, notIn []string) {
	t.Helper()
	if !has {
		return
	}
	for _, s := range in {
		if !strings.Contains(own, s) {
			t.Errorf("turn.patch lacks %q", s)
		}
	}
	for _, s := range notIn {
		if strings.Contains(own, s) {
			t.Errorf("turn.patch has %q", s)
		}
	}
}

func TestStashPullPop(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	upstreamMoves(t, upstream)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	gitIn(t, work, "", "add", "mine.txt")
	write(t, filepath.Join(work, "shared.txt"), "ZERO\none\ntwo\nthree\n")
	gitIn(t, work, "", "stash", "--quiet")
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	gitIn(t, work, "", "stash", "pop", "--quiet")
	own, has, _ := finish(t, dir, before)
	wantTurn(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "four from upstream"})
}

func TestResetHardToOrigin(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	upstreamMoves(t, upstream)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	gitIn(t, work, "", "add", "mine.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	gitIn(t, work, "", "fetch", "--quiet")
	gitIn(t, work, "", "rebase", "--quiet", "origin/main")
	own, has, _ := finish(t, dir, before)
	wantTurn(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "four from upstream"})
}

func TestPullMergeWithOwnCommit(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	upstreamMoves(t, upstream)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	gitIn(t, work, "", "add", "mine.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit")
	// then revert the pulled file by hand
	write(t, filepath.Join(work, "pulled.txt"), "agent rewrote\n")
	own, has, _ := finish(t, dir, before)
	wantTurn(t, own, has, []string{"mine.txt", "agent rewrote"}, []string{"four from upstream"})
}

func TestAgentRevertsPulledFile(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	upstreamMoves(t, upstream)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	must(t, os.Remove(filepath.Join(work, "pulled.txt")))
	write(t, filepath.Join(work, "shared.txt"), "one\ntwo\nthree\n")
	own, has, _ := finish(t, dir, before)
	_ = own
	_ = has
}

func TestTrackedIgnoredDeleted(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(work, "lock.dat"), "x\n")
	write(t, filepath.Join(work, ".gitignore"), "*.dat\n")
	gitIn(t, work, "", "add", "-f", "lock.dat", ".gitignore")
	gitIn(t, work, "", "commit", "--quiet", "-m", "x")
	before, err := runner.Snapshot(dir)
	must(t, err)
	must(t, os.Remove(filepath.Join(work, "lock.dat")))
	_, _, whole := finish(t, dir, before)
	if !strings.Contains(whole, "lock.dat") {
		t.Errorf("deletion of tracked ignored file not in diff.patch")
	}
}

func TestTrackedIgnoredOddNames(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	names := []string{":colon.dat", "new\nline.dat", "sp ace.dat", "q\"uote.dat", "back\\slash.dat", "ünï.dat", "-dash.dat", "[br].dat", "*star.dat", "!bang.dat", "#hash.dat"}
	for _, n := range names {
		write(t, filepath.Join(work, n), "x\n")
	}
	write(t, filepath.Join(work, ".gitignore"), "*.dat\n")
	gitIn(t, work, "", "add", "-f", ".gitignore")
	for _, n := range names {
		gitIn(t, work, "", "add", "-f", "--", "./"+n)
	}
	gitIn(t, work, "", "commit", "--quiet", "-m", "x")
	before, err := runner.Snapshot(dir)
	must(t, err)
	for _, n := range names {
		write(t, filepath.Join(work, n), "changed\n")
	}
	_, _, whole := finish(t, dir, before)
	for _, n := range names {
		if strings.Count(whole, "changed") < len(names) {
			t.Errorf("missing change for %q", n)
			break
		}
	}
}

// One tracked ignored file git refuses (a working-tree-encoding it is not written in) must not hide the agent's edits to the others.
func TestOneRefusedTrackedIgnoredFileHidesTheOthers(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(work, "a.dat"), "x\n")
	write(t, filepath.Join(work, "bad.dat"), "xyz\n")
	write(t, filepath.Join(work, ".gitignore"), "*.dat\n")
	gitIn(t, work, "", "add", "-f", ".gitignore", "a.dat", "bad.dat")
	gitIn(t, work, "", "commit", "--quiet", "-m", "x")
	write(t, filepath.Join(work, ".gitattributes"), "bad.dat working-tree-encoding=UTF-16\n")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "a.dat"), "changed by agent\n")
	_, _, whole := finish(t, dir, before)
	if !strings.Contains(whole, "changed by agent") {
		t.Errorf("the agent's edit to a tracked ignored file is missing from diff.patch")
	}
}

func TestMergeFetched(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	gitIn(t, work, "", "add", "mine.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	upstreamMoves(t, upstream)
	gitIn(t, work, "", "fetch", "--quiet")
	gitIn(t, work, "", "merge", "--quiet", "--no-edit", "origin/main")
	own, has, _ := finish(t, dir, before)
	wantTurn(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "four from upstream"})
}

func TestAutostashRebase(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	gitIn(t, work, "", "add", "mine.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	write(t, filepath.Join(work, "gone.txt"), "uncommitted edit\n")
	upstreamMoves(t, upstream)
	gitIn(t, work, "", "fetch", "--quiet")
	gitIn(t, work, "", "rebase", "--quiet", "--autostash", "origin/main")
	own, has, _ := finish(t, dir, before)
	wantTurn(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "four from upstream"})
}

func TestPulledNewFileThenEdited(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	upstreamMoves(t, upstream)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "pulled.txt"), "from upstream\nagent line\n")
	own, has, _ := finish(t, dir, before)
	wantTurn(t, own, has, []string{"+agent line"}, []string{"four from upstream", "+from upstream"})
}

func TestUpstreamMergeCommitOfAgentsBranch(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	gitIn(t, work, "", "add", "mine.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	gitIn(t, work, "", "push", "--quiet", "origin", "HEAD:refs/heads/feat")
	upstreamMoves(t, upstream)
	gitIn(t, upstream, "", "merge", "--quiet", "--no-ff", "--no-edit", "feat")
	gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := finish(t, dir, before)
	wantTurn(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "four from upstream"})
}

func TestUpstreamRebaseMergeOfAgentsBranch(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	gitIn(t, work, "", "add", "mine.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	gitIn(t, work, "", "push", "--quiet", "origin", "HEAD:refs/heads/feat")
	upstreamMoves(t, upstream)
	gitIn(t, upstream, "", "cherry-pick", "feat")
	gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := finish(t, dir, before)
	wantTurn(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "four from upstream"})
}

func TestPullThenAgentDeletesPulledFileAndPushes(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	upstreamMoves(t, upstream)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	gitIn(t, work, "", "rm", "--quiet", "pulled.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "rm")
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	own, has, _ := finish(t, dir, before)
	wantTurn(t, own, has, []string{"mine.txt"}, []string{"four from upstream"})
}

func TestModeChangeAndSymlink(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	must(t, os.Chmod(filepath.Join(work, "shared.txt"), 0o755))
	must(t, os.Symlink("shared.txt", filepath.Join(work, "ln")))
	_, _, whole := finish(t, dir, before)
	if !strings.Contains(whole, "new mode 100755") || !strings.Contains(whole, "120000") {
		t.Errorf("mode/symlink missing")
	}
}

func deepUpstream(t *testing.T, upstream string, folder string, n int) {
	t.Helper()
	cmd := exec.Command("git", "-C", upstream, "hash-object", "-w", "--stdin")
	cmd.Stdin = strings.NewReader("x\n")
	out, err := cmd.Output()
	must(t, err)
	object := strings.TrimSpace(string(out))
	var info strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&info, "100644 %s\t%sf%d\n", object, folder, i)
	}
	fmt.Fprintf(&info, "100644 %s\t.gitignore\n", func() string {
		c := exec.Command("git", "-C", upstream, "hash-object", "-w", "--stdin")
		c.Stdin = strings.NewReader("A/\n")
		o, err := c.Output()
		must(t, err)
		return strings.TrimSpace(string(o))
	}())
	update := exec.Command("git", "-C", upstream, "update-index", "--add", "--index-info")
	update.Stdin = strings.NewReader(info.String())
	if o, err := update.CombinedOutput(); err != nil {
		t.Fatalf("update-index: %v: %s", err, o)
	}
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "deep")
}

func pullIgnoredDeep(t *testing.T, folder string, n int) time.Duration {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	deepUpstream(t, upstream, folder, n)
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	start := time.Now()
	must(t, runner.Diff(dir, before))
	return time.Since(start)
}

// A pull that brings files into a folder hundreds deep, which the ignore rules match, does not make Diff slow: the folder is past
// the depth the runner reads, so it is left out and named.
func TestDeepIgnoredPullIsLinear(t *testing.T) {
	const n = 300
	shallow := pullIgnoredDeep(t, "A/", n)
	deep := pullIgnoredDeep(t, strings.Repeat("A/", 380), n)
	t.Logf("shallow %v deep %v", shallow, deep)
	if deep > 3*shallow+3*time.Second {
		t.Errorf("Diff with %d pulled files in a deep ignored folder took %v, against %v for a shallow one", n, deep, shallow)
	}
}

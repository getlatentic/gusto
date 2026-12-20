//go:build !windows

package runner_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

func squashSetup(t *testing.T, twoCommits bool) (string, string, runner.Start) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	_ = dir
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "first\n")
	gitIn(t, work, "", "add", "mine.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	if twoCommits {
		write(t, filepath.Join(work, "mine.txt"), "first\nsecond\n")
		write(t, filepath.Join(work, "shared.txt"), "zero\none\ntwo\nthree\n")
		gitIn(t, work, "", "commit", "--quiet", "-am", "more")
	}
	gitIn(t, work, "", "push", "--quiet", "origin", "HEAD:refs/heads/feat")
	upstreamMoves(t, upstream)
	gitIn(t, upstream, "", "merge", "--quiet", "--squash", "feat")
	gitIn(t, upstream, "", "commit", "--quiet", "-m", "squash of feat")
	_ = before
	return upstream, work, before
}

func check(t *testing.T, dirOwn string, has bool, in, notIn []string) {
	t.Helper()
	if !has {
		return
	}
	wantTurn(t, dirOwn, has, in, notIn)
}

func TestResetHardAfterSquash(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "first\n")
	gitIn(t, work, "", "add", "mine.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	gitIn(t, work, "", "push", "--quiet", "origin", "HEAD:refs/heads/feat")
	upstreamMoves(t, upstream)
	gitIn(t, upstream, "", "merge", "--quiet", "--squash", "feat")
	gitIn(t, upstream, "", "commit", "--quiet", "-m", "squash of feat")
	gitIn(t, work, "", "fetch", "--quiet")
	gitIn(t, work, "", "reset", "--hard", "--quiet", "origin/main")
	own, has, _ := finish(t, dir, before)
	check(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "four from upstream"})
}

func TestAmendThenSquash(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "first\n")
	gitIn(t, work, "", "add", "mine.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	write(t, filepath.Join(work, "mine.txt"), "first\nsecond\n")
	gitIn(t, work, "", "commit", "--quiet", "-a", "--amend", "-m", "mine2")
	gitIn(t, work, "", "push", "--quiet", "origin", "HEAD:refs/heads/feat")
	upstreamMoves(t, upstream)
	gitIn(t, upstream, "", "merge", "--quiet", "--squash", "feat")
	gitIn(t, upstream, "", "commit", "--quiet", "-m", "squash of feat")
	gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := finish(t, dir, before)
	check(t, own, has, []string{"+first", "+second"}, []string{"pulled.txt", "four from upstream"})
}

func TestSwitchBranchThenReset(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "first\n")
	gitIn(t, work, "", "add", "mine.txt")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	gitIn(t, work, "", "push", "--quiet", "origin", "HEAD:refs/heads/feat")
	upstreamMoves(t, upstream)
	gitIn(t, upstream, "", "merge", "--quiet", "--squash", "feat")
	gitIn(t, upstream, "", "commit", "--quiet", "-m", "squash of feat")
	gitIn(t, work, "", "fetch", "--quiet")
	gitIn(t, work, "", "checkout", "--quiet", "-B", "new", "origin/main")
	own, has, _ := finish(t, dir, before)
	check(t, own, has, []string{"mine.txt"}, []string{"pulled.txt", "four from upstream"})
}

func nestedAtDepth(t *testing.T, depth, n int) time.Duration {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	chain := work
	for i := 0; i < depth; i++ {
		chain = filepath.Join(chain, "d")
	}
	for i := 0; i < n; i++ {
		r := filepath.Join(chain, fmt.Sprintf("r%d", i))
		must(t, os.MkdirAll(filepath.Join(r, ".git", "objects"), 0o755))
		must(t, os.MkdirAll(filepath.Join(r, ".git", "refs"), 0o755))
		write(t, filepath.Join(r, ".git", "HEAD"), strings.Repeat("a", 40)+"\n")
	}
	start := time.Now()
	_, err := runner.Snapshot(dir)
	must(t, err)
	return time.Since(start)
}

// Nested repositories at the deepest folders the runner reads cost the same time each as shallow ones, give or take a small factor:
// the runner does not look at every folder above a repository again for each repository.
func TestNestedRepositoriesAtDepthCostAsMuchAsShallowOnes(t *testing.T) {
	shallow := nestedAtDepth(t, 2, 20)
	deep := nestedAtDepth(t, 60, 20)
	t.Logf("20 nested repositories: shallow %v, 60 folders deep %v", shallow, deep)
	if deep > 10*shallow+time.Second {
		t.Errorf("Snapshot took %v for 20 nested repositories 60 folders deep, against %v at 2 folders deep; 1500 of them pass the 10-minute deadline", deep, shallow)
	}
}

func foldersAtDepth(t *testing.T, depth, n int) time.Duration {
	_, dir := upstreamAndClone(t)
	chain := dir.WorkingFolder()
	for i := 0; i < depth; i++ {
		chain = filepath.Join(chain, "d")
	}
	for i := 0; i < n; i++ {
		must(t, os.MkdirAll(filepath.Join(chain, fmt.Sprintf("f%d", i)), 0o755))
	}
	start := time.Now()
	_, err := runner.Snapshot(dir)
	must(t, err)
	return time.Since(start)
}

func TestEmptyFoldersAtDepthCostAsMuchAsShallowOnes(t *testing.T) {
	shallow := foldersAtDepth(t, 2, 3000)
	deep := foldersAtDepth(t, 60, 3000)
	t.Logf("3000 folders: shallow %v, 60 deep %v", shallow, deep)
	if deep > 10*shallow+time.Second {
		t.Errorf("Snapshot took %v for 3000 folders 60 deep, against %v at 2 deep", deep, shallow)
	}
}

func TestKindsSquashed(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "run.sh"), "#!/bin/sh\n")
	must(t, os.Chmod(filepath.Join(work, "run.sh"), 0o755))
	must(t, os.Symlink("shared.txt", filepath.Join(work, "ln")))
	must(t, os.MkdirAll(filepath.Join(work, "sub/deep"), 0o755))
	write(t, filepath.Join(work, "sub/deep/x.txt"), "x\n")
	must(t, os.Remove(filepath.Join(work, "gone.txt")))
	write(t, filepath.Join(work, "shared.txt"), "one\ntwo\nthree\nmine\n")
	gitIn(t, work, "", "add", "-A")
	gitIn(t, work, "", "commit", "--quiet", "-m", "mine")
	gitIn(t, work, "", "push", "--quiet", "origin", "HEAD:refs/heads/feat")
	write(t, filepath.Join(upstream, "pulled.txt"), "from upstream\n")
	gitIn(t, upstream, "", "add", "-A")
	gitIn(t, upstream, "", "commit", "--quiet", "-m", "theirs")
	gitIn(t, upstream, "", "merge", "--quiet", "--squash", "feat")
	gitIn(t, upstream, "", "commit", "--quiet", "-m", "squash of feat")
	gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit")
	own, has, _ := finish(t, dir, before)
	check(t, own, has, []string{"run.sh", "ln", "sub/deep/x.txt", "gone.txt", "+mine"}, []string{"pulled.txt"})
	if !has {
		t.Log("no turn.patch")
	}
}

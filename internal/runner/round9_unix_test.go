//go:build !windows

package runner_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

// a pull adds a file outside a sparse checkout's cone. The folder never holds it, so it is in neither the
// start nor the end, and diff.patch rightly lacks it; turn.patch must not show the turn deleting it.
func TestSparsePullAddingAFileOutsideTheConeIsNotTheTurnsDeletion(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	for _, name := range []string{"app", "other"} {
		must(t, os.MkdirAll(filepath.Join(upstream, name), 0o755))
		write(t, filepath.Join(upstream, name, "f.txt"), name+"\n")
	}
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "add", "-A")
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "dirs")
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	gitIn(t, work, "", "sparse-checkout", "set", "--cone", "app")
	write(t, filepath.Join(upstream, "app", "pulled.txt"), "brought\n")
	write(t, filepath.Join(upstream, "other", "new.txt"), "new outside the cone\n")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "add", "-A")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "theirs")
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	write(t, filepath.Join(work, "app", "own.txt"), "mine\n")
	must(t, runner.Diff(dir, before))
	if strings.Contains(readOut(t, dir, "diff.patch"), "other/new.txt") {
		t.Fatal("diff.patch has the file the sparse checkout left out")
	}
	own, err := os.ReadFile(dir.OutFile(runner.OwnPatch))
	if err != nil {
		t.Fatalf("no turn.patch: %v", err)
	}
	for _, name := range []string{"other/f.txt", "other/new.txt"} {
		if strings.Contains(string(own), name) {
			t.Errorf("turn.patch shows the turn deleting %s, outside the cone, which diff.patch does not have:\n%s", name, own)
		}
	}
}

// the sparse case above that works (a pull changing a file outside the cone), with the agent's index at version 4.
func TestSparseCheckoutWithIndexVersion4IsToldApart(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	for _, name := range []string{"app", "other"} {
		must(t, os.MkdirAll(filepath.Join(upstream, name), 0o755))
		write(t, filepath.Join(upstream, name, "f.txt"), name+"\n")
	}
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "add", "-A")
	gitIn(t, upstream, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "dirs")
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	gitIn(t, work, "", "sparse-checkout", "set", "--cone", "app")
	gitIn(t, work, "", "update-index", "--index-version", "4")
	write(t, filepath.Join(upstream, "app", "pulled.txt"), "brought\n")
	write(t, filepath.Join(upstream, "other", "f.txt"), "other changed upstream\n")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "add", "-A")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "theirs")
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	gitIn(t, work, "", "update-index", "--index-version", "4")
	write(t, filepath.Join(work, "app", "own.txt"), "mine\n")
	must(t, runner.Diff(dir, before))
	own, err := os.ReadFile(dir.OutFile(runner.OwnPatch))
	if err != nil {
		t.Fatalf("no turn.patch with an index of version 4: %v", err)
	}
	if strings.Contains(string(own), "pulled.txt") || !strings.Contains(string(own), "own.txt") {
		t.Fatalf("turn.patch wrong:\n%s", own)
	}
}

// A nested repository the start recorded at a/sub; the turn moves a to b and leaves a link a -> b. Git records a as a link and the
// repository at b/sub; a/sub, reached only through the link, is no repository of the folder's.
func TestNestedRepositoryUnderAFolderReplacedByALinkIsRecordedAsTheLink(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	sub := filepath.Join(work, "a", "sub")
	must(t, os.MkdirAll(sub, 0o755))
	gitIn(t, sub, "", "init", "--quiet")
	write(t, filepath.Join(sub, "x"), "1\n")
	gitIn(t, sub, "", "add", "x")
	gitIn(t, sub, "", "commit", "--quiet", "-m", "1")
	write(t, filepath.Join(work, "a", "file.txt"), "plain\n")
	before, err := runner.Snapshot(dir)
	must(t, err)
	must(t, os.Rename(filepath.Join(work, "a"), filepath.Join(work, "b")))
	must(t, os.Symlink("b", filepath.Join(work, "a")))
	must(t, runner.Diff(dir, before))
	whole := readOut(t, dir, "diff.patch")
	if !strings.Contains(whole, "diff --git a/a b/a\nnew file mode 120000") {
		t.Errorf("diff.patch does not record a as the link the turn made:\n%s", whole)
	}
	if !strings.Contains(whole, "rename from a/sub\nrename to b/sub") {
		t.Errorf("diff.patch does not record the gitlink a/sub moving to b/sub:\n%s", whole)
	}
}

// A .gitmodules that is a link, beside a nested repository the start recorded: git refuses to stage it ("invalid path"), so it is
// left out and the rest of the turn recorded.
func TestAGitmodulesLinkIsLeftOutAndTheTurnRecorded(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "modules.txt"), "[submodule \"x\"]\n\tpath = x\n")
	must(t, os.Symlink("modules.txt", filepath.Join(work, ".gitmodules")))
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	if err := runner.Diff(dir, before); err != nil {
		t.Fatalf("a .gitmodules link fails the turn: %v", err)
	}
}

// a nested .git file naming a FIFO, and a linked worktree's commondir naming one. OpenRoot opens the place
// named; it must not wait on a FIFO.
func TestGitdirAndCommondirNamingAFifoDoNotHoldTheTurn(t *testing.T) {
	for _, kind := range []string{"gitdir", "commondir"} {
		t.Run(kind, func(t *testing.T) {
			_, dir := upstreamAndClone(t)
			work := dir.WorkingFolder()
			before, err := runner.Snapshot(dir)
			must(t, err)
			nested := filepath.Join(work, "n")
			must(t, os.MkdirAll(nested, 0o755))
			fifo := filepath.Join(work, "pipe")
			if err := mkfifo(fifo); err != nil {
				t.Skip("no FIFOs here:", err)
			}
			if kind == "gitdir" {
				write(t, filepath.Join(nested, ".git"), "gitdir: ../pipe\n")
			} else {
				gd := filepath.Join(work, "wt")
				must(t, os.MkdirAll(filepath.Join(gd, "refs"), 0o755))
				must(t, os.MkdirAll(filepath.Join(gd, "objects"), 0o755))
				write(t, filepath.Join(gd, "HEAD"), "ref: refs/heads/main\n")
				write(t, filepath.Join(gd, "commondir"), "../pipe\n")
				write(t, filepath.Join(nested, ".git"), "gitdir: ../wt\n")
			}
			write(t, filepath.Join(work, "own.txt"), "mine\n")
			heldBy(t, fifo, 20*time.Second, func() error { return runner.Diff(dir, before) })
		})
	}
}

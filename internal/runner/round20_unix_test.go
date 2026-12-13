//go:build !windows

package runner_test

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

// A file whose name holds a backslash followed by ".git" is refused by git's core.protectNTFS (on by default everywhere), which
// checks after a backslash as after a slash. The scan's takenForDotGit only looks at the start of a name, so git add fails and
// the turn loses its record.
func TestABackslashDotGitNameKeepsARecord(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, `foo\.git`), "x\n")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	if err := runner.Diff(dir, before); err != nil {
		t.Fatalf("Diff failed, so the turn has no record: %v", err)
	}
	if patch := readOut(t, dir, "diff.patch"); !strings.Contains(patch, "own.txt") {
		t.Errorf("diff.patch lacks own.txt:\n%s", patch)
	}
}

// Git takes a folder for a repository when its .git/HEAD is a link whose target starts "refs/" (validate_headref). The runner's
// looksLikeRepository requires a plain-file HEAD, so it does not keep the folder out of git add; git then finds a repository whose
// HEAD names no commit, refuses to add it, and the turn loses its record.
func TestANestedRepositoryWithALinkedHeadKeepsARecord(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	sub := filepath.Join(work, "sub")
	must(t, os.MkdirAll(filepath.Join(sub, ".git", "objects"), 0o755))
	must(t, os.MkdirAll(filepath.Join(sub, ".git", "refs", "heads"), 0o755))
	write(t, filepath.Join(sub, ".git", "refs", "heads", "main"), "garbage\n")
	must(t, os.Symlink("refs/heads/main", filepath.Join(sub, ".git", "HEAD")))
	write(t, filepath.Join(sub, "payload.txt"), "x\n")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	if err := runner.Diff(dir, before); err != nil {
		t.Fatalf("Diff failed, so the turn has no record: %v", err)
	}
	if patch := readOut(t, dir, "diff.patch"); !strings.Contains(patch, "own.txt") {
		t.Errorf("diff.patch lacks own.txt:\n%s", patch)
	}
}

// With the linked HEAD, git add opens the folder as a repository and reads its configuration, which is the agent's: an include
// naming a FIFO holds the snapshot until the deadline (ten minutes), and the turn then loses its record.
func TestANestedRepositoryWithALinkedHeadIncludingAFifoDoesNotHoldTheTurn(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	sub := filepath.Join(work, "sub")
	must(t, os.MkdirAll(filepath.Join(sub, ".git", "objects"), 0o755))
	must(t, os.MkdirAll(filepath.Join(sub, ".git", "refs", "heads"), 0o755))
	write(t, filepath.Join(sub, ".git", "refs", "heads", "main"), strings.Repeat("ab", 20)+"\n")
	must(t, os.Symlink("refs/heads/main", filepath.Join(sub, ".git", "HEAD")))
	fifo := filepath.Join(sub, ".git", "wait")
	must(t, mkfifo(fifo))
	write(t, filepath.Join(sub, ".git", "config"), "[include]\n\tpath = "+fifo+"\n")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	done := make(chan error, 1)
	go func() { done <- runner.Diff(dir, before) }()
	select {
	case err := <-done:
		must(t, err)
	case <-time.After(30 * time.Second):
		// Let git go, so the test leaves nothing behind.
		if w, err := os.OpenFile(fifo, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			w.Close()
		}
		<-done
		t.Fatal("Diff was held more than 30s by a FIFO the agent's nested repository includes")
	}
}

// Git takes a folder for a repository when .git/objects is anything it may enter (access X_OK), an executable plain file included;
// looksLikeRepository requires a folder. The runner lets git add into the folder, git finds a repository whose HEAD names no commit,
// refuses it, and the turn loses its record.
func TestANestedRepositoryWithAnExecutableObjectsFileKeepsARecord(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	sub := filepath.Join(work, "sub")
	must(t, os.MkdirAll(filepath.Join(sub, ".git", "refs"), 0o755))
	write(t, filepath.Join(sub, ".git", "HEAD"), "ref: refs/heads/main\n")
	must(t, os.WriteFile(filepath.Join(sub, ".git", "objects"), nil, 0o755))
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	if err := runner.Diff(dir, before); err != nil {
		t.Fatalf("Diff failed, so the turn has no record: %v", err)
	}
}

//go:build !windows

package runner_test

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/repoaccess"
	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

// A clone from a remote that accepts the connection and then says nothing is cut off: every call that leaves the process gets a
// timeout, and a stopped task must not wait on git. Fill has no context and no deadline, so the clone waits on the remote.
func TestReview68FillGivesUpOnARemoteThatNeverAnswers(t *testing.T) {
	isolateGit(t)
	was := repoaccess.StallLimit
	repoaccess.StallLimit = 2 * time.Second
	deadline := runner.CloneDeadline
	runner.CloneDeadline = 3 * time.Second
	t.Cleanup(func() { repoaccess.StallLimit = was; runner.CloneDeadline = deadline })
	t.Setenv("GUSTO_GITHUB_APP_ID", "")
	t.Setenv("GUSTO_GITHUB_APP_KEY", "")
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	var mu sync.Mutex
	var held []net.Conn
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			mu.Lock()
			held = append(held, conn)
			mu.Unlock()
		}
	}()
	dir := task.Dir(t.TempDir())
	must(t, dir.Make())
	spec := task.Spec{Repo: "https://" + listener.Addr().String() + "/owner/name.git", Ref: "HEAD"}
	finished := make(chan error, 1)
	go func() { finished <- runner.Fill(spec, dir) }()
	t.Cleanup(func() {
		listener.Close()
		mu.Lock()
		for _, conn := range held {
			conn.Close()
		}
		mu.Unlock()
		<-finished
	})
	select {
	case <-finished:
		finished <- nil
	case <-time.After(8 * time.Second):
		t.Fatal("Fill is still waiting on a remote that never answered after 8s: its git clone has no deadline and no context to stop it")
	}
}

// A file committed with CRLF line endings in a folder whose attributes say text=auto is clean to git: it does not convert a file
// whose copy in the index already has CRLF. A pull that brings such a file is the pull's, not the turn's.
func TestReview68PulledCRLFFileUnderTextAutoIsNotTheTurns(t *testing.T) {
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
	work := dir.WorkingFolder()

	// Somebody commits a file with CRLF endings as it is, bypassing the conversion (a file from before the attributes were added).
	blob := exec.Command("git", "-C", upstream, "hash-object", "-w", "--no-filters", "--stdin")
	blob.Stdin = strings.NewReader("one\r\ntwo\r\n")
	out, err := blob.Output()
	must(t, err)
	gitIn(t, upstream, "", "update-index", "--add", "--cacheinfo", "100644,"+strings.TrimSpace(string(out))+",legacy.txt")
	gitIn(t, upstream, "2026-01-02T00:00:00Z", "commit", "--quiet", "-m", "theirs")

	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "mine.txt"), "mine\n")
	gitIn(t, work, "", "pull", "--quiet", "--ff-only")
	if status, err := exec.Command("git", "-C", work, "status", "--porcelain", "--", "legacy.txt").Output(); err != nil || len(status) != 0 {
		t.Fatalf("git itself says legacy.txt is changed after the pull: %q %v", status, err)
	}
	own, has, _ := done(t, dir, before)
	if has && (strings.Contains(own, "legacy.txt") || !strings.Contains(own, "mine.txt")) {
		t.Errorf("turn.patch holds the pulled file, which git says is unchanged:\n%s", own)
	}
}

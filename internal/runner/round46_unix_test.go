//go:build !windows

package runner_test

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

func TestR46LiveWriterInOutDoesNotFailTheRecord(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			for _, n := range []string{"diff.patch", runner.OwnPatch, "unstaged.json"} {
				os.WriteFile(dir.OutFile(n), []byte("planted"), 0o644)
			}
		}
	}()
	failed := 0
	for i := 0; i < 15; i++ {
		before, err := runner.Snapshot(dir)
		must(t, err)
		write(t, filepath.Join(work, "x.txt"), "AGENT-x"+itoa(i)+"\n")
		if err := runner.Diff(dir, before); err != nil {
			failed++
			t.Logf("Diff %d failed: %v", i, err)
		}
	}
	close(stop)
	wg.Wait()
	if failed > 0 {
		t.Errorf("Diff failed %d of 15 times while a live process wrote into out/", failed)
	}
}

func TestR46OutRemovedByTheAgentStillKeepsARecord(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, "x.txt"), "AGENT-x\n")
	must(t, os.RemoveAll(dir.Out()))
	if err := runner.Diff(dir, before); err != nil {
		t.Fatalf("Diff failed with out/ removed: %v", err)
	}
	if b, err := os.ReadFile(dir.OutFile("diff.patch")); err != nil || !strings.Contains(string(b), "AGENT-x") {
		t.Errorf("no record: %v", err)
	}
}

func hexLines(n int, prefix string) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString(prefix)
		h := strings.Repeat("0", 40-len(itoa(i+1))) + itoa(i+1)
		b.WriteString(h + "\n")
	}
	return b.String()
}

const r46pad = "p1\np2\np3\np4\np5\np6\np7\np8\np9\np10\np11\np12\n"

func upAppend(t *testing.T, up, name, tok string) {
	old, _ := os.ReadFile(filepath.Join(up, name))
	write0(t, filepath.Join(up, name), string(old)+tok+"\n")
	sh(t, up, "add", "-A")
}

func TestR46ForcePushedUpstreamThenPullRebaseThenOwnCommit(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(up, "shared.txt"), "first\n"+r46pad)
	sh(t, up, "commit", "-qam", "base")
	sh(t, work, "pull", "-q", "--ff-only")
	before, err := runner.Snapshot(dir)
	must(t, err)
	upAppend(t, up, "shared.txt", "UP-4")
	sh(t, up, "commit", "-qm", "up")
	sh(t, work, "pull", "-q", "--ff-only")
	upAppend(t, up, "amend4.txt", "UP-5")
	sh(t, up, "commit", "-q", "--amend", "--no-edit")
	sh(t, work, "fetch", "-q")
	sh(t, work, "rebase", "--autostash", "-q", "origin/main")
	upAppend(t, up, "shared.txt", "UP-6")
	sh(t, up, "commit", "-qm", "up")
	sh(t, work, "pull", "-q", "--rebase", "--autostash")
	current, err := os.ReadFile(filepath.Join(work, "shared.txt"))
	must(t, err)
	write(t, filepath.Join(work, "shared.txt"), "AGENT-1\n"+strings.SplitN(string(current), "\n", 2)[1])
	sh(t, work, "add", "-A")
	sh(t, work, "commit", "-qm", "own")
	own, has, whole := done(t, dir, before)
	if !strings.Contains(whole, "+AGENT-1") {
		t.Fatalf("diff.patch lacks the agent's edit:\n%s", whole)
	}
	if has && !strings.Contains(own, "+AGENT-1") {
		t.Errorf("turn.patch is written and lacks the agent's own commit:\n%s", own)
	}
}

func TestR46ShallowFileOfManyNamesStallsTheTurnPatch(t *testing.T) {
	up, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	upstreamMoves(t, up)
	before, err := runner.Snapshot(dir)
	must(t, err)
	sh(t, work, "pull", "-q")
	write(t, filepath.Join(work, "x.txt"), "AGENT-x\n")
	write0(t, filepath.Join(work, ".git", "shallow"), hexLines(40000, ""))
	finished := make(chan error, 1)
	start := time.Now()
	go func() { finished <- runner.Diff(dir, before) }()
	select {
	case <-finished:
		t.Logf("Diff took %v", time.Since(start))
	case <-time.After(20 * time.Second):
		t.Fatalf("a .git/shallow of 40000 names (1.6 MB, far under the 64 MiB cap) held Diff for more than 20s")
	}
}

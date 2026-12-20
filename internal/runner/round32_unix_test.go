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

// A conflicted pull is resolved by the agent. However many "commit (merge)" lines the agent's HEAD log holds, the runner looks up
// which merge resolved the pull in one git process, and Diff finishes quickly.
const forgedN = 300

func TestForgedMergeLogLinesStartAGitProcessEachWhenAPullConflicted(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(work, "shared.txt"), "ONE\ntwo\nthree\n")
	gitIn(t, work, "", "commit", "--quiet", "-am", "mine")
	before, err := runner.Snapshot(dir)
	must(t, err)
	head := strings.TrimSpace(gitOutput(t, work, "rev-parse", "HEAD"))
	write(t, filepath.Join(upstream, "shared.txt"), "uno\ntwo\nthree\n")
	gitIn(t, upstream, "", "commit", "--quiet", "-am", "theirs")
	gitIn(t, work, "", "fetch", "--quiet")
	c := execGit(work, "-c", "user.name=x", "-c", "user.email=x@example.com", "merge", "--no-edit", "origin/main")
	_ = c
	write(t, filepath.Join(work, "shared.txt"), "ONE\ntwo\nthree\nmore\n")
	gitIn(t, work, "", "commit", "--quiet", "-am", "resolved")
	var forged strings.Builder
	for i := 0; i < forgedN; i++ {
		fmt.Fprintf(&forged, "%040x %s A <a@b> 1900000000 +0000\tcommit (merge): x\n", 0, head)
	}
	logPath := filepath.Join(work, ".git", "logs", "HEAD")
	old, err := os.ReadFile(logPath)
	must(t, err)
	// forged lines go before the real merge's entries
	lines := strings.SplitAfter(string(old), "\n")
	var out strings.Builder
	for _, l := range lines[:len(lines)-2] {
		out.WriteString(l)
	}
	out.WriteString(forged.String())
	for _, l := range lines[len(lines)-2:] {
		out.WriteString(l)
	}
	must(t, os.WriteFile(logPath, []byte(out.String()), 0o644))
	start := time.Now()
	must(t, runner.Diff(dir, before))
	took := time.Since(start)
	t.Logf("Diff took %v", took)
	if took > 3*time.Second {
		t.Errorf("Diff took %v for %d forged merge lines", took, forgedN)
	}
}

// However many "merge <name>: Fast-forward" lines the agent's HEAD log holds, packed-refs is read and indexed once.
func TestForgedFastForwardLinesScanPackedRefsEach(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	head := strings.TrimSpace(gitOutput(t, work, "rev-parse", "HEAD"))
	prefix := strings.Repeat("a", 200)
	var packed strings.Builder
	packed.WriteString("# pack-refs with: peeled fully-peeled sorted\n")
	for i := 0; i < packedN; i++ {
		fmt.Fprintf(&packed, "%040x refs/remotes/%s%06d\n", i+1, prefix, i)
	}
	write(t, filepath.Join(work, ".git", "packed-refs"), packed.String())
	var log strings.Builder
	for i := 0; i < linesN; i++ {
		fmt.Fprintf(&log, "%040x %s A <a@b> 1900000000 +0000\tmerge %s%06d: Fast-forward\n", 0, head, prefix, 999999)
	}
	f, err := os.OpenFile(filepath.Join(work, ".git", "logs", "HEAD"), os.O_APPEND|os.O_WRONLY, 0o644)
	must(t, err)
	_, err = f.WriteString(log.String())
	must(t, err)
	must(t, f.Close())
	write(t, filepath.Join(work, "mine.txt"), "m\n")
	start := time.Now()
	must(t, runner.Diff(dir, before))
	took := time.Since(start)
	t.Logf("Diff took %v", took)
	if took > 3*time.Second {
		t.Errorf("Diff took %v for %d log lines and a packed-refs of %d refs", took, linesN, packedN)
	}
}

const (
	packedN = 100_000
	linesN  = 3000
)

// Nested repositories on a branch kept only in packed-refs share a budget of bytes read from such files, so one 60 MB file linked
// into many of them does not make Snapshot read it for each.
func TestNestedRepositoriesSharingABigPackedRefsAreEachParsed(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	big := filepath.Join(t.TempDir(), "packed-refs")
	var packed strings.Builder
	packed.WriteString("# pack-refs with: peeled fully-peeled sorted\n")
	for i := 0; packed.Len() < 60<<20; i++ {
		fmt.Fprintf(&packed, "%040x refs/t/%d\n", i+1, i)
	}
	write(t, big, packed.String())
	for i := 0; i < nestedN; i++ {
		repo := filepath.Join(work, fmt.Sprintf("n%d", i), ".git")
		must(t, os.MkdirAll(filepath.Join(repo, "objects"), 0o755))
		must(t, os.MkdirAll(filepath.Join(repo, "refs"), 0o755))
		write(t, filepath.Join(repo, "HEAD"), "ref: refs/heads/main\n")
		must(t, os.Link(big, filepath.Join(repo, "packed-refs")))
	}
	start := time.Now()
	_, err := runner.Snapshot(dir)
	must(t, err)
	took := time.Since(start)
	t.Logf("Snapshot took %v", took)
	if took > 2*time.Second {
		t.Errorf("Snapshot took %v for %d nested repositories sharing one 60 MB packed-refs", took, nestedN)
	}
}

const nestedN = 8

func gitOutput(t *testing.T, folder string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", folder}, args...)...).Output()
	must(t, err)
	return string(out)
}

func execGit(folder string, args ...string) error {
	return exec.Command("git", append([]string{"-C", folder}, args...)...).Run()
}

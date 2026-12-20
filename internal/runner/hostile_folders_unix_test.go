//go:build !windows

package runner_test

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

const syscallNonblock = syscall.O_NONBLOCK

// mergeable checks the files of each merge base against both sides, but with two merge bases (a criss-cross) git first merges the
// bases into a virtual one, three ways, from their own merge base. A blob that unpacks huge in that deeper commit is read whole,
// and no size check ever saw it.
func TestCrissCrossDeeperBaseBlobIsNotChecked(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	head := gitOutIn(t, work, "rev-parse", "HEAD")
	headTree := gitOutIn(t, work, "ls-tree", "HEAD")

	bombFile := filepath.Join(t.TempDir(), "bomb")
	must(t, os.WriteFile(bombFile, nil, 0o644))
	const size = 300 << 20
	must(t, os.Truncate(bombFile, size))
	bombBlob := gitOutIn(t, work, "-c", "core.bigFileThreshold=1m", "hash-object", "-w", bombFile)
	must(t, os.Remove(bombFile))
	small := func(text string) string {
		command := exec.Command("git", "-C", work, "hash-object", "-w", "--stdin")
		command.Stdin = strings.NewReader(text)
		output, err := command.Output()
		must(t, err)
		return strings.TrimSpace(string(output))
	}
	withQ := func(blob string) string {
		return mktree(t, work, headTree+"\n100644 blob "+blob+"\tq.bin\n")
	}
	deep := broughtLooking(t, work, withQ(bombBlob), head)
	one := broughtLooking(t, work, withQ(small("one\n")), deep)
	other := broughtLooking(t, work, withQ(small("other\n")), deep)
	settled := withQ(small("settled\n"))
	start := broughtLooking(t, work, settled, one, other)
	gitIn(t, work, "", "reset", "--quiet", "--hard", start)
	tip := broughtLooking(t, work, settled, other, one)
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(work, ".git", "FETCH_HEAD"), tip+"\t\tbranch 'a' of elsewhere\n")
	write(t, filepath.Join(work, ".git", "MERGE_HEAD"), tip+"\n")
	write(t, filepath.Join(work, "own.txt"), "mine\n")

	shim := t.TempDir()
	log := filepath.Join(shim, "rss.log")
	script := "#!/bin/sh\n/usr/bin/time -l -o \"$RSSLOG.$$\" /usr/bin/git \"$@\"\ns=$?\n" +
		"printf '%s\\t%s\\n' \"$(grep 'maximum resident' \"$RSSLOG.$$\" | awk '{print $1}')\" \"$*\" | cut -c1-200 >> \"$RSSLOG\"\n" +
		"rm -f \"$RSSLOG.$$\"\nexit $s\n"
	must(t, os.WriteFile(filepath.Join(shim, "git"), []byte(script), 0o755))
	t.Setenv("RSSLOG", log)
	t.Setenv("PATH", shim+string(os.PathListSeparator)+os.Getenv("PATH"))
	must(t, runner.Diff(dir, before))

	file, err := os.Open(log)
	must(t, err)
	defer file.Close()
	scanner := bufio.NewScanner(file)
	var most int64
	var which string
	for scanner.Scan() {
		rss, command, _ := strings.Cut(scanner.Text(), "\t")
		if n, err := strconv.ParseInt(rss, 10, 64); err == nil && n > most {
			most, which = n, command
		}
	}
	t.Logf("largest git: %d MB: %s", most>>20, which)
	if most > size/2 {
		t.Errorf("a git the runner ran took %d MB reading a blob the size checks never saw: %s", most>>20, which)
	}
}

// On a case-insensitive file system (macOS's default) git opens .gitignore and finds .GITIGNORE. The scan matches the names
// exactly, so a FIFO named .GITIGNORE is not seen, and git waits on it until the deadline, then the turn fails.
func TestCaseFoldedIgnoreFileFifoHoldsTheTurn(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	probe := filepath.Join(work, "Probe")
	write(t, probe, "")
	_, err := os.Stat(filepath.Join(work, "probe"))
	must(t, os.Remove(probe))
	if err != nil {
		t.Skip("the file system tells names apart by case")
	}
	before, err := runner.Snapshot(dir)
	must(t, err)
	must(t, os.MkdirAll(filepath.Join(work, "d"), 0o755))
	fifo := filepath.Join(work, "d", ".GITIGNORE")
	must(t, mkfifo(fifo))
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	done := make(chan error, 1)
	go func() { done <- runner.Diff(dir, before) }()
	select {
	case err := <-done:
		must(t, err)
	case <-time.After(20 * time.Second):
		for range 50 {
			if f, err := os.OpenFile(fifo, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
				f.Close()
			}
			select {
			case <-done:
				t.Fatal("the turn was held 20s by a FIFO named .GITIGNORE")
			case <-time.After(100 * time.Millisecond):
			}
		}
		t.Fatal("the turn was held 20s by a FIFO named .GITIGNORE")
	}
}

// Telling the turn's changes apart asks check-ignore about each file the start's commit has and the runner's tree lacks. Files
// committed under a folder that is now a nested repository are such files, and check-ignore opens that repository's .gitignore,
// which the scan never looked at: a FIFO there holds the turn until the 10-minute deadline.
func TestFifoIgnoreFileInANestedRepositoryHoldsTheTurn(t *testing.T) {
	upstream, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(upstream, "sub-file"), "x\n")
	must(t, os.MkdirAll(filepath.Join(work, "sub"), 0o755))
	write(t, filepath.Join(work, "sub", "tracked.txt"), "tracked by the top repository\n")
	gitIn(t, work, "2026-01-01T00:00:00Z", "add", "sub/tracked.txt")
	gitIn(t, work, "2026-01-01T00:00:00Z", "commit", "--quiet", "-m", "sub")
	gitIn(t, filepath.Join(work, "sub"), "", "init", "--quiet")
	gitIn(t, filepath.Join(work, "sub"), "2026-01-01T00:00:00Z", "commit", "--quiet", "--allow-empty", "-m", "n")
	upstreamMoves(t, upstream)
	before, err := runner.Snapshot(dir)
	must(t, err)
	gitIn(t, work, "", "pull", "--quiet", "--no-rebase", "--no-edit")
	fifo := filepath.Join(work, "sub", ".gitignore")
	if err := mkfifo(fifo); err != nil {
		t.Skip("no FIFOs here:", err)
	}
	done := make(chan error, 1)
	go func() { done <- runner.Diff(dir, before) }()
	select {
	case err := <-done:
		must(t, err)
	case <-time.After(20 * time.Second):
		for i := 0; i < 50; i++ {
			if f, err := os.OpenFile(fifo, os.O_WRONLY|syscallNonblock, 0); err == nil {
				f.Close()
			}
			select {
			case <-done:
				i = 50
			case <-time.After(100 * time.Millisecond):
			}
		}
		t.Fatal("the turn was still held after 20s by a FIFO .gitignore inside a nested repository")
	}
}

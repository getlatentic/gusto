//go:build !windows

package runner_test

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

// broughtLooking makes a commit of tree with parents, dated before any turn, and returns its name.
func broughtLooking(t *testing.T, work, tree string, parents ...string) string {
	t.Helper()
	args := []string{"-C", work, "-c", "user.name=x", "-c", "user.email=x@x", "commit-tree", tree, "-m", "looks brought"}
	for _, parent := range parents {
		args = append(args, "-p", parent)
	}
	command := exec.Command("git", args...)
	command.Env = append(os.Environ(), "GIT_COMMITTER_DATE=2020-01-01T00:00:00Z", "GIT_AUTHOR_DATE=2020-01-01T00:00:00Z")
	output, err := command.Output()
	must(t, err)
	return strings.TrimSpace(string(output))
}

// mktree writes a tree from ls-tree lines.
func mktree(t *testing.T, work, lines string) string {
	t.Helper()
	command := exec.Command("git", "-C", work, "mktree")
	command.Stdin = strings.NewReader(lines)
	output, err := command.Output()
	must(t, err)
	return strings.TrimSpace(string(output))
}

// An untracked nested repository whose HEAD is a FIFO holds the snapshot until the deadline, then fails the turn: `ls-files -o`
// (and `add -A`) open the nested HEAD to decide whether the folder is a repository.
func TestNestedHeadFifoHoldsTheTurn(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	nested := filepath.Join(work, "sub", ".git")
	must(t, os.MkdirAll(filepath.Join(nested, "objects"), 0o755))
	must(t, os.MkdirAll(filepath.Join(nested, "refs"), 0o755))
	head := filepath.Join(nested, "HEAD")
	if err := mkfifo(head); err != nil {
		t.Skip("no FIFOs here:", err)
	}
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	done := make(chan error, 1)
	go func() { done <- runner.Diff(dir, before) }()
	select {
	case err := <-done:
		must(t, err)
	case <-time.After(30 * time.Second):
		// Release git: a writer that opens and closes gives the reader EOF.
		for range 5 {
			if f, err := os.OpenFile(head, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
				f.Close()
			}
			time.Sleep(100 * time.Millisecond)
		}
		<-done
		t.Fatal("the turn was held 30s (until the 10-minute deadline in production) by a nested repository whose HEAD is a FIFO")
	}
}

// A brought commit whose tree fans out into a million paths from a handful of tiny objects makes the runner buffer every path in
// its own memory: diff-tree -r output is read whole by filesFit, deletedPaths and ignoredOf, with no cap on entries.
func TestTreeBombIsBufferedWhole(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	head := gitOutIn(t, work, "rev-parse", "HEAD")
	blob := strings.TrimSpace(func() string {
		command := exec.Command("git", "-C", work, "hash-object", "-w", "--stdin")
		command.Stdin = strings.NewReader("x\n")
		output, err := command.Output()
		must(t, err)
		return string(output)
	}())
	const fanout, levels = 32, 4
	mode, kind, object := "100644", "blob", blob
	for range levels {
		var lines strings.Builder
		for i := range fanout {
			fmt.Fprintf(&lines, "%s %s %s\te%02d\n", mode, kind, object, i)
		}
		mode, kind, object = "040000", "tree", mktree(t, work, lines.String())
	}
	bomb := broughtLooking(t, work, object, head)
	write(t, filepath.Join(work, ".git", "FETCH_HEAD"), bomb+"\t\tbranch 'x' of elsewhere\n")
	write(t, filepath.Join(work, ".git", "MERGE_HEAD"), bomb+"\n")
	write(t, filepath.Join(work, "own.txt"), "mine\n")

	runtime.GC()
	var start, end runtime.MemStats
	runtime.ReadMemStats(&start)
	must(t, runner.Diff(dir, before))
	runtime.ReadMemStats(&end)
	allocated := end.TotalAlloc - start.TotalAlloc
	t.Logf("runner allocated %d MB for a diff.patch of %d bytes", allocated>>20, len(readOut(t, dir, "diff.patch")))
	if allocated > 128<<20 {
		t.Errorf("the runner allocated %d MB reading a tree of %d paths made of %d small objects", allocated>>20, 1<<20, levels+1)
	}
}

// filesFit checks the blobs that differ between the merged side and the tip, and between the start's commit and the tip, but not
// the merge base merge-tree reads. With two brought tips forking from a brought commit that holds a blob that unpacks huge, the
// second merge's base is that commit, and git reads the blob whole.
func TestMergeBaseBlobIsNotChecked(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	head := gitOutIn(t, work, "rev-parse", "HEAD")
	headTree := gitOutIn(t, work, "ls-tree", "HEAD")

	bombFile := filepath.Join(t.TempDir(), "bomb")
	must(t, os.WriteFile(bombFile, nil, 0o644))
	const size = 300 << 20
	must(t, os.Truncate(bombFile, size))
	// Streamed into a pack, so making it does not itself take the memory measured below.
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
	forked := broughtLooking(t, work, withQ(bombBlob), head)
	left := broughtLooking(t, work, withQ(small("left\n")), forked)
	right := broughtLooking(t, work, withQ(small("right\n")), forked)
	write(t, filepath.Join(work, ".git", "FETCH_HEAD"), left+"\t\tbranch 'a' of elsewhere\n"+right+"\t\tbranch 'b' of elsewhere\n")
	write(t, filepath.Join(work, ".git", "MERGE_HEAD"), left+"\n"+right+"\n")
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

// A nested repository the start recorded, replaced by the turn with a link to another folder holding a repository, is recorded as
// a gitlink to that repository's commit instead of as the link it is: nestedRepos' os.Lstat(path/.git) follows the link at path.
func TestNestedRepositoryReplacedByALinkIsRecordedAsTheLink(t *testing.T) {
	sub, diff := nestedClone(t)
	elsewhere := filepath.Join(t.TempDir(), "other")
	must(t, os.MkdirAll(elsewhere, 0o755))
	gitIn(t, elsewhere, "", "init", "--quiet")
	write(t, filepath.Join(elsewhere, "b"), "2\n")
	gitIn(t, elsewhere, "", "add", "b")
	gitIn(t, elsewhere, "", "commit", "--quiet", "-m", "2")
	must(t, os.RemoveAll(sub))
	must(t, os.Symlink(elsewhere, sub))
	if whole := diff(); !strings.Contains(whole, "new file mode 120000") {
		t.Errorf("diff.patch does not record vendor/lib as the link the turn made:\n%s", whole)
	}
}

// A .gitignore or .gitattributes that is a FIFO would hold staging: git opens it to read its patterns without checking it is a
// regular file. One in a folder leaves that folder out and the rest is recorded; one at the top, which no folder can be left out
// around, keeps the record at once, saying nothing of the folder was recorded and why.
func TestIgnoreFileFifoHoldsTheTurn(t *testing.T) {
	for _, name := range []string{"d/.gitignore", ".gitattributes"} {
		t.Run(filepath.Base(name), func(t *testing.T) {
			_, dir := upstreamAndClone(t)
			work := dir.WorkingFolder()
			before, err := runner.Snapshot(dir)
			must(t, err)
			fifo := filepath.Join(work, name)
			must(t, os.MkdirAll(filepath.Dir(fifo), 0o755))
			if err := mkfifo(fifo); err != nil {
				t.Skip("no FIFOs here:", err)
			}
			write(t, filepath.Join(work, "own.txt"), "mine\n")
			done := make(chan error, 1)
			go func() { done <- runner.Diff(dir, before) }()
			select {
			case err := <-done:
				must(t, err)
				if name == ".gitattributes" {
					if listed, _ := readMaybe(dir.OutFile(runner.UnstagedList)); !strings.Contains(listed, `"All":true`) ||
						!strings.Contains(listed, ".gitattributes") {
						t.Errorf("a FIFO at the top is not named as why nothing was recorded: %s", listed)
					}
					return
				}
				if whole := readOut(t, dir, "diff.patch"); !strings.Contains(whole, "own.txt") {
					t.Errorf("diff.patch leaves out the turn's file:\n%s", whole)
				}
			case <-time.After(15 * time.Second):
				for range 5 {
					if f, err := os.OpenFile(fifo, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
						f.Close()
					}
					time.Sleep(100 * time.Millisecond)
				}
				<-done
				t.Fatalf("the turn was held 15s (until the 10-minute deadline in production, then failed) by %s as a FIFO", name)
			}
		})
	}
}

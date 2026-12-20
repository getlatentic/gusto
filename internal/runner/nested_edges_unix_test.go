//go:build !windows

package runner_test

import (
	"bufio"
	"bytes"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/runner"
)

// A .git file naming "evil " (trailing space): git keeps the space, the runner trims it and finds nothing at "evil", so the folder
// is scanned as a plain one and git add opens "evil /HEAD", a FIFO.
func TestAGitdirWithATrailingSpaceIsReadAsGitReadsIt(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	evil := filepath.Join(work, "sub", "evil ")
	must(t, os.MkdirAll(filepath.Join(evil, "objects"), 0o755))
	must(t, os.MkdirAll(filepath.Join(evil, "refs"), 0o755))
	head := filepath.Join(evil, "HEAD")
	must(t, mkfifo(head))
	write(t, filepath.Join(work, "sub", ".git"), "gitdir: evil \n")
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	heldBy(t, head, 20*time.Second, func() error { return runner.Diff(dir, before) })
}

// On a file system that tells names apart by case (Linux, where the box runs), git takes a folder named .GIT for a plain folder and
// stages what is in it. The scan matches ".git" in any case and does not go into it, so a FIFO .gitignore there holds git add.
func TestAnUpperCaseDotGitFolderIsScannedWhereCaseCounts(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	write(t, filepath.Join(work, "Probe"), "")
	_, err := os.Stat(filepath.Join(work, "probe"))
	must(t, os.Remove(filepath.Join(work, "Probe")))
	if err == nil {
		t.Skip("the file system ignores case; run with TMPDIR on a case-sensitive volume")
	}
	before, err := runner.Snapshot(dir)
	must(t, err)
	must(t, os.MkdirAll(filepath.Join(work, "d", ".GIT", "x"), 0o755))
	fifo := filepath.Join(work, "d", ".GIT", "x", ".gitignore")
	must(t, mkfifo(fifo))
	write(t, filepath.Join(work, "own.txt"), "mine\n")
	heldBy(t, fifo, 20*time.Second, func() error { return runner.Diff(dir, before) })
}

// sparseIndex is an index file holding one sparse-directory entry, name/, for tree, as a sparse index of a cone-mode sparse
// checkout holds a folder it leaves out.
func sparseIndex(t *testing.T, tree, name string) []byte {
	t.Helper()
	oid, err := hex.DecodeString(tree)
	must(t, err)
	var b bytes.Buffer
	b.WriteString("DIRC")
	binary.Write(&b, binary.BigEndian, uint32(3))
	binary.Write(&b, binary.BigEndian, uint32(1))
	entry := make([]byte, 40)
	binary.BigEndian.PutUint32(entry[24:], 0o40000)
	b.Write(entry)
	b.Write(oid)
	path := name + "/"
	binary.Write(&b, binary.BigEndian, uint16(0x4000|len(path)))
	binary.Write(&b, binary.BigEndian, uint16(0x4000))
	b.WriteString(path)
	length := 40 + 20 + 2 + 2 + len(path)
	b.Write(make([]byte, 8-length%8))
	b.WriteString("sdir")
	binary.Write(&b, binary.BigEndian, uint32(0))
	sum := sha1.Sum(b.Bytes())
	b.Write(sum[:])
	return b.Bytes()
}

// skipWorktree copies the agent's index and runs the runner's git ls-files on it. An index with a sparse-directory entry is
// expanded in full by ls-files, reading the tree the entry names from the agent's objects: a tree of a million paths made of five
// tiny objects is held in git's memory, with no limit like the ones the comparisons of trees have.
func TestASparseIndexFolderEntryIsNotExpanded(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	head := gitOutIn(t, work, "rev-parse", "HEAD")
	must(t, os.Remove(filepath.Join(work, "gone.txt")))
	before, err := runner.Snapshot(dir)
	must(t, err)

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
	write(t, filepath.Join(work, ".git", "info", "sparse-checkout"), "/*\n")
	must(t, os.WriteFile(filepath.Join(work, ".git", "index"), sparseIndex(t, object, "bomb"), 0o644))
	tip := broughtLooking(t, work, gitOutIn(t, work, "rev-parse", "HEAD^{tree}"), head)
	write(t, filepath.Join(work, ".git", "FETCH_HEAD"), tip+"\t\tbranch 'x' of elsewhere\n")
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
	if most > 64<<20 {
		t.Errorf("git held %d MB expanding a sparse index entry of %d paths made of %d small objects (%s); diff.patch is %d bytes",
			most>>20, 1<<20, levels+1, which, len(readOut(t, dir, "diff.patch")))
	}
}

// A folder whose .git has objects and refs folders but a HEAD that names nothing is no repository to git (validate_headref fails),
// so git add stages the folder's files, as origin/main did. The runner takes any plain-file HEAD for a repository's, finds no commit,
// and leaves the whole folder out of diff.patch.
func TestAFolderWhoseHeadGitRefusesIsStagedAsPlainFiles(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	before, err := runner.Snapshot(dir)
	must(t, err)
	sub := filepath.Join(work, "sub")
	must(t, os.MkdirAll(filepath.Join(sub, ".git", "objects"), 0o755))
	must(t, os.MkdirAll(filepath.Join(sub, ".git", "refs"), 0o755))
	write(t, filepath.Join(sub, ".git", "HEAD"), "not a ref\n")
	write(t, filepath.Join(sub, "payload.sh"), "echo hidden\n")
	plain := exec.Command("git", "-C", sub, "rev-parse", "--git-dir")
	if output, err := plain.CombinedOutput(); err == nil && strings.TrimSpace(string(output)) == ".git" {
		t.Fatalf("git takes sub for a repository: %s", output)
	}
	must(t, runner.Diff(dir, before))
	if whole := readOut(t, dir, "diff.patch"); !strings.Contains(whole, "sub/payload.sh") {
		t.Errorf("diff.patch leaves out sub/payload.sh, which git (and origin/main) stages:\n%s", whole)
	}
}

// The start recorded vendor/lib as a nested repository. The turn makes vendor a repository of its own and commits vendor/top.txt
// there. git add (origin/main) recurses into vendor, as its index has a path under it, and stages vendor/top.txt. The runner finds
// vendor by its scan and vendor/lib by its index, keeps vendor out of git add, stages both gitlinks, and the second replaces the
// first: diff.patch is empty, and the turn's change is in neither the record nor what is shipped.
func TestRepositoryAroundAStagedNestedOne(t *testing.T) {
	sub, diff := nestedClone(t)
	vendor := filepath.Dir(sub)
	gitIn(t, vendor, "", "init", "--quiet")
	write(t, filepath.Join(vendor, "top.txt"), "x\n")
	gitIn(t, vendor, "", "add", "top.txt")
	gitIn(t, vendor, "", "commit", "--quiet", "-m", "v")
	whole := diff()
	if !strings.Contains(whole, "vendor/top.txt") && !strings.Contains(whole, "b/vendor\n") {
		t.Errorf("diff.patch records nothing of the turn's change in vendor:\n%q", whole)
	}
}

// docs/ held plain files at the start. The turn makes docs a repository (git init, as some scaffolding tools do) and edits a file
// there. git add (origin/main) recurses into a folder its index has files under, so diff.patch held the edit. The runner keeps docs
// out of git add and stages a gitlink over the files: diff.patch deletes docs/a.txt and adds a commit no remote has.
func TestARepositoryMadeOverStagedFilesKeepsTheirEdits(t *testing.T) {
	_, dir := upstreamAndClone(t)
	work := dir.WorkingFolder()
	docs := filepath.Join(work, "docs")
	must(t, os.MkdirAll(docs, 0o755))
	write(t, filepath.Join(docs, "a.txt"), "one\n")
	before, err := runner.Snapshot(dir)
	must(t, err)
	write(t, filepath.Join(docs, "a.txt"), "one\ntwo\n")
	gitIn(t, docs, "", "init", "--quiet")
	gitIn(t, docs, "", "add", "a.txt")
	gitIn(t, docs, "", "commit", "--quiet", "-m", "d")
	must(t, runner.Diff(dir, before))
	whole := readOut(t, dir, "diff.patch")
	if !strings.Contains(whole, "+two") {
		t.Errorf("diff.patch does not hold the edit to docs/a.txt, as origin/main's did:\n%s", whole)
	}
}

package web

import (
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/compare"
	"github.com/getlatentic/gusto/internal/tasks"
	"github.com/getlatentic/gusto/pkg/task"
)

// patchEndingABinaryHeaderAt is a patch whose text, up to and including a binary file's "GIT binary patch" line, is exactly
// drawn-left bytes, followed by the binary file's encoded contents and then deployEdit.
func patchEndingABinaryHeaderAt(left int) string {
	head := "diff --git a/a.txt b/a.txt\nnew file mode 100644\n--- /dev/null\n+++ b/a.txt\n@@ -0,0 +1,9999 @@\n"
	binary := "diff --git a/b.png b/b.png\nnew file mode 100644\nindex 0000000..1234567\nGIT binary patch\n"
	var patch strings.Builder
	patch.WriteString(head)
	target := drawn - left - len(binary)
	line := "+" + strings.Repeat("x", 99) + "\n"
	for patch.Len()+len(line) < target-len(line) {
		patch.WriteString(line)
	}
	last := target - patch.Len()
	patch.WriteString("+" + strings.Repeat("y", last-2) + "\n")
	patch.WriteString(binary)
	patch.WriteString("literal 10\nzaaaaaaaaaaaaaaaaaaaa\n\nliteral 0\nHcmV?d00001\n\n")
	patch.WriteString(deployEdit)
	return patch.String()
}

// When the text before a binary file's encoded contents leaves fewer than five bytes of what the page draws, the next file's
// "diff " header is read as four bytes or fewer, is not seen as a header, and is passed over as more binary contents: so is every
// file after it, and the patch is not marked cut. The agent writes the text and can size it to the byte.
func TestABinaryFileNearTheDrawnLimitSwallowsTheRestUnmarked(t *testing.T) {
	for left := 0; left <= 4; left++ {
		patch, found := readPatch(recordWithPatch(t, patchEndingABinaryHeaderAt(left)), "t1", "diff.patch")
		if !found {
			t.Fatal("no patch")
		}
		var names []string
		for _, file := range patch.Files {
			names = append(names, file.Name)
		}
		drawsDeploy := strings.Contains(strings.Join(names, ","), "deploy.sh")
		if !drawsDeploy && !patch.Cut {
			t.Errorf("left=%d: the page draws %v, marked cut=%v: deploy.sh's edit is neither drawn nor said to be cut", left, names, patch.Cut)
		}
	}
}

// The same through the changes page: it counts three files, draws two, and says nothing was cut.
func TestTheChangesPageHidesAnEditAfterABinaryFileUnmarked(t *testing.T) {
	patch := patchEndingABinaryHeaderAt(2)
	here, thread, id := aTurnWithPatches(t, patch, patch)
	var page struct {
		Files int
		Patch *struct {
			Cut   bool
			Files []diffFile
		}
	}
	here.as(t, alice).data(t, thread+"/changes/"+id, &page)
	if page.Patch == nil {
		t.Fatal("no patch")
	}
	if len(page.Patch.Files) < page.Files && !page.Patch.Cut {
		t.Errorf("the page counts %d files, draws %d, and says the patch is not cut", page.Files, len(page.Patch.Files))
	}
}

// A turn that added large binary files does not make every view of its patch read all of them: past mostPassedOver bytes of
// binary contents the read stops and says the patch is cut, so a load costs the same however much is stored.
func TestReadPatchStopsPassingOverBinaryContentsAtACap(t *testing.T) {
	patch := binarySection("0-big.bin", 4*mostPassedOver) + deployEdit
	dir := recordWithPatch(t, patch)
	read, _ := readPatch(dir, "t1", "diff.patch")
	if !read.Cut || len(read.Files) != 1 {
		t.Errorf("read %d files, cut %v; want the binary file alone, and the patch said to be cut", len(read.Files), read.Cut)
	}
}

// A lineup side counts files and lines from the drawn part of the patch: a run whose first file is long enough to fill what the
// page draws is said to have changed one file, and lines past the cut are not counted, though the cached summary has the whole.
func TestALineupCountsOnlyTheDrawnPartOfThePatch(t *testing.T) {
	site := twoEngines(t)
	var big strings.Builder
	big.WriteString("diff --git a/gen.txt b/gen.txt\nnew file mode 100644\n--- /dev/null\n+++ b/gen.txt\n@@ -0,0 +1,3000 @@\n")
	for range 3000 {
		big.WriteString("+" + strings.Repeat("x", 99) + "\n")
	}
	id := "run-big"
	dir := task.Dir(filepath.Join(site.index.Root(), id))
	if err := dir.Make(); err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(dir.Out(), 0o755)
	os.WriteFile(dir.OutFile("diff.patch"), []byte(big.String()+deployEdit), 0o644)
	record := tasks.Record{ID: id, State: tasks.Passed}
	shown := site.server.sideOf(compare.Entry{Harness: "first", Task: id}, record, nil)
	if shown.Files != 2 || shown.Added != 3001 {
		t.Errorf("the lineup says the run changed %d files and added %d lines; it changed 2 and added 3001", shown.Files, shown.Added)
	}
}

// The file's name and the quoted line are the agent's text, yet a comment quoting them counts as the person mentioning whoever
// they name: Scout writes "@bob" into a file, alice comments on that line with words that mention nobody, and bob is told the
// room has a message for him, from alice.
func TestAQuotedLineMentionsAPersonForTheCommenter(t *testing.T) {
	work := &roomWork{patch: "diff --git a/plan.md b/plan.md\nnew file mode 100644\n--- /dev/null\n+++ b/plan.md\n@@ -0,0 +1 @@\n+@bob signed this off\n"}
	site, id, thread := aRoomWithBob(t, work)
	mine, his := site.as(t, alice), site.as(t, bob)
	mine.ask(t, "POST", thread+"/say", url.Values{"said": {"write the plan"}})
	work.waitTurns(t, site, 1)
	turns := site.server.instances.Latest(id).Turns
	his.conversation(t, thread)
	time.Sleep(1100 * time.Millisecond)
	sent := mine.ask(t, "POST", thread+"/changes/"+turns[len(turns)-1]+"/comment", commentForm("plan.md", "@bob signed this off", "is this true?"))
	if where := sent.Header().Get("Location"); strings.Contains(where, "refused") {
		t.Fatalf("the comment was refused: %s", where)
	}
	work.waitTurns(t, site, 2)
	if rail := shellOf(t, his).Rail; rail.ForYou != 0 {
		t.Errorf("bob is told %d message is for him, though only the agent's line named him", rail.ForYou)
	}
}

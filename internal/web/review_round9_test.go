package web

import (
	"bufio"
	"fmt"
	"io"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

// A rename's "rename from" and "rename to" lines carry no a/ or b/ prefix, yet the parser strips one: a file moved into a folder
// named a or b, or out of one, is named without that folder. This is git's own output for `git mv top.txt a/top.txt` and
// `git mv a/conf.txt b/moved.txt`.
func TestARenameIntoAFolderNamedAOrBKeepsTheFolder(t *testing.T) {
	files := parseDiff("diff --git a/top.txt b/a/top.txt\nsimilarity index 100%\nrename from top.txt\nrename to a/top.txt\n" +
		"diff --git a/a/conf.txt b/b/moved.txt\nsimilarity index 100%\nrename from a/conf.txt\nrename to b/moved.txt\n")
	if len(files) != 2 {
		t.Fatalf("read %d files", len(files))
	}
	if files[0].Name != "a/top.txt" {
		t.Errorf("top.txt moved to a/top.txt is named %q", files[0].Name)
	}
	if files[1].Name != "b/moved.txt" || files[1].From != "a/conf.txt" {
		t.Errorf("a/conf.txt moved to b/moved.txt is named %q, from %q", files[1].Name, files[1].From)
	}
}

// Through the page: the changes name the moved file "top.txt", a comment on the file it really is, a/top.txt, is refused as not
// among the reply's changes, and a comment the page offers tells the agent about top.txt, a file that is not there.
func TestACommentOnAFileMovedIntoFolderANamesIt(t *testing.T) {
	patch := "diff --git a/top.txt b/a/top.txt\nsimilarity index 100%\nrename from top.txt\nrename to a/top.txt\n"
	here, thread, id := aTurnWithPatches(t, patch, patch)
	ada := here.as(t, alice)
	var page changesJSON
	ada.data(t, thread+"/changes/"+id, &page)
	if page.Patch == nil || len(page.Patch.Files) != 1 || page.Patch.Files[0].Name != "a/top.txt" {
		t.Errorf("the changes show %+v", page.Patch)
	}
	sent := ada.ask(t, "POST", thread+"/changes/"+id+"/comment", url.Values{"file": {"a/top.txt"}, "quote": {""}, "line": {"1"},
		"side": {"new"}, "said": {"why move it?"}})
	if where := sent.Header().Get("Location"); strings.Contains(where, "refused") {
		t.Errorf("a comment on a/top.txt, the file the reply moved, is refused: %s", where)
	}
}

// readPatch counts the binary contents it passes over by the bytes of each line it kept, and when little of what the page draws is
// left it keeps only six bytes of each 67-byte line: a binary file after text that fills the page to the byte is counted at a
// tenth of its size, so a page load reads on through about 180 MB of it, not the 16 MB the cap promises, before it stops.
func TestBinaryContentsNearTheDrawnLimitAreCountedWhole(t *testing.T) {
	head := patchEndingABinaryHeaderAt(0)
	head = head[:strings.Index(head, "literal 10\n")]
	binary := binarySection("b.png", 8*mostPassedOver)
	binary = binary[strings.Index(binary, "literal "):]
	source := &countingReader{from: strings.NewReader(head + binary + deployEdit)}
	read := patchReading{left: drawn}
	read.all(bufio.NewReaderSize(source, 64<<10))
	if most := int64(drawn + mostPassedOver + 2<<20); source.read > most {
		t.Errorf("one read of the patch took in %d MB, passing over binary contents; the cap is %d MB", source.read>>20, mostPassedOver>>20)
	}
}

type countingReader struct {
	from io.Reader
	read int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.from.Read(p)
	c.read += int64(n)
	return n, err
}

// GET /api/jobs/{id} says which files a turn changed from the whole difference, so a program reading a turn that pulled is told
// the pull's files are the turn's, though the conversation, its file chips and its changes leave them out.
func TestTheTurnAPILeavesAPullsFilesOut(t *testing.T) {
	here, _, id := aTurnThatPulled(t)
	record, _ := here.server.index.Get(id)
	if changed := here.server.turnOf(record).Changed; slices.Contains(changed, "pulled.txt") {
		t.Errorf("the turn API says the turn changed %v; pulled.txt was brought by a pull", changed)
	}
}

// A turn that wrote a folder of many small files, as `npm install` with no .gitignore does, has a summary past an eighth of the
// cache, which is never kept: every conversation's room-files list, every changes page, and every comment (namesFile) reads the
// whole patch again, and the room-files list does so for each such turn in the conversation.
func TestAManyFilePatchIsKept(t *testing.T) {
	var patch strings.Builder
	for i := range 80_000 {
		fmt.Fprintf(&patch, "diff --git a/node_modules/p%d/index.js b/node_modules/p%d/index.js\nnew file mode 100644\nindex 0000000..1234567\n--- /dev/null\n+++ b/node_modules/p%d/index.js\n@@ -0,0 +1 @@\n+module.exports = %d\n", i, i, i, i)
	}
	dir := recordWithPatch(t, patch.String())
	cache := newPatchCache()
	cache.summary(dir, "diff.patch")
	if len(cache.entries) == 0 {
		start := time.Now()
		for range 5 {
			cache.summary(dir, "diff.patch")
		}
		t.Errorf("a %d MB patch of 80,000 files is not kept, so each of 5 reads of it reads it again (%v in all)", patch.Len()>>20,
			time.Since(start).Round(time.Millisecond))
	}
}

// The quote is cut at 800 bytes before it is cut at 200 characters with "…": a line of 4-byte characters (emoji, many CJK
// extension characters) longer than 200 is cut to exactly 200 by bytes, and quoted as if whole.
func TestAQuoteCutByBytesSaysItIsCut(t *testing.T) {
	line := strings.Repeat("😀", 250)
	form := url.Values{"file": {"a.txt"}, "quote": {line}, "line": {"1"}, "side": {"new"}, "said": {"why?"}}
	r := httptest.NewRequest("POST", "/", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	comment, err := commentOf(r)
	if err != nil {
		t.Fatal(err)
	}
	if message := comment.message(); !strings.Contains(message, "…") {
		t.Errorf("a 250-character line is quoted with no mark that it was cut: %q", message)
	}
}

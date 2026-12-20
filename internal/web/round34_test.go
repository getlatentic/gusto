package web

import (
	"archive/zip"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/apps"
	"github.com/getlatentic/gusto/internal/tasks"
	"github.com/getlatentic/gusto/pkg/task"
)

func writeXlsx(t *testing.T, sheet string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "book.xlsx")
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(out)
	w, _ := zw.Create("xl/worksheets/sheet1.xml")
	w.Write([]byte(`<worksheet><sheetData><row>` + sheet + `</row></sheetData></worksheet>`))
	zw.Close()
	out.Close()
	return path
}

// A cell reference with no letters, or a shared-string index below zero, is a malformed file an agent may leave; the viewer must
// answer it, not panic.
func TestOfficeReaderSurvivesOddCells(t *testing.T) {
	cases := map[string]string{
		"reference without letters": `<c r="7" t="inlineStr"><is><t>x</t></is></c>`,
		"negative shared index":     `<c r="A1" t="s"><v>-1</v></c>`,
	}
	for name, cell := range cases {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if got := recover(); got != nil {
					t.Fatalf("readOffice panicked: %v", got)
				}
			}()
			readOffice(resolvedPath(t, writeXlsx(t, cell)), ".xlsx")
		})
	}
}

// A file of a record named index.html is given as it is, like any other file of the record: net/http's ServeFile answers a path that
// ends in /index.html with a redirect to the folder, which has nothing in it.
func TestARecordFileNamedIndexIsServed(t *testing.T) {
	site := open(t)
	spentTask(t, site.index.Root(), "paged", "", priced)
	dir := task.Dir(filepath.Join(site.index.Root(), "paged"))
	if err := os.WriteFile(dir.OutFile("index.html"), []byte("<h1>the page it made</h1>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := site.index.Add(tasks.Record{ID: "paged", State: tasks.Passed, Brief: "paged", Harness: "fixture", Asked: "amy@acme.test"}); err != nil {
		t.Fatal(err)
	}
	site.signIn(t)
	got := site.ask(t, "GET", "/jobs/paged/files/index.html?raw=1", nil)
	if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), "the page it made") {
		t.Errorf("index.html of the record answered %d (Location %q)", got.Code, got.Header().Get("Location"))
	}
}

// The folder of a shared page is a folder of the agent's own. An agent that makes that folder a link leads the page out of its folder:
// what the link points at must not be served.
func TestAPageWhoseFolderIsALinkOutIsNotServed(t *testing.T) {
	site := pagesSite(t)
	instance := strings.TrimPrefix(startedInstance(t, site), "/instances/")
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "index.html"), []byte("TOPSECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(site.server.instances.AgentFolder(instance), "site")); err != nil {
		t.Fatal(err)
	}
	app, err := site.server.apps.NewPage(apps.Sharer{Instance: instance}, "site", 3)
	if err != nil {
		t.Fatal(err)
	}
	if got := site.ask(t, "GET", "/apps/"+app.ID+"/", nil); got.Code == http.StatusOK || strings.Contains(got.Body.String(), "TOPSECRET") {
		t.Errorf("a page whose folder is a link out of the agent's folder served %d: %q", got.Code, got.Body)
	}
}

// A document with a great many parts is refused for it, but not before its whole directory is read into memory: the page's cost
// grows with what the agent's file holds, as no other read of the folder does.
func TestOfficeReaderDoesNotLoadAHugeDirectory(t *testing.T) {
	path := filepath.Join(t.TempDir(), "many.docx")
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(out)
	for i := 0; i < 300000; i++ {
		if _, err := zw.CreateRaw(&zip.FileHeader{Name: fmt.Sprintf("p/%d", i), Method: zip.Store}); err != nil {
			t.Fatal(err)
		}
	}
	zw.Close()
	out.Close()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if _, ok := readOffice(resolvedPath(t, path), ".docx"); ok {
		t.Fatal("read as a document")
	}
	runtime.ReadMemStats(&after)
	if used := after.TotalAlloc - before.TotalAlloc; used > 16<<20 {
		t.Errorf("refusing a document of %d parts took %d MB of memory", mostParts*500, used>>20)
	}
}

// A slide named with a leading zero is a slide the reader finds by number and then fails to find by name; the viewer must say it
// cannot read the deck, not panic.
func TestOfficeReaderSurvivesASlideNamedWithALeadingZero(t *testing.T) {
	path := filepath.Join(t.TempDir(), "deck.pptx")
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(out)
	w, _ := zw.Create("ppt/slides/slide01.xml")
	w.Write([]byte(`<sld><p><t>hello</t></p></sld>`))
	zw.Close()
	out.Close()
	defer func() {
		if got := recover(); got != nil {
			t.Fatalf("readOffice panicked: %v", got)
		}
	}()
	readOffice(resolvedPath(t, path), ".pptx")
}

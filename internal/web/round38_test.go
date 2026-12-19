package web

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An empty spreadsheet row is sent to the page as null, which the page's Grid cannot map over.
func TestEmptySheetRowIsNotNull(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.xlsx")
	zipOf(t, path, map[string]string{
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row r="1"><c r="A1"><v>1</v></c></row><row r="2"/><row r="3"><c r="A3"><v>3</v></c></row></sheetData></worksheet>`,
	})
	parts, ok := readOffice(resolvedPath(t, path), ".xlsx")
	if !ok {
		t.Fatal("not read")
	}
	out, _ := json.Marshal(parts)
	if strings.Contains(string(out), "null") && strings.Contains(string(out), `"Rows":[["1"],null`) {
		t.Fatalf("an empty row is null in what the page is sent: %s", out)
	}
}

// A Markdown link writes a space in a path as %20, which is how a link to "my plan.md" is written; the reply's link to the file
// opens it.
func TestReplyLinkWithEncodedSpaceOpensTheFile(t *testing.T) {
	site := open(t)
	site.signIn(t)
	id := strings.TrimPrefix(startedInstance(t, site), "/instances/")
	folder := site.server.instances.AgentFolder(id)
	if err := os.WriteFile(filepath.Join(folder, "my plan.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := string(site.server.replyIn("[the plan](my%20plan.md)", id, "", "/instances/"+id+"/threads/1"))
	if !strings.Contains(got, `/file?path=my+plan.md`) {
		t.Fatalf("the link to a file whose name has a space is not a link to it: %s", got)
	}
}

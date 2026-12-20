package web

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A table of more than tableRows rows that is small is drawn cut at tableRows, and the page says nothing: Cut is only
// set when the file is larger than mostShown in bytes.
func TestTableCutAtRowsSaysSo(t *testing.T) {
	var csv strings.Builder
	for i := 0; i < tableRows+100; i++ {
		fmt.Fprintf(&csv, "%d,x\n", i)
	}
	path := filepath.Join(t.TempDir(), "rows.csv")
	if err := os.WriteFile(path, []byte(csv.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	file := viewedFile{Name: "rows.csv", Kind: kindTable}
	(&Server{}).fill(&file, resolvedPath(t, path), int64(csv.Len()))
	if len(file.Rows) != tableRows {
		t.Fatalf("rows drawn = %d", len(file.Rows))
	}
	if !file.Cut {
		t.Errorf("%d of %d rows are drawn and the page does not say the table was cut (Cut=%v)", len(file.Rows), tableRows+100, file.Cut)
	}
}

// A document of far more words than a page draws is read cut at mostOfficeText, and the viewer is not told: Cut stays false, though
// a text file and a table say so.
func TestOfficeCutSaysSo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big.docx")
	body := `<w:document xmlns:w="w"><w:body>` + strings.Repeat(`<w:p><w:t>some words in a paragraph</w:t></w:p>`, 100000) + `</w:body></w:document>`
	zipOf(t, path, map[string]string{"word/document.xml": body})
	file := viewedFile{Name: "big.docx", Kind: kindOffice}
	(&Server{}).fill(&file, resolvedPath(t, path), 1<<20)
	if len(file.Parts) != 1 || len(file.Parts[0].Lines) >= 100000 {
		t.Fatalf("the document was not cut: %d parts", len(file.Parts))
	}
	if !file.Cut {
		t.Errorf("%d of 100000 paragraphs are drawn and the page does not say the document was cut", len(file.Parts[0].Lines))
	}
}

// A routine's title is the subject of the mail that tells how a run went, and a mail header may not hold a line break: a title with
// one is taken, and every mail about it is then refused by the mailer. It is not taken.
func TestRoutineTitleWithLineBreakIsRefused(t *testing.T) {
	site := open(t)
	site.signIn(t)
	where := startedInstance(t, site)
	answer := site.ask(t, "POST", where+"/routines", url.Values{"title": {"Morning\nBcc: someone@example.com"}, "prompt": {"go"}, "every": {"6"}})
	if !strings.Contains(answer.Header().Get("Location"), "refused=") {
		t.Errorf("a routine titled with a line break was taken: %d to %q", answer.Code, answer.Header().Get("Location"))
	}
}

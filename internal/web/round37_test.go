package web

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func officeFill(t *testing.T, name string, parts map[string]string) viewedFile {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	zipOf(t, path, parts)
	file := viewedFile{Name: name, Kind: kindOffice}
	(&Server{}).fill(&file, resolvedPath(t, path), 1<<20)
	return file
}

// A sheet of more than mostRows rows is drawn at mostRows and the viewer is not told.
func TestSheetRowsCutSaysSo(t *testing.T) {
	var rows strings.Builder
	for i := 1; i <= mostRows+50; i++ {
		fmt.Fprintf(&rows, `<row r="%d"><c r="A%d" t="inlineStr"><is><t>r%d</t></is></c></row>`, i, i, i)
	}
	file := officeFill(t, "s.xlsx", map[string]string{"xl/worksheets/sheet1.xml": `<worksheet><sheetData>` + rows.String() + `</sheetData></worksheet>`})
	if len(file.Parts) != 1 || len(file.Parts[0].Rows) != mostRows {
		t.Fatalf("parts=%d", len(file.Parts))
	}
	if !file.Cut {
		t.Errorf("%d of %d rows drawn, Cut=%v", mostRows, mostRows+50, file.Cut)
	}
}

// A sheet with more than mostColumns columns loses the rest and the viewer is not told.
func TestSheetColumnsCutSaysSo(t *testing.T) {
	var cells strings.Builder
	for i := 0; i < 40; i++ {
		fmt.Fprintf(&cells, `<c t="inlineStr"><is><t>c%d</t></is></c>`, i)
	}
	file := officeFill(t, "s.xlsx", map[string]string{"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row>` + cells.String() + `</row></sheetData></worksheet>`})
	if !file.Cut {
		t.Errorf("40 columns, %d drawn, Cut=%v", len(file.Parts[0].Rows[0]), file.Cut)
	}
}

// A document part whose words are few but whose markup is longer than mostPartRead is read to there: the words after it are
// left out and the viewer is not told.
func TestPartTooLargeSaysSo(t *testing.T) {
	body := `<w:document xmlns:w="w"><w:body><w:p><w:t>first</w:t></w:p>` + strings.Repeat(`<w:p><w:pPr/></w:p>`, mostPartRead/10) + `<w:p><w:t>last</w:t></w:p></w:body></w:document>`
	file := officeFill(t, "big.docx", map[string]string{"word/document.xml": body})
	if len(file.Parts) != 1 || len(file.Parts[0].Lines) != 1 {
		t.Fatalf("parts %+v", file.Parts)
	}
	if !file.Cut {
		t.Errorf("the last paragraph is not drawn (%q only) and Cut=%v", file.Parts[0].Lines[0].Text, file.Cut)
	}
}

// Slides past the shared budget are left out without a note.
func TestSlidesPastBudgetSaySo(t *testing.T) {
	parts := map[string]string{}
	filler := "<a:p><a:r><a:t>hi</a:t></a:r></a:p>" + strings.Repeat("<a:p/>", 600000)
	for i := 1; i <= 8; i++ {
		parts[fmt.Sprintf("ppt/slides/slide%d.xml", i)] = `<p:sld xmlns:a="a" xmlns:p="p">` + filler + `</p:sld>`
	}
	file := officeFill(t, "d.pptx", parts)
	if len(file.Parts) >= 8 && !file.Cut {
		t.Skip("all slides")
	}
	if !file.Cut {
		t.Errorf("%d of 8 slides drawn, Cut=%v", len(file.Parts), file.Cut)
	}
}

// A paragraph whose earlier style was a heading (a tracked style change) is not a heading now.
func TestDocxTrackedStyleChange(t *testing.T) {
	body := `<w:document xmlns:w="w"><w:body><w:p><w:pPr><w:pStyle w:val="Normal"/><w:pPrChange><w:pPr><w:pStyle w:val="Heading1"/></w:pPr></w:pPrChange></w:pPr><w:r><w:t>plain text</w:t></w:r></w:p></w:body></w:document>`
	file := officeFill(t, "t.docx", map[string]string{"word/document.xml": body})
	if len(file.Parts) != 1 || len(file.Parts[0].Lines) != 1 {
		t.Fatalf("%+v", file.Parts)
	}
	if file.Parts[0].Lines[0].Heading != 0 {
		t.Errorf("Normal paragraph drawn as heading %d", file.Parts[0].Lines[0].Heading)
	}
}

var _ = os.Stat

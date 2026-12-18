//go:build !windows

package web

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// officeFile writes a zip of the named parts, each made by its function, and gives its path.
func officeFile(t *testing.T, name string, parts map[string]func(*strings.Builder)) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(out)
	for part, fill := range parts {
		w, err := zw.Create(part)
		if err != nil {
			t.Fatal(err)
		}
		var body strings.Builder
		fill(&body)
		w.Write([]byte(body.String()))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	out.Close()
	return path
}

func fixedPart(text string) func(*strings.Builder) {
	return func(b *strings.Builder) { b.WriteString(text) }
}

// A file may hold six hundred parts, each a few KB that inflate to the most read of one part: the sheets read together are bounded
// by what is read of the whole file, so a sheet-heavy workbook does not hold a request for minutes.
func TestOfficeReadIsBoundedAcrossParts(t *testing.T) {
	parts := map[string]func(*strings.Builder){}
	const sheets, size = 40, 1 << 20
	for i := 1; i <= sheets; i++ {
		parts[fmt.Sprintf("xl/worksheets/sheet%d.xml", i)] = func(b *strings.Builder) {
			b.WriteString("<worksheet><sheetData><row><c><v>")
			b.WriteString(strings.Repeat("x", size))
			b.WriteString("</v></c></row></sheetData></worksheet>")
		}
	}
	path := officeFile(t, "wide.xlsx", parts)
	read, _ := readOffice(resolvedPath(t, path), ".xlsx")
	if most := mostOfficeRead/size + 1; len(read) > most {
		t.Errorf("a workbook of %d sheets of %d bytes gave %d sheets, more than the %d its budget reads", sheets, size, len(read), most)
	}
}

// A text box in a document holds paragraphs of its own inside the paragraph it sits in; the words before the box are still the
// paragraph's words.
func TestDocxTextBoxKeepsTheWordsAroundIt(t *testing.T) {
	path := officeFile(t, "box.docx", map[string]func(*strings.Builder){"word/document.xml": fixedPart(
		`<w:document xmlns:w="w"><w:body><w:p><w:r><w:t>before the box</w:t></w:r><w:r><w:pict><w:txbxContent><w:p><w:r><w:t>inside the box</w:t></w:r></w:p></w:txbxContent></w:pict></w:r><w:r><w:t> after the box</w:t></w:r></w:p></w:body></w:document>`)})
	parts, ok := readOffice(resolvedPath(t, path), ".docx")
	if !ok {
		t.Fatal("not read as a document")
	}
	all := ""
	for _, line := range parts[0].Lines {
		all += line.Text + "\n"
	}
	if !strings.Contains(all, "before the box") {
		t.Errorf("the words before the text box are gone: %q", all)
	}
}

// A shared string with a phonetic guide, as Excel writes for Japanese, is the text and not the text with its reading after it.
func TestPhoneticGuideIsNotCellText(t *testing.T) {
	path := officeFile(t, "ja.xlsx", map[string]func(*strings.Builder){
		"xl/sharedStrings.xml":     fixedPart(`<sst><si><t>漢字</t><rPh sb="0" eb="2"><t>カンジ</t></rPh></si></sst>`),
		"xl/worksheets/sheet1.xml": fixedPart(`<worksheet><sheetData><row><c r="A1" t="s"><v>0</v></c></row></sheetData></worksheet>`),
	})
	parts, ok := readOffice(resolvedPath(t, path), ".xlsx")
	if !ok {
		t.Fatal("not read as a workbook")
	}
	if got := parts[0].Rows[0][0]; got != "漢字" {
		t.Errorf("the cell says %q, not the text it holds", got)
	}
}

// A line break in a slide's paragraph ends a line; the words either side of it are not one word.
func TestSlideLineBreakSeparatesWords(t *testing.T) {
	path := officeFile(t, "deck.pptx", map[string]func(*strings.Builder){"ppt/slides/slide1.xml": fixedPart(
		`<p:sld xmlns:a="a" xmlns:p="p"><a:p><a:r><a:t>line one</a:t></a:r><a:br/><a:r><a:t>line two</a:t></a:r></a:p></p:sld>`)})
	parts, ok := readOffice(resolvedPath(t, path), ".pptx")
	if !ok {
		t.Fatal("not read as a deck")
	}
	if text := parts[0].Lines[0].Text; strings.Contains(text, "oneline") {
		t.Errorf("the break between the two lines is lost: %q", text)
	}
}

// A text file reached through a link that stays inside the folder is offered for editing, and its save is refused as a path that is
// not in the folder.
func TestEditableFileThroughAFolderLinkCanBeSaved(t *testing.T) {
	site, id, folder := viewerSite(t)
	os.WriteFile(filepath.Join(folder, "real.txt"), []byte("one"), 0o644)
	if err := os.Symlink("real.txt", filepath.Join(folder, "link.txt")); err != nil {
		t.Skip(err)
	}
	page := viewed(t, site, id, "link.txt")
	if !page.File.Editable {
		t.Skip("not offered for editing")
	}
	if code, body := saved(t, site, id, "link.txt", "two", hashOf("one")); code != 200 {
		t.Errorf("the page offers to change link.txt, and the save answers %d %v", code, body)
	}
}

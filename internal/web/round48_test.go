package web

import (
	"fmt"
	"strings"
	"testing"
)

// A document whose XML stops being readable partway (a control character, bad UTF-8) shows the paragraphs before it and the page
// is not told the rest was left out.
func TestDocxSyntaxErrorSaysCut(t *testing.T) {
	doc := `<w:document xmlns:w="w"><w:body><w:p><w:r><w:t>first</w:t></w:r></w:p><w:p><w:r><w:t>bad` + "\x01" + `</w:t></w:r></w:p>` +
		`<w:p><w:r><w:t>third</w:t></w:r></w:p></w:body></w:document>`
	file := officeFill(t, "d.docx", map[string]string{"word/document.xml": doc})
	if len(file.Parts) != 1 || len(file.Parts[0].Lines) != 1 {
		t.Fatalf("parts=%+v", file.Parts)
	}
	if !file.Cut {
		t.Errorf("paragraph 'third' is not shown and Cut=%v", file.Cut)
	}
}

func TestPptxSyntaxErrorSaysCut(t *testing.T) {
	slide := `<p:sld xmlns:p="p" xmlns:a="a"><a:p><a:r><a:t>one</a:t></a:r></a:p><a:p><a:r><a:t>x` + "\xff" + `</a:t></a:r></a:p><a:p><a:r><a:t>three</a:t></a:r></a:p></p:sld>`
	file := officeFill(t, "d.pptx", map[string]string{"ppt/slides/slide1.xml": slide})
	if len(file.Parts) != 1 || len(file.Parts[0].Lines) != 1 {
		t.Fatalf("parts=%+v", file.Parts)
	}
	if !file.Cut {
		t.Errorf("paragraph three is not shown and Cut=%v", file.Cut)
	}
}

func TestSheetSyntaxErrorSaysCut(t *testing.T) {
	sheet := `<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>a</t></is></c></row><row r="2"><c r="A2" t="inlineStr"><is><t>b` + "\x02" + `</t></is></c></row>` +
		`<row r="3"><c r="A3" t="inlineStr"><is><t>c</t></is></c></row></sheetData></worksheet>`
	file := officeFill(t, "d.xlsx", map[string]string{"xl/worksheets/sheet1.xml": sheet})
	if len(file.Parts) != 1 || len(file.Parts[0].Rows) != 1 {
		t.Fatalf("parts=%+v", file.Parts)
	}
	if !file.Cut {
		t.Errorf("row 3 is not shown and Cut=%v", file.Cut)
	}
}

// A shared-strings part that stops being readable leaves later cells showing their index number as if it were their value.
func TestSharedStringsErrorShowsIndexes(t *testing.T) {
	strs := `<sst><si><t>alpha</t></si><si><t>be` + "\x01" + `ta</t></si><si><t>gamma</t></si></sst>`
	sheet := `<worksheet><sheetData><row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>2</v></c></row></sheetData></worksheet>`
	file := officeFill(t, "d.xlsx", map[string]string{"xl/sharedStrings.xml": strs, "xl/worksheets/sheet1.xml": sheet})
	if len(file.Parts) != 1 {
		t.Fatalf("parts=%+v", file.Parts)
	}
	row := file.Parts[0].Rows[0]
	if row[1] == "2" && !file.Cut {
		t.Errorf("cell B1 names string 2 and is shown as %q, Cut=%v", row[1], file.Cut)
	}
}

// Two sheet parts that hold one number are read in an order that changes from run to run.
func TestSheetTiesAreStable(t *testing.T) {
	parts := map[string]string{
		"xl/worksheets/sheet1.xml":  `<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>one</t></is></c></row></sheetData></worksheet>`,
		"xl/worksheets/sheet01.xml": `<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>zero-one</t></is></c></row></sheetData></worksheet>`,
	}
	seen := map[string]bool{}
	for i := 0; i < 30; i++ {
		file := officeFill(t, "d.xlsx", parts)
		seen[fmt.Sprint(file.Parts[0].Rows)] = true
	}
	if len(seen) != 1 {
		t.Errorf("first sheet differs between reads: %v", seen)
	}
}

// A cell with no reference follows the cells before it, empty ones included.
func TestEmptyCellWithoutReferenceKeepsColumn(t *testing.T) {
	sheet := `<worksheet><sheetData><row r="1"><c/><c t="n"><v>2</v></c></row></sheetData></worksheet>`
	file := officeFill(t, "d.xlsx", map[string]string{"xl/worksheets/sheet1.xml": sheet})
	row := file.Parts[0].Rows[0]
	if strings.Join(row, "|") != "|2" {
		t.Errorf("row=%q, want [\"\" \"2\"]", row)
	}
}

// A cell made of many runs is joined by adding each run to the whole of the cell so far: three times the runs cost nine times the memory.
func TestInlineStringRunsAreLinear(t *testing.T) {
	cost := func(n int) uint64 {
		cell := `<c r="A1" t="inlineStr"><is>` + strings.Repeat(`<r><t>a</t></r>`, n) + `</is></c>`
		path := t.TempDir() + "/q.xlsx"
		zipOf(t, path, map[string]string{"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row r="1">` + cell + `</row></sheetData></worksheet>`})
		resolved := resolvedPath(t, path)
		return allocOf(func() { readOffice(resolved, ".xlsx") })
	}
	small, large := cost(20000), cost(60000)
	if large > 5*small {
		t.Errorf("n: %dMB, 3n: %dMB (x%.1f)", small>>20, large>>20, float64(large)/float64(small))
	}
}

// A slide text box written twice (the choice, and the fallback for readers that do not know it) is shown twice; a document's is not.
func TestPptxFallbackNotRead(t *testing.T) {
	slide := `<p:sld xmlns:p="p" xmlns:a="a" xmlns:mc="mc"><mc:AlternateContent><mc:Choice Requires="a14"><p:sp><a:p><a:r><a:t>boxed words</a:t></a:r></a:p></p:sp></mc:Choice>` +
		`<mc:Fallback><p:sp><a:p><a:r><a:t>boxed words</a:t></a:r></a:p></p:sp></mc:Fallback></mc:AlternateContent></p:sld>`
	file := officeFill(t, "d.pptx", map[string]string{"ppt/slides/slide1.xml": slide})
	if len(file.Parts) != 1 || len(file.Parts[0].Lines) != 1 {
		t.Errorf("lines=%+v", file.Parts)
	}
}

// A document, slide or sheet whose first paragraph or row is longer than what a page is given shows nothing at all, though the
// start of it fits: a text file is cut at its limit and shows what comes before.
func TestOneLongParagraphShowsItsStart(t *testing.T) {
	long := strings.Repeat("word ", 300000)
	docx := officeFill(t, "d.docx", map[string]string{"word/document.xml": `<w:document xmlns:w="w"><w:body><w:p><w:r><w:t>` + long + `</w:t></w:r></w:p></w:body></w:document>`})
	if len(docx.Parts) != 1 || len(docx.Parts[0].Lines) == 0 {
		t.Errorf("docx: parts=%d lines shown=%d, cut=%v", len(docx.Parts), func() int {
			if len(docx.Parts) == 0 {
				return -1
			}
			return len(docx.Parts[0].Lines)
		}(), docx.Cut)
	}
	sheet := officeFill(t, "d.xlsx", map[string]string{"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>` + long + `</t></is></c></row></sheetData></worksheet>`})
	if len(sheet.Parts) != 1 || len(sheet.Parts[0].Rows) == 0 {
		t.Errorf("xlsx: the one row is not shown, cut=%v", sheet.Cut)
	}
}

package web

import (
	"archive/zip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func review39Zip(t *testing.T, name string, parts map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(out)
	for n, body := range parts {
		f, _ := w.Create(n)
		_, _ = f.Write([]byte(body))
	}
	_ = w.Close()
	_ = out.Close()
	return path
}

// A text box in a Word file is stored twice, as a choice and as a fallback of the same box; the page should say its words once.
func TestDocxTextBoxFallbackNotRepeated(t *testing.T) {
	const w = `xmlns:w="w" xmlns:mc="mc"`
	body := `<w:document ` + w + `><w:body><w:p><w:r><mc:AlternateContent><mc:Choice><w:txbxContent><w:p><w:r><w:t>Boxed words</w:t></w:r></w:p></w:txbxContent></mc:Choice><mc:Fallback><w:txbxContent><w:p><w:r><w:t>Boxed words</w:t></w:r></w:p></w:txbxContent></mc:Fallback></mc:AlternateContent></w:r></w:p></w:body></w:document>`
	path := review39Zip(t, "a.docx", map[string]string{"word/document.xml": body})
	parts, ok := readOffice(resolvedPath(t, path), ".docx")
	if !ok {
		t.Fatal("not read")
	}
	n := 0
	for _, l := range parts[0].Lines {
		if l.Text == "Boxed words" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("the text box's words appear %d times: %+v", n, parts[0].Lines)
	}
}

// Nesting that is cheap to write in a zip must not be dear to read.
func TestDocxDeepNestingMemory(t *testing.T) {
	body := `<w:document xmlns:w="w"><w:body>` + strings.Repeat("<w:p>", 2_800_000)
	path := review39Zip(t, "b.docx", map[string]string{"word/document.xml": body})
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	readOffice(resolvedPath(t, path), ".docx")
	runtime.ReadMemStats(&after)
	got := (after.TotalAlloc - before.TotalAlloc) >> 20
	if got > 100 {
		t.Fatalf("reading one 14 KB file allocated %d MiB", got)
	}
}

// Two slides whose names number them alike are two slides, each read once.
func TestPptxSlidesNumberedAlikeAreBothRead(t *testing.T) {
	slide := func(word string) string {
		return `<p:sld xmlns:a="a"><a:p><a:r><a:t>` + word + `</a:t></a:r></a:p></p:sld>`
	}
	path := review39Zip(t, "c.pptx", map[string]string{
		"ppt/slides/slide1.xml":  slide("first"),
		"ppt/slides/slide01.xml": slide("second"),
	})
	parts, ok := readOffice(resolvedPath(t, path), ".pptx")
	if !ok {
		t.Fatal("not read")
	}
	seen := map[string]bool{}
	for _, p := range parts {
		for _, l := range p.Lines {
			seen[l.Text] = true
		}
	}
	if !seen["first"] || !seen["second"] || len(parts) != 2 {
		t.Fatalf("slides read: %d, words %v", len(parts), seen)
	}
}

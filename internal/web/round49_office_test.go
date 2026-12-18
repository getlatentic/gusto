package web

import (
	"path/filepath"
	"testing"
)

func r49Parts(t *testing.T, ext string, parts map[string]string) []officePart {
	t.Helper()
	path := filepath.Join(t.TempDir(), "x"+ext)
	zipOf(t, path, parts)
	read, _ := readOffice(resolvedPath(t, path), ext)
	return read
}

const r49Doc = `<?xml version="1.0"?><w:document xmlns:w="w"><w:body><w:p><w:r><w:t>hello</w:t></w:r></w:p></w:body></w:document>`

func TestReview49DocxTrailingGarbageFlagsCut(t *testing.T) {
	read := r49Parts(t, ".docx", map[string]string{"word/document.xml": r49Doc + "\x01"})
	if len(read) != 1 || read[0].Cut {
		t.Errorf("nothing was left out, yet %+v", read)
	}
}

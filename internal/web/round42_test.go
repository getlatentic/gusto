package web

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const review42Doc = `<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>hello there</w:t></w:r></w:p></w:body></w:document>`

func review42Zip(t *testing.T, comment string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, _ := w.Create("word/document.xml")
	f.Write([]byte(review42Doc))
	if comment != "" {
		w.SetComment(comment)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func review42Read(t *testing.T, data []byte) bool {
	t.Helper()
	path := filepath.Join(t.TempDir(), "a.docx")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	// the standard reader accepts it
	if _, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err != nil {
		t.Fatalf("test zip is not valid for archive/zip: %v", err)
	}
	_, ok := readOffice(resolvedPath(t, path), ".docx")
	return ok
}

func TestADocxWithDataBeforeTheZipIsShown(t *testing.T) {
	data := append([]byte("MZ stub of a wrapper program\n"), review42Zip(t, "")...)
	if !review42Read(t, data) {
		t.Fatal("a zip that archive/zip reads (data before it) was refused by fewEntries")
	}
}

func TestADocxWithZip64RecordsIsShown(t *testing.T) {
	data := review42Zip(t, "a comment")
	at := bytes.LastIndex(data, []byte("PK\x05\x06"))
	dirOffset := int64(binary.LittleEndian.Uint32(data[at+16:]))
	dirSize := int64(binary.LittleEndian.Uint32(data[at+12:]))
	var z64 bytes.Buffer
	rec := make([]byte, 56)
	copy(rec, "PK\x06\x06")
	binary.LittleEndian.PutUint64(rec[4:], 44)
	binary.LittleEndian.PutUint16(rec[12:], 45)
	binary.LittleEndian.PutUint16(rec[14:], 45)
	binary.LittleEndian.PutUint64(rec[24:], 1)
	binary.LittleEndian.PutUint64(rec[32:], 1)
	binary.LittleEndian.PutUint64(rec[40:], uint64(dirSize))
	binary.LittleEndian.PutUint64(rec[48:], uint64(dirOffset))
	z64.Write(rec)
	loc := make([]byte, 20)
	copy(loc, "PK\x06\x07")
	binary.LittleEndian.PutUint64(loc[8:], uint64(dirOffset+dirSize))
	binary.LittleEndian.PutUint32(loc[16:], 1)
	z64.Write(loc)
	out := append(append(append([]byte{}, data[:at]...), z64.Bytes()...), data[at:]...)
	if !review42Read(t, out) {
		t.Fatal("a zip with zip64 end records before the end record was refused")
	}
}

func TestControlPlainDocxWithCommentIsShown(t *testing.T) {
	if !review42Read(t, review42Zip(t, "made by a tool")) {
		t.Fatal("a plain docx with a comment was refused")
	}
}

func TestASheetKeepsItsEmptyRowsWhereTheyWere(t *testing.T) {
	sheet := `<worksheet><sheetData>` +
		`<row r="1"><c r="A1" t="inlineStr"><is><t>head</t></is></c></row>` +
		`<row r="4"><c r="A4" t="inlineStr"><is><t>after the gap</t></is></c></row>` +
		`</sheetData></worksheet>`
	rows, _ := sheetRows(strings.NewReader(sheet), nil)
	if len(rows) != 4 || rows[3][0] != "after the gap" {
		t.Fatalf("rows 2 and 3 are absent from the file, so the viewer shows row 4 as row 2: got %q", rows)
	}
}

func TestARoomMemberWhoMayWriteTheFolderByTheAPIMayAlsoListIt(t *testing.T) {
	here, id, _ := tokenedRoom(t)
	here.as(t, alice).ask(t, "POST", "/rooms/"+id+"/archive", url.Values{"archive": {"off"}})
	secret := signInADevice(t, here, bob)
	put := here.put(secret, id, "notes.md", "hello", "")
	if put.Code != http.StatusOK {
		t.Skipf("a member may not write: %d %s", put.Code, put.Body)
	}
	if got := here.getAs(secret, "/api/instances/"+id+"/files"); got.Code != http.StatusOK {
		t.Fatalf("the member wrote a file by the API but listing the folder answered %d", got.Code)
	}
}

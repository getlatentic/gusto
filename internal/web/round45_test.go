package web

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/pkg/task"
)

func review45Write(t *testing.T, data []byte) *os.File {
	t.Helper()
	path := filepath.Join(t.TempDir(), "x.docx")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f
}

func review45Docx(t *testing.T, comment string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	p, _ := w.Create("word/document.xml")
	p.Write([]byte("<w:document/>"))
	if comment != "" {
		w.SetComment(comment)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// fewEntries reads the directory where the end record's size puts it; zip.NewReader reads it where the end record's offset puts
// it when a header is there. A file that says size 0 and offset 0 passes the count and makes zip.NewReader read tens of thousands
// of entries.
func TestDirectoryOffsetAndSizeDisagree(t *testing.T) {
	room := mostParts * mostEntryBytes
	n := room / 46
	var buf bytes.Buffer
	entry := make([]byte, 46)
	copy(entry, "PK\x01\x02")
	for i := 0; i < n; i++ {
		buf.Write(entry)
	}
	end := make([]byte, 22)
	copy(end, "PK\x05\x06") // count 0, size 0, offset 0
	buf.Write(end)
	file := review45Write(t, buf.Bytes())

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	_, ok := archiveOf(file)
	runtime.ReadMemStats(&after)
	grew := after.TotalAlloc - before.TotalAlloc
	t.Logf("accepted=%v allocated=%d bytes", ok, grew)
	if grew > 4<<20 {
		t.Errorf("zip.NewReader allocated %d bytes (> 4 MB) for a file fewEntries passed", grew)
	}
}

// A comment that ends in the end-record signature is a comment: zip.NewReader reads the file.
func TestCommentEndingInSignature(t *testing.T) {
	data := review45Docx(t, "made by PK\x05\x06")
	if _, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err != nil {
		t.Fatalf("archive/zip refuses it too: %v", err)
	}
	if _, ok := archiveOf(review45Write(t, data)); !ok {
		t.Errorf("a zip archive/zip reads is refused")
	}
}

// A zip with a prefix (offsets relative to the start of the zip) of more than the room a directory is given.
func TestPrefixedZip(t *testing.T) {
	prefix := bytes.Repeat([]byte("x"), 3<<20)
	body := review45Docx(t, "")
	data := append(prefix, body...)
	if _, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err != nil {
		t.Fatalf("archive/zip refuses it too: %v", err)
	}
	if _, ok := archiveOf(review45Write(t, data)); !ok {
		t.Errorf("a zip with a 3 MB prefix that archive/zip reads is refused")
	}
}

// Spans, empty styled rows past mostRows: no word is left out, the sheet is not cut.
func TestEmptyRowPastMostRowsIsNotACut(t *testing.T) {
	xml := `<worksheet><sheetData><row r="1" spans="1:1"><c r="A1" t="inlineStr"><is><t>a</t></is></c></row>` +
		`<row r="1000" spans="1:1"><c r="A1000" s="1"/></row></sheetData></worksheet>`
	rows, cut := sheetRows(strings.NewReader(xml), nil)
	if cut {
		t.Errorf("rows=%v cut=%v: nothing was left out", rows, cut)
	}
}

func TestZeroWidthSheetShapes(t *testing.T) {
	var b strings.Builder
	b.WriteString(`<worksheet><sheetData>`)
	for i := 1; i <= mostRows; i++ {
		b.WriteString(`<row r="` + itoa45(i) + `" spans="1:1"><c r="A` + itoa45(i) + `" t="inlineStr"><is><t>x</t></is></c></row>`)
	}
	b.WriteString(`</sheetData></worksheet>`)
	rows, cut := sheetRows(strings.NewReader(b.String()), nil)
	if len(rows) != mostRows || cut {
		t.Errorf("exact: %d rows cut=%v", len(rows), cut)
	}
}

func itoa45(i int) string {
	var d [8]byte
	n := len(d)
	for ; i > 0; i /= 10 {
		n--
		d[n] = byte('0' + i%10)
	}
	return string(d[n:])
}

// zip64 form of an ordinary docx.
func TestZip64Docx(t *testing.T) {
	data := review45Docx(t, "")
	at := bytes.LastIndex(data, []byte("PK\x05\x06"))
	size := binary.LittleEndian.Uint32(data[at+12:])
	off := binary.LittleEndian.Uint32(data[at+16:])
	z := make([]byte, 56)
	copy(z, "PK\x06\x06")
	binary.LittleEndian.PutUint64(z[4:], 44)
	binary.LittleEndian.PutUint64(z[24:], 1)
	binary.LittleEndian.PutUint64(z[32:], 1)
	binary.LittleEndian.PutUint64(z[40:], uint64(size))
	binary.LittleEndian.PutUint64(z[48:], uint64(off))
	loc := make([]byte, 20)
	copy(loc, "PK\x06\x07")
	binary.LittleEndian.PutUint64(loc[8:], uint64(at))
	binary.LittleEndian.PutUint32(loc[16:], 1)
	end := make([]byte, 22)
	copy(end, "PK\x05\x06")
	for _, i := range []int{10, 12} {
		end[i], end[i+1] = 0xff, 0xff
	}
	end[8], end[9] = 0xff, 0xff
	end[14], end[15], end[16], end[17] = 0xff, 0xff, 0xff, 0xff
	end[12], end[13] = 0xff, 0xff
	out := append(append(append(append([]byte{}, data[:at]...), z...), loc...), end...)
	if _, err := zip.NewReader(bytes.NewReader(out), int64(len(out))); err != nil {
		t.Fatalf("archive/zip refuses it too: %v", err)
	}
	if _, ok := archiveOf(review45Write(t, out)); !ok {
		t.Errorf("zip64 docx refused")
	}
}

// out/ is a link to a folder outside the record. listing and os.Stat follow it; OpenOut refuses it; recordFileData resolves the path
// (the link included) and reads what it names.
func TestRecordFilePageThroughOutLink(t *testing.T) {
	site := open(t)
	site.signIn(t)
	id := aTask(t, site, url.Values{"brief": {"files"}, "gate": {"true"}})
	<-site.ran
	dir := task.Dir(filepath.Join(site.index.Root(), id))
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("HOST SECRET"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(dir.Out()); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, dir.Out()); err != nil {
		t.Fatal(err)
	}
	answer := site.ask(t, "GET", "/app/api/jobs/"+id+"/files/secret.txt", nil)
	if answer.Code != http.StatusNotFound || strings.Contains(answer.Body.String(), "HOST SECRET") {
		t.Errorf("the record file page answered %d through out/ being a link: %s", answer.Code, answer.Body.String())
	}
}

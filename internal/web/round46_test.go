package web

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func centralHeader(name string) []byte {
	h := make([]byte, 46)
	copy(h, "PK\x01\x02")
	binary.LittleEndian.PutUint16(h[28:], uint16(len(name)))
	return append(h, name...)
}

func allocOf(f func()) uint64 {
	var a, b runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&a)
	f()
	runtime.ReadMemStats(&b)
	return b.TotalAlloc - a.TotalAlloc
}

// The reader takes its directory from the plain end record unless that holds a "larger" sentinel; fewEntries takes it from the
// zip64 record whenever a locator precedes the end record, so a file can show one directory to the check and another to the reader.
func TestZip64LocatorWithoutSentinelHidesDirectory(t *testing.T) {
	const n = 150000
	var buf bytes.Buffer
	for i := 0; i < n; i++ {
		buf.Write(centralHeader(""))
	}
	dirSize := buf.Len()
	z64at := buf.Len()
	rec := make([]byte, 56)
	copy(rec, "PK\x06\x06")
	binary.LittleEndian.PutUint64(rec[4:], 44)
	binary.LittleEndian.PutUint64(rec[24:], 1)
	binary.LittleEndian.PutUint64(rec[32:], 1)
	binary.LittleEndian.PutUint64(rec[40:], 46)
	binary.LittleEndian.PutUint64(rec[48:], uint64(dirSize-46))
	buf.Write(rec)
	loc := make([]byte, 20)
	copy(loc, "PK\x06\x07")
	binary.LittleEndian.PutUint64(loc[8:], uint64(z64at))
	binary.LittleEndian.PutUint32(loc[16:], 1)
	buf.Write(loc)
	end := make([]byte, 22)
	copy(end, "PK\x05\x06")
	binary.LittleEndian.PutUint16(end[8:], 1)
	binary.LittleEndian.PutUint16(end[10:], 1)
	binary.LittleEndian.PutUint32(end[12:], uint32(dirSize))
	binary.LittleEndian.PutUint32(end[16:], 0)
	buf.Write(end)
	path := filepath.Join(t.TempDir(), "x.docx")
	os.WriteFile(path, buf.Bytes(), 0o600)
	file, _ := os.Open(path)
	defer file.Close()
	var ok bool
	alloc := allocOf(func() { _, ok = archiveOf(file) })
	t.Logf("archiveOf ok=%v alloc=%d bytes", ok, alloc)
	if alloc > 4<<20 {
		t.Errorf("zip.NewReader allocated %d bytes for a %d-byte file", alloc, buf.Len())
	}
}

func legitZip(t *testing.T, comment string, prefix []byte, names []string) string {
	t.Helper()
	var buf bytes.Buffer
	buf.Write(prefix)
	w := zip.NewWriter(&buf)
	w.SetOffset(int64(len(prefix)))
	for _, n := range names {
		p, err := w.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		p.Write([]byte("<w:document/>"))
	}
	w.SetComment(comment)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "l.docx")
	os.WriteFile(path, buf.Bytes(), 0o600)
	return path
}

func TestLegitZipsRead(t *testing.T) {
	long := string(bytes.Repeat([]byte("n"), 3000))
	cases := map[string]struct {
		comment string
		prefix  []byte
		names   []string
	}{
		"plain":        {"", nil, []string{"word/document.xml"}},
		"bigcomment":   {string(bytes.Repeat([]byte("c"), 65535)), nil, []string{"word/document.xml"}},
		"prefix":       {"", bytes.Repeat([]byte("M"), 5000), []string{"word/document.xml"}},
		"longname":     {"", nil, []string{long + "/a", "word/document.xml"}},
		"emptyentries": {"", nil, []string{"a/", "b/", "word/document.xml"}},
	}
	for name, c := range cases {
		path := legitZip(t, c.comment, c.prefix, c.names)
		f, _ := os.Open(path)
		_, ok := archiveOf(f)
		f.Close()
		if !ok {
			t.Errorf("%s: a document archive/zip reads is refused", name)
		}
	}
}

func TestLegitZip64Reads(t *testing.T) {
	path := legitZip(t, "", []byte("prefix-data"), []string{"word/document.xml", "d/", "word/styles.xml"})
	raw, _ := os.ReadFile(path)
	end := raw[len(raw)-22:]
	count, size, offset := binary.LittleEndian.Uint16(end[10:]), binary.LittleEndian.Uint32(end[12:]), binary.LittleEndian.Uint32(end[16:])
	body := append([]byte{}, raw[:len(raw)-22]...)
	z64at := len(body)
	rec := make([]byte, 56)
	copy(rec, "PK\x06\x06")
	binary.LittleEndian.PutUint64(rec[4:], 44)
	binary.LittleEndian.PutUint64(rec[24:], uint64(count))
	binary.LittleEndian.PutUint64(rec[32:], uint64(count))
	binary.LittleEndian.PutUint64(rec[40:], uint64(size))
	binary.LittleEndian.PutUint64(rec[48:], uint64(offset))
	loc := make([]byte, 20)
	copy(loc, "PK\x06\x07")
	binary.LittleEndian.PutUint64(loc[8:], uint64(z64at))
	binary.LittleEndian.PutUint32(loc[16:], 1)
	e := make([]byte, 22)
	copy(e, "PK\x05\x06")
	binary.LittleEndian.PutUint16(e[8:], 0xffff)
	binary.LittleEndian.PutUint16(e[10:], 0xffff)
	binary.LittleEndian.PutUint32(e[12:], 0xffffffff)
	binary.LittleEndian.PutUint32(e[16:], 0xffffffff)
	body = append(append(append(body, rec...), loc...), e...)
	os.WriteFile(path, body, 0o600)
	f, _ := os.Open(path)
	defer f.Close()
	info, _ := f.Stat()
	if _, err := zip.NewReader(f, info.Size()); err != nil {
		t.Skipf("archive/zip itself refuses: %v", err)
	}
	if _, ok := archiveOf(f); !ok {
		t.Error("a zip64 document archive/zip reads is refused")
	}
}

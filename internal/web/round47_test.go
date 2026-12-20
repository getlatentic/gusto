package web

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func r47Zip64Record(count, size, offset uint64) []byte {
	rec := make([]byte, 56)
	copy(rec, "PK\x06\x06")
	binary.LittleEndian.PutUint64(rec[4:], 44)
	binary.LittleEndian.PutUint64(rec[24:], count)
	binary.LittleEndian.PutUint64(rec[32:], count)
	binary.LittleEndian.PutUint64(rec[40:], size)
	binary.LittleEndian.PutUint64(rec[48:], offset)
	return rec
}

func r47Locator(at uint64, disk, disks uint32) []byte {
	loc := make([]byte, 20)
	copy(loc, "PK\x06\x07")
	binary.LittleEndian.PutUint32(loc[4:], disk)
	binary.LittleEndian.PutUint64(loc[8:], at)
	binary.LittleEndian.PutUint32(loc[16:], disks)
	return loc
}

func r47End(count uint16, size, offset uint32, comment []byte) []byte {
	end := make([]byte, 22)
	copy(end, "PK\x05\x06")
	binary.LittleEndian.PutUint16(end[8:], count)
	binary.LittleEndian.PutUint16(end[10:], count)
	binary.LittleEndian.PutUint32(end[12:], size)
	binary.LittleEndian.PutUint32(end[16:], offset)
	binary.LittleEndian.PutUint16(end[20:], uint16(len(comment)))
	return append(end, comment...)
}

func r47Open(t *testing.T, data []byte) *os.File {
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

// archive/zip ignores a locator whose disk numbers are not 0 and 1 and takes the plain record's numbers (here the count sentinel
// 0xFFFF, so it reads every entry); fewEntries follows the locator to a fake zip64 record that says one entry.
func TestLocatorWithOtherDisksIsIgnoredByReader(t *testing.T) {
	const n = 65535
	var buf bytes.Buffer
	for i := 0; i < n; i++ {
		buf.Write(centralHeader(""))
	}
	z64at := buf.Len()
	buf.Write(r47Zip64Record(1, 0, uint64(z64at)))
	buf.Write(r47Locator(uint64(z64at), 1, 1))
	buf.Write(r47End(0xFFFF, uint32(buf.Len()), 0, nil))
	file := r47Open(t, buf.Bytes())
	var ok bool
	alloc := allocOf(func() { _, ok = archiveOf(file) })
	t.Logf("archiveOf ok=%v alloc=%d", ok, alloc)
	if alloc > 4<<20 {
		t.Errorf("zip.NewReader allocated %d bytes for a file fewEntries passed", alloc)
	}
}

// A plain record whose directory is exactly 65535 bytes holds the value archive/zip treats as a sentinel only when a locator is
// there; with none it reads the plain numbers, and so is a document that anyone can write.
func TestDirectorySizeOf65535IsNotZip64(t *testing.T) {
	names := []string{"[Content_Types].xml", "word/document.xml", "pad/"}
	build := func(pad int) []byte {
		names[2] = "pad/" + string(bytes.Repeat([]byte("p"), pad))
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		for _, n := range names {
			p, _ := w.Create(n)
			p.Write([]byte("<w:document/>"))
		}
		w.Close()
		return buf.Bytes()
	}
	data := build(0)
	size := int(binary.LittleEndian.Uint32(data[len(data)-22+12:]))
	data = build(65535 - size)
	size = int(binary.LittleEndian.Uint32(data[len(data)-22+12:]))
	if size != 65535 {
		t.Fatalf("directory size %d", size)
	}
	if _, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err != nil {
		t.Fatalf("archive/zip refuses it too: %v", err)
	}
	// room is mostParts*4096; the entry names are long but a Word file's directory is no larger than this
	file := r47Open(t, data)
	if _, ok := archiveOf(file); !ok {
		t.Error("a document archive/zip reads (directory size 65535, no zip64) is refused")
	}
}

// A zip64 file with the longest comment: the locator is before the tail fewEntries reads, so it is not looked for.
func TestZip64WithLongestComment(t *testing.T) {
	var buf bytes.Buffer
	buf.Write(centralHeader("word/document.xml"))
	dirSize := buf.Len()
	z64at := buf.Len()
	buf.Write(r47Zip64Record(1, uint64(dirSize), 0))
	buf.Write(r47Locator(uint64(z64at), 0, 1))
	buf.Write(r47End(0xFFFF, 0xFFFFFFFF, 0xFFFFFFFF, bytes.Repeat([]byte("c"), 65535)))
	data := buf.Bytes()
	if _, err := zip.NewReader(bytes.NewReader(data), int64(len(data))); err != nil {
		t.Fatalf("archive/zip refuses it too: %v", err)
	}
	file := r47Open(t, data)
	if _, ok := archiveOf(file); !ok {
		t.Error("a zip64 document with a 65535-byte comment, which archive/zip reads, is refused")
	}
}

package web

import (
	"bytes"
	"encoding/binary"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A record's file page draws the file's text. recordFileData hands s.fill the unresolved path, and openInside refuses a path that
// has a link in it (a data directory under a link, /var on macOS).
func TestRecordFilePageShowsTheTextWhenTheDataDirectoryHasALink(t *testing.T) {
	site := open(t)
	site.signIn(t)
	id := aTask(t, site, url.Values{"brief": {"files"}, "gate": {"true"}})
	<-site.ran
	var shown fileJSON
	site.data(t, "/jobs/"+id+"/files/transcript.log", &shown)
	if strings.TrimSpace(shown.File.Text) == "" {
		t.Errorf("the record file page shows no text: %+v", shown.File)
	}
}

// entriesBeyondTheCount is a zip whose end record says one entry, with a directory that is the most bytes fewEntries lets through, made
// of the smallest entries. archive/zip reads entries until one is not, whatever the count says.
func entriesBeyondTheCount(bytesOfDirectory int) []byte {
	var out bytes.Buffer
	for out.Len() < bytesOfDirectory {
		var h [46]byte
		binary.LittleEndian.PutUint32(h[0:], 0x02014b50)
		out.Write(h[:])
	}
	dirSize := out.Len()
	var end [22]byte
	binary.LittleEndian.PutUint32(end[0:], 0x06054b50)
	binary.LittleEndian.PutUint16(end[8:], 1)
	binary.LittleEndian.PutUint16(end[10:], 1)
	binary.LittleEndian.PutUint32(end[12:], uint32(dirSize))
	binary.LittleEndian.PutUint32(end[16:], 0)
	out.Write(end[:])
	return out.Bytes()
}

func TestSmallestEntriesInTheLargestDirectoryAreNotAllocatedForBeforeTheyAreRefused(t *testing.T) {
	data := entriesBeyondTheCount(mostParts*mostEntryBytes - 46)
	path := filepath.Join(t.TempDir(), "a.docx")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	_, ok := readOffice(resolvedPath(t, path), ".docx")
	runtime.ReadMemStats(&after)
	allocated := after.TotalAlloc - before.TotalAlloc
	t.Logf("ok=%v allocated=%d bytes for a %d byte file", ok, allocated, len(data))
	if allocated > 4<<20 {
		t.Fatalf("a %d byte file made the reader allocate %d bytes", len(data), allocated)
	}
}

// A row whose number is past what a number can hold is past mostRows too: it is drawn as the first row, with nothing to say the sheet
// was cut.
func TestSheetRowNumberTooBigForAnIntSaysTheSheetWasCut(t *testing.T) {
	xml := `<worksheet><sheetData><row r="99999999999999999999"><c r="A1"><v>x</v></c></row></sheetData></worksheet>`
	rows, cut := sheetRows(strings.NewReader(xml), nil)
	if len(rows) > 0 && len(rows[0]) > 0 && !cut {
		t.Fatalf("a row numbered 99999999999999999999 is drawn as row 1 (%v) and the sheet is not said to be cut", rows)
	}
}

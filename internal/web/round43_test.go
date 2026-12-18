package web

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// zip64Lie is a zip whose end record is within every bound fewEntries checks, but whose zip64 record sends the reader over
// a directory of many entries.
func zip64Lie(entries int) []byte {
	var out bytes.Buffer
	for i := 0; i < entries; i++ {
		var h [46]byte
		binary.LittleEndian.PutUint32(h[0:], 0x02014b50)
		out.Write(h[:])
	}
	dirSize := int64(out.Len())
	z64At := int64(out.Len())
	var rec [56]byte
	binary.LittleEndian.PutUint32(rec[0:], 0x06064b50)
	binary.LittleEndian.PutUint64(rec[4:], 44)
	binary.LittleEndian.PutUint64(rec[24:], uint64(entries))
	binary.LittleEndian.PutUint64(rec[32:], uint64(entries))
	binary.LittleEndian.PutUint64(rec[40:], uint64(dirSize))
	binary.LittleEndian.PutUint64(rec[48:], 0)
	out.Write(rec[:])
	var loc [20]byte
	binary.LittleEndian.PutUint32(loc[0:], 0x07064b50)
	binary.LittleEndian.PutUint64(loc[8:], uint64(z64At))
	binary.LittleEndian.PutUint32(loc[16:], 1)
	out.Write(loc[:])
	endAt := out.Len()
	var end [22]byte
	binary.LittleEndian.PutUint32(end[0:], 0x06054b50)
	binary.LittleEndian.PutUint16(end[8:], 1)
	binary.LittleEndian.PutUint16(end[10:], 1)
	binary.LittleEndian.PutUint32(end[12:], 0xffff) // 0xffff in the size field sends the reader to the zip64 locator
	binary.LittleEndian.PutUint32(end[16:], uint32(endAt))
	out.Write(end[:])
	return out.Bytes()
}

func TestZip64LieIsNotRead(t *testing.T) {
	data := zip64Lie(200000) // 9 MB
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
		t.Fatalf("a file that says 1 entry made the reader allocate %d bytes (more than 4 MB)", allocated)
	}
}

func TestSheetCutAtPaddingSaysSo(t *testing.T) {
	xml := `<worksheet><sheetData><row r="300"><c r="A300"><v>x</v></c></row></sheetData></worksheet>`
	rows, cut := sheetRows(strings.NewReader(xml), nil)
	shown := false
	for _, row := range rows {
		shown = shown || len(row) > 0
	}
	if !shown && !cut {
		t.Fatalf("%d empty rows shown, the one row with data (row 300) dropped, and the cut note is %v", len(rows), cut)
	}
}

var _ = zip.Store

func TestSheetProbe(t *testing.T) {
	xml := `<worksheet><sheetData><row r="1000000"><c r="A1000000"><v>x</v></c></row></sheetData></worksheet>`
	rows, cut := sheetRows(strings.NewReader(xml), nil)
	t.Logf("rows=%d cut=%v last=%v", len(rows), cut, rows[len(rows)-1])
}

// fileBytes resolves a name inside the folder, then opens the resolved path and follows a link there: an agent that swaps a
// plain file for a link between the two reads what is outside its folder.
func TestFileBytesRaceWithALink(t *testing.T) {
	here := withTokens(t)
	where, _ := started(t, here.as(t, alice))
	id := strings.TrimPrefix(where, "/instances/")
	root := here.server.instances.AgentFolder(id)
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("OUTSIDE-SECRET"), 0o600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(root, "race.txt")
	plain, link := filepath.Join(root, ".plain-tmp"), filepath.Join(root, ".link-tmp")
	if err := os.WriteFile(target, []byte("plain"), 0o644); err != nil {
		t.Fatal(err)
	}
	token := signInADevice(t, here, alice)
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-stop:
				return
			default:
			}
			_ = os.WriteFile(plain, []byte("plain"), 0o644)
			_ = os.Rename(plain, target)
			_ = os.Symlink(outside, link)
			_ = os.Rename(link, target)
		}
	}()
	leaked := 0
	for i := 0; i < 4000 && leaked == 0; i++ {
		if got := here.getAs(token, "/api/instances/"+id+"/file?path=race.txt"); strings.Contains(got.Body.String(), "OUTSIDE-SECRET") {
			leaked++
		}
	}
	close(stop)
	<-done
	if leaked > 0 {
		t.Fatalf("a file outside the folder was served through a link swapped in after the path was resolved")
	}
}

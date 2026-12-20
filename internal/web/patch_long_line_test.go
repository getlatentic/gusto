package web

import (
	"bufio"
	"io"
	"testing"
)

// endlessLine is a reader of one line that never ends: 'x' after 'x', counting what was read.
type endlessLine struct {
	header []byte
	read   int64
	most   int64
}

func (e *endlessLine) Read(p []byte) (int, error) {
	if len(e.header) > 0 {
		n := copy(p, e.header)
		e.header = e.header[n:]
		e.read += int64(n)
		return n, nil
	}
	if e.read >= e.most {
		return 0, io.EOF
	}
	n := min(int64(len(p)), e.most-e.read)
	for i := range p[:n] {
		p[i] = 'x'
	}
	e.read += n
	return int(n), nil
}

// A page load reads no more of a patch than it draws plus the binary contents it may pass over, whatever is stored: a patch
// holding one huge line, as a minified file's change is, must not be read to its end on every load.
func TestReadingAPatchWithOneHugeLineStopsNearWhatItDraws(t *testing.T) {
	header := "diff --git a/min.js b/min.js\n--- a/min.js\n+++ b/min.js\n@@ -1 +1 @@\n+"
	source := &endlessLine{header: []byte(header), most: 64 << 20}
	read := patchReading{left: drawn}
	read.all(bufio.NewReaderSize(source, 64<<10))
	if !read.cut {
		t.Fatalf("the patch was not called cut")
	}
	if bound := int64(drawn + mostPassedOver + 1<<20); source.read > bound {
		t.Errorf("one page load read %d bytes of the patch, past the %d it may", source.read, bound)
	}
}

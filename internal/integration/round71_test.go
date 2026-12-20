package integration

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"strings"
	"testing"
	"time"
)

// A tar.gz whose entries are empty files with a 1 MiB extended header each unpacks to nothing, so the byte count never moves,
// yet every header is inflated and parsed: 50 MiB of upload inflates to some 50 GiB of read time.
func TestReview71HeaderPaddingIsInflatedWithoutLimit(t *testing.T) {
	var out bytes.Buffer
	zipped := gzip.NewWriter(&out)
	writer := tar.NewWriter(zipped)
	pad := strings.Repeat("x", 1<<20-200)
	const entries = 1024 // 1 GiB inflated
	for i := range entries {
		if err := writer.WriteHeader(&tar.Header{Name: "f" + itoa(i), Mode: 0o644, Typeflag: tar.TypeReg, PAXRecords: map[string]string{"comment": pad}}); err != nil {
			t.Fatal(err)
		}
	}
	writer.Close()
	zipped.Close()
	t.Logf("upload %d KiB", out.Len()>>10)
	start := time.Now()
	_, err := unpack(out.Bytes(), t.TempDir(), 5000, 1<<20)
	took := time.Since(start)
	t.Logf("took %v err=%v", took, err)
	if err == nil {
		t.Errorf("1 GiB of header padding was inflated and accepted with maxBytes=1MiB (took %v)", took)
	}
}

//go:build !windows

package integration

import (
	"archive/zip"
	"bytes"
	"fmt"
	"runtime"
	"testing"
	"time"
)

// A zip of half a million empty entries fits the upload limit and is refused for holding more than MaxFiles, but only after
// archive/zip has read its whole central directory into memory: the count the archive declares is not looked at first, so one
// upload costs several times its own size, and uploads at once add up.
func TestReview81AZipOfManyEntriesIsRefusedBeforeItsDirectoryIsHeld(t *testing.T) {
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	const n = 500_000
	for i := 0; i < n; i++ {
		h := &zip.FileHeader{Name: fmt.Sprintf("%d", i), Method: zip.Store}
		if _, err := w.CreateHeader(h); err != nil {
			t.Fatal(err)
		}
	}
	w.Close()
	t.Logf("zip is %d MiB for %d entries (limit %d MiB)", out.Len()>>20, n, MaxUpload>>20)
	data := out.Bytes()
	runtime.GC()
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	start := time.Now()
	_, err := Unpack(data, t.TempDir())
	runtime.ReadMemStats(&b)
	allocated := b.TotalAlloc - a.TotalAlloc
	t.Logf("Unpack: %v after %s, allocated %d MiB", err, time.Since(start), allocated>>20)
	if err == nil {
		t.Fatal("the archive was taken")
	}
	if limit := uint64(len(data))*2 + 16<<20; allocated > limit {
		t.Errorf("a %d MiB upload cost %d MiB of memory before it was refused, more than the %d MiB a refusal should", len(data)>>20, allocated>>20, limit>>20)
	}
}

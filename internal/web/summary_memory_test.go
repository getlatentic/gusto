package web

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/pkg/task"
)

// The cache counts a summary's memory by the length of each name it keeps. A hostile patch whose header lines are long but whose
// names are short makes each kept name hold its whole header line alive, so the cache keeps far more than it counts.
func TestCachedSummaryHoldsNoMoreThanItCounts(t *testing.T) {
	dir := task.Dir(t.TempDir())
	if err := os.MkdirAll(dir.Out(), 0o755); err != nil {
		t.Fatal(err)
	}
	var patch strings.Builder
	junk := strings.Repeat("j", 60<<10)
	for each := range 300 {
		fmt.Fprintf(&patch, "diff --git a/%s b/f%d\nBinary files differ\n", junk, each)
	}
	if err := os.WriteFile(dir.OutFile("diff.patch"), []byte(patch.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	patch.Reset()
	cache := newPatchCache()
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	summary := cache.summary(dir, "diff.patch")
	runtime.GC()
	runtime.ReadMemStats(&after)
	held := int64(after.HeapAlloc) - int64(before.HeapAlloc)
	counted := int64(summaryBytes(summary))
	if len(summary.Names) != 300 || summary.Names[0] != "f0" {
		t.Fatalf("names %d, first %q", len(summary.Names), summary.Names[0])
	}
	if held > 8*counted+(1<<20) {
		t.Errorf("the cached summary holds %d bytes but the cache counts %d", held, counted)
	}
	runtime.KeepAlive(cache)
}

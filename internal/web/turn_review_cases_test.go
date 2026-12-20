package web

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/pkg/task"
)

// renamedInto is a rename of x into a folder whose name holds " b/", as git writes it: the header's last " b/" is inside the new
// name, and the "+++" line names the file whole.
func renamedInto(added ...string) string {
	patch := "diff --git a/x b/d b/f\nsimilarity index 86%\nrename from x\nrename to d b/f\nindex 01f84f8..94aa975 100644\n--- a/x\n+++ b/d b/f\t\n@@ -8,3 +8,4 @@ l7\n l8\n l9\n l10\n"
	for _, line := range added {
		patch += "+" + line + "\n"
	}
	return patch
}

// A line the agent hid by calling its own commit brought, in a file it renamed into a folder named "d b", is in the whole
// difference and not in its own changes, so the file must be named as also changed by what was brought.
func TestRenameIntoFolderWithSpaceBHidesABroughtLine(t *testing.T) {
	here, thread, id := aTurnWithPatches(t, renamedInto("honest", "EVIL"), renamedInto("honest"))
	var page changesJSON
	here.as(t, alice).data(t, thread+"/changes/"+id, &page)
	if !slices.Contains(page.AlsoBrought, "d b/f") {
		t.Errorf("the file the whole difference shows differently is not named: also brought %v, left out %v", page.AlsoBrought, page.LeftOut)
	}
}

// A pure rename into a folder named "d b" has no "+++" line, so its name is read from the header, and must still be the file's.
func TestPureRenameIntoFolderWithSpaceBIsNamedRight(t *testing.T) {
	pure := "diff --git a/x b/d b/f\nsimilarity index 100%\nrename from x\nrename to d b/f\n"
	here, thread, id := aTurnWithPatches(t, pure, pure)
	var page changesJSON
	here.as(t, alice).data(t, thread+"/changes/"+id, &page)
	if page.Patch == nil || len(page.Patch.Files) != 1 || page.Patch.Files[0].Name != "d b/f" {
		t.Errorf("the renamed file is shown as %+v", page.Patch)
	}
}

// Comparing a turn's own changes with the whole difference costs time in proportion to the files, not their square: a pull that
// moved a folder of 40,000 files is read on every load of the conversation.
func TestAgainstWholeIsNotQuadraticInRenames(t *testing.T) {
	const files = 40000
	var whole strings.Builder
	for i := range files {
		fmt.Fprintf(&whole, "diff --git a/old/%d b/new/%d\nsimilarity index 100%%\nrename from old/%d\nrename to new/%d\n", i, i, i, i)
	}
	dir := task.Dir(t.TempDir())
	os.MkdirAll(dir.Out(), 0o755)
	os.WriteFile(filepath.Join(dir.Out(), "diff.patch"), []byte(whole.String()), 0o644)
	summary := summarizePatch(dir, "diff.patch")
	start := time.Now()
	left, _ := againstWhole(patchSummary{}, summary)
	if took := time.Since(start); took > 500*time.Millisecond {
		t.Errorf("comparing %d renamed files took %v", files, took)
	}
	if len(left) != 2*files {
		t.Errorf("left out %d files", len(left))
	}
}

// What the patch cache keeps is bounded in bytes, not only in patches: a cache of 4096 patches each naming 100,000 files would
// hold gigabytes. Eight such patches are kept here, and the cache must stay under its budget.
func TestPatchCacheIsBoundedInBytes(t *testing.T) {
	const files = 100000
	var whole strings.Builder
	for i := range files {
		fmt.Fprintf(&whole, "diff --git a/src/generated/file-%06d.txt b/src/generated/file-%06d.txt\nnew file mode 100644\n--- /dev/null\n+++ b/src/generated/file-%06d.txt\n@@ -0,0 +1 @@\n+x\n", i, i, i)
	}
	cache := newPatchCache()
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for range 8 {
		dir := task.Dir(t.TempDir())
		os.MkdirAll(dir.Out(), 0o755)
		os.WriteFile(filepath.Join(dir.Out(), "diff.patch"), []byte(whole.String()), 0o644)
		cache.summary(dir, "diff.patch")
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	if held := int64(after.HeapAlloc) - int64(before.HeapAlloc); held > mostCachedBytes {
		t.Errorf("the cache holds %d MB for 8 patches", held>>20)
	}
	runtime.KeepAlive(cache)
}

package web

import (
	"slices"
	"testing"
)

// A whole difference that renames x.txt to y.txt and also writes a new x.txt names x.txt twice: once as a section and once as the
// rename's source. A turn whose own changes mention neither should have x.txt left out once, and be counted once.
func TestALeftOutFileIsNamedOnceWhenItIsAlsoARenameSource(t *testing.T) {
	whole := "diff --git a/x.txt b/y.txt\nsimilarity index 100%\nrename from x.txt\nrename to y.txt\n" +
		"diff --git a/x.txt b/x.txt\nnew file mode 100644\n--- /dev/null\n+++ b/x.txt\n@@ -0,0 +1 @@\n+new\n" +
		"diff --git a/own.txt b/own.txt\nnew file mode 100644\n--- /dev/null\n+++ b/own.txt\n@@ -0,0 +1 @@\n+mine\n"
	own := "diff --git a/own.txt b/own.txt\nnew file mode 100644\n--- /dev/null\n+++ b/own.txt\n@@ -0,0 +1 @@\n+mine\n"
	here, thread, id := aTurnWithPatches(t, whole, own)
	var page changesJSON
	here.as(t, alice).data(t, thread+"/changes/"+id, &page)
	sorted := slices.Sorted(slices.Values(page.LeftOut))
	if page.LeftOutCount != 2 || !slices.Equal(sorted, []string{"x.txt", "y.txt"}) {
		t.Errorf("left out %v, counted %d; wanted x.txt and y.txt, 2", page.LeftOut, page.LeftOutCount)
	}
}

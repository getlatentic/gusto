package audit

import (
	"reflect"
	"strings"
	"testing"
)

// A content line longer than bufio's 4096-byte buffer is read in pieces, and a piece that starts with "diff --git " is taken for a
// header: a file's contents name a file the patch never touches.
func TestALongContentLineNamesNoFile(t *testing.T) {
	line := "+" + strings.Repeat("x", 4095) + "diff --git a/forged b/forged\n"
	patch := "diff --git a/real b/real\nnew file mode 100644\n--- /dev/null\n+++ b/real\n@@ -0,0 +1 @@\n" + line
	files, err := changedFiles(strings.NewReader(patch))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(files, []string{"real"}) {
		t.Fatalf("files = %q, want only real", files)
	}
}

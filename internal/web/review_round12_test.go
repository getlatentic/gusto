package web

import (
	"net/http"
	"strings"
	"testing"
)

// JSON makes each stray byte of a name U+FFFD, but strings.ToValidUTF8 makes a run of them one U+FFFD: a name with two stray
// bytes side by side reaches the page as two, and namesFile compares that with one, so every comment on the file is refused.
func TestACommentOnANameWithTwoStrayBytesIsTaken(t *testing.T) {
	patch := "diff --git \"a/r\\377\\376.txt\" \"b/r\\377\\376.txt\"\nnew file mode 100644\n--- /dev/null\n+++ \"b/r\\377\\376.txt\"\n@@ -0,0 +1 @@\n+x\n"
	here, thread, id := aTurnWithPatches(t, patch, patch)
	var page changesJSON
	here.as(t, alice).data(t, thread+"/changes/"+id, &page)
	if page.Patch == nil || len(page.Patch.Files) != 1 {
		t.Fatalf("the page shows %+v", page.Patch)
	}
	name := page.Patch.Files[0].Name
	sent := here.as(t, alice).ask(t, "POST", thread+"/changes/"+id+"/comment", commentForm(name, "x", "why this name?"))
	if sent.Code != http.StatusSeeOther || strings.Contains(sent.Header().Get("Location"), "refused") {
		t.Errorf("a comment on %q, as the page names it, landed at %s", name, sent.Header().Get("Location"))
	}
}

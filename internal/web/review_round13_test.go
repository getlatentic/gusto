package web

import (
	"net/http"
	"strings"
	"testing"
)

// A repository with core.quotePath=false (its .git/config is the agent's to write) makes git print a name's stray bytes as they
// are, unquoted. readPatch makes a run of them one U+FFFD (strings.ToValidUTF8), while namesFile makes each byte one, so the
// name the page shows is never found among the reply's changes, and every comment on that file is refused.
func TestACommentOnAnUnquotedNameWithStrayBytesIsTaken(t *testing.T) {
	name := "r\xff\xfe.txt"
	patch := "diff --git a/" + name + " b/" + name + "\nnew file mode 100644\n--- /dev/null\n+++ b/" + name + "\n@@ -0,0 +1 @@\n+x\n"
	here, thread, id := aTurnWithPatches(t, patch, patch)
	var page changesJSON
	here.as(t, alice).data(t, thread+"/changes/"+id, &page)
	if page.Patch == nil || len(page.Patch.Files) != 1 {
		t.Fatalf("the page shows %+v", page.Patch)
	}
	shown := page.Patch.Files[0].Name
	sent := here.as(t, alice).ask(t, "POST", thread+"/changes/"+id+"/comment", commentForm(shown, "x", "why this name?"))
	if sent.Code != http.StatusSeeOther || strings.Contains(sent.Header().Get("Location"), "refused") {
		t.Errorf("a comment on %q, as the page names it, landed at %s", shown, sent.Header().Get("Location"))
	}
}

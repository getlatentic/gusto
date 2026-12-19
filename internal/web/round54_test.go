//go:build !windows

package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A link in the room's folder (the agent makes them freely) with the name of a file somebody sends: the file is numbered beside
// it as it is beside any other taken name. folderPath turns a link away, and freePath passes that error up as it is, so the
// message is refused, whole, for a name that an ordinary file with the same name would have been numbered for.
func TestReview54AFileSentUnderTheNameOfALinkIsNumberedNotRefused(t *testing.T) {
	work := &roomWork{}
	here, id, thread := aRoom(t, work, [2]string{"Scout", "fixture"})
	mine := here.as(t, alice)
	folder := here.server.instances.AgentFolder(id)
	if err := os.Symlink("elsewhere", filepath.Join(folder, "report.pdf")); err != nil {
		t.Fatal(err)
	}
	answer := sayWith(mine, thread, "@Scout read this", map[string]string{"report.pdf": "mine"})
	if strings.Contains(answer.Header().Get("Location"), "refused") {
		t.Fatalf("the message was refused: %s", answer.Header().Get("Location"))
	}
	if kept, _ := os.ReadFile(filepath.Join(folder, "report (2).pdf")); string(kept) != "mine" {
		t.Errorf("report (2).pdf holds %q", kept)
	}
}

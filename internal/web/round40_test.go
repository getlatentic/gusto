package web

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

// The Files page lists a folder's files so the person can open each: a folder with more files than the page draws leaves the rest
// out of the list with no way to reach them, and no word that it did.
func TestFilesPageReachesEveryFileOfAFolder(t *testing.T) {
	site, id, folder := viewerSite(t)
	const total = filesShown + 15
	for i := 0; i < total; i++ {
		if err := os.WriteFile(filepath.Join(folder, fmt.Sprintf("f%03d.txt", i)), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var page struct{ Here map[string]any }
	site.data(t, "/files?at="+id, &page)
	files, _ := page.Here["files"].([]any)
	if cut, _ := page.Here["filesCut"].(bool); len(files) < total && !cut {
		t.Fatalf("the page lists %d of the folder's %d files, saying nothing of the rest (fields %v)", len(files), total, keysOf(page.Here))
	}
}

func keysOf(m map[string]any) []string {
	var keys []string
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

// An archived room is kept as it was: its creator may not make a folder in it through the explorer either.
func TestAnArchivedRoomTakesNoFolderFromTheExplorer(t *testing.T) {
	here, id, _ := aRoomWithBob(t, &roomWork{})
	mine := here.as(t, alice)
	mine.ask(t, "POST", "/rooms/"+id+"/archive", url.Values{"archive": {"on"}})
	made := mine.ask(t, "POST", "/chat/folders", url.Values{"at": {id}, "name": {"sneaked"}})
	if _, err := os.Stat(filepath.Join(here.server.instances.AgentFolder(id), "sneaked")); err == nil {
		t.Errorf("a folder was made in an archived room's folder (answered %d)", made.Code)
	}
}

// A turn that deleted a folder's index.html left no page there, so the reply offers no preview of it.
func TestNoPreviewOfAPageTheTurnDeleted(t *testing.T) {
	view := viewOf(patchSummary{Names: []string{"site/index.html", "notes.md"}, Deleted: []string{"site/index.html"}}, nil, nil)
	if len(view.Previews) != 0 {
		t.Fatalf("a preview is offered of %v, whose index.html the turn deleted", view.Previews)
	}
}

// A chat started from the explorer goes into one of the person's own agents. A room's folder is not one: its conversation is the
// room's, with its people and the agents it asks, so nothing is said in it as a plain chat, least of all once it is archived.
func TestAChatIsNotStartedInAnArchivedRoomsFolder(t *testing.T) {
	here, id, thread := aRoom(t, &roomWork{}, [2]string{"Scout", "fixture"})
	mine := here.as(t, alice)
	mine.ask(t, "POST", "/rooms/"+id+"/archive", url.Values{"archive": {"on"}})
	before := len(here.server.instances.Latest(id).Turns)
	got := mine.ask(t, "POST", "/chat", url.Values{"at": {id}, "said": {"hello"}})
	if after := len(here.server.instances.Latest(id).Turns); after != before {
		t.Fatalf("a chat turn was started in an archived room (%s): answered %d %q, turns %d -> %d", thread, got.Code, got.Header().Get("Location"), before, after)
	}
}

// A room has the one conversation its people share: another thread opened on it through the agent routes would be the room's newest,
// which its files panel, its progress and its members' links all follow.
func TestARoomTakesNoSecondThreadFromTheAgentRoute(t *testing.T) {
	here, id, _ := aRoom(t, &roomWork{}, [2]string{"Scout", "fixture"})
	mine := here.as(t, alice)
	mine.ask(t, "POST", "/rooms/"+id+"/archive", url.Values{"archive": {"on"}})
	before := len(here.server.instances.Threads(id))
	got := mine.ask(t, "POST", "/instances/"+id+"/threads", url.Values{"title": {"another"}})
	if after := len(here.server.instances.Threads(id)); after != before {
		t.Fatalf("a thread was opened on an archived room: answered %d, threads %d -> %d", got.Code, before, after)
	}
}

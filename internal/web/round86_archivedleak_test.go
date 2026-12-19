package web

import (
	"net/http"
	"net/url"
	"testing"
)

// A room that is not there and one a person is not in are the same answer, so a guess cannot tell the two apart. The archived-room
// refusal must not come before that rule.
func TestAStrangerCannotTellAnArchivedRoomFromNoRoom(t *testing.T) {
	site, id, _ := aRoom(t, &roomWork{})
	site.as(t, alice).ask(t, "POST", "/rooms/"+id+"/archive", url.Values{"archive": {"on"}})
	stranger := site.as(t, bob)
	missing := stranger.ask(t, "POST", "/rooms/000000000000/guidelines", url.Values{"guidelines": {"x"}})
	archived := stranger.ask(t, "POST", "/rooms/"+id+"/guidelines", url.Values{"guidelines": {"x"}})
	if missing.Code != http.StatusNotFound {
		t.Fatalf("a room that is not there answered %d", missing.Code)
	}
	if archived.Code != missing.Code {
		t.Fatalf("a stranger is told the room exists and is archived: %d, where no room answers %d", archived.Code, missing.Code)
	}
}

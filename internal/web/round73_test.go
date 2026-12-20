package web

import (
	"net/http"
	"net/url"
	"path/filepath"
	"testing"

	"github.com/getlatentic/gusto/internal/roster"
)

// A person whose given name holds " @" and another member's name can be drawn twice over by one message: "@Ann @Scout" is
// a mention of "Ann @Scout" and of "Scout" that begins inside it.
func TestReview73AMessageMentioningANameInsideAnotherNameCanBeDrawn(t *testing.T) {
	site, id, thread := aRoom(t, &roomWork{}, [2]string{"Scout", "fixture"})
	path := filepath.Join(t.TempDir(), "members.json")
	if err := roster.Write(path, roster.Roster{Members: []roster.Member{{Email: alice, Name: "Ann @Scout", Role: "admin"}}}); err != nil {
		t.Fatal(err)
	}
	site.server.UseRoster(path)
	mine := site.as(t, alice)
	said := mine.ask(t, "POST", "/instances/"+id+"/threads/"+thread[len("/instances/"+id+"/threads/"):]+"/say", url.Values{"said": {"@Ann @Scout hello"}})
	if said.Code != http.StatusSeeOther {
		t.Fatalf("saying it gave %d: %s", said.Code, said.Body)
	}
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("drawing the conversation panicked: %v", r)
		}
	}()
	got := mine.ask(t, "GET", "/app/api/instances/"+id+"/threads/"+thread[len("/instances/"+id+"/threads/"):]+"/turns", nil)
	if got.Code != http.StatusOK {
		t.Fatalf("the turns gave %d", got.Code)
	}
}

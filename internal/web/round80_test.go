package web

import (
	"net/http"
	"net/url"
	"testing"
)

// A person an admin took out of a room is out of it, though they made it.
func TestReview80AFounderTakenOutOfTheirRoomHasNoWayBackIn(t *testing.T) {
	work := &roomWork{}
	site, id, thread := aRoom(t, work, [2]string{"Scout", "fixture"})
	mine, his := site.as(t, alice), site.as(t, bob)
	mine.ask(t, "POST", "/rooms/"+id+"/members", url.Values{"who": {bob}, "role": {"admin"}})
	if got := his.ask(t, "POST", "/rooms/"+id+"/members/remove", url.Values{"who": {alice}}); got.Code != http.StatusSeeOther {
		t.Fatalf("taking alice out gave %d", got.Code)
	}
	held, _ := site.server.instances.Get(id)
	if held.RoleOf(alice) != "" {
		t.Fatalf("alice is still in the room: %+v", held.Members)
	}
	if got := mine.ask(t, "GET", thread, nil); got.Code != http.StatusNotFound {
		t.Errorf("a person taken out of the room reads it: %d", got.Code)
	}
	if got := mine.ask(t, "POST", thread+"/say", url.Values{"said": {"still here"}}); got.Code != http.StatusNotFound {
		t.Errorf("a person taken out of the room speaks in it: %d", got.Code)
	}
	if got := mine.ask(t, "POST", "/instances/"+id+"/remove", url.Values{}); got.Code == http.StatusSeeOther {
		t.Errorf("a person taken out of the room deletes it: %d", got.Code)
	}
}

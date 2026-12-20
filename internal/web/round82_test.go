package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// An admin sees everybody's work, yet a chat the admin starts is their own: it goes to an agent of theirs, never to one a colleague keeps.
func TestReview82AnAdminsNewChatDoesNotLandInAColleaguesAgent(t *testing.T) {
	site := open(t)
	site.server.UseAdmins([]string{"admin@example.com"})
	hers := site.as(t, alice)
	first := hers.ask(t, "POST", "/chat", url.Values{"said": {"hello"}, "harness": {"fixture"}})
	if first.Code != http.StatusSeeOther {
		t.Fatalf("alice's chat gave %d %s", first.Code, first.Body)
	}
	aliceAgent := strings.TrimPrefix(first.Header().Get("Location")[:strings.Index(first.Header().Get("Location"), "/threads/")], "/instances/")
	admin := site.as(t, "admin@example.com")
	second := admin.ask(t, "POST", "/chat", url.Values{"said": {"hi from the admin"}, "harness": {"fixture"}})
	where := second.Header().Get("Location")
	if second.Code != http.StatusSeeOther || !strings.Contains(where, "/threads/") {
		t.Fatalf("the admin's chat gave %d %s", second.Code, where)
	}
	if strings.Contains(where, "/instances/"+aliceAgent+"/") {
		t.Errorf("the admin's chat went into alice's agent %s: %s", aliceAgent, where)
	}
}

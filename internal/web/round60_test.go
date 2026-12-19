package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// The new-room box takes 60 characters; a longer name sent without the box must be refused plainly or kept, never a server error.
func TestReview60AVeryLongRoomNameIsRefusedPlainly(t *testing.T) {
	site := openOffering(t, twoHarnesses())
	mine := site.as(t, alice)
	made := mine.ask(t, "POST", "/rooms", url.Values{"name": {strings.Repeat("a", 400)}})
	if made.Code != http.StatusSeeOther {
		t.Fatalf("a 400 letter room name gave %d: %.200s", made.Code, made.Body)
	}
	if loc := made.Header().Get("Location"); strings.Contains(loc, "refused") == false && !strings.Contains(loc, "/threads/") {
		t.Fatalf("odd landing %s", loc)
	}
}

func TestReview60ARoutineTitleIsAShortLine(t *testing.T) {
	site := open(t)
	site.signIn(t)
	where := startedInstance(t, site)
	answer := site.ask(t, "POST", where+"/routines", url.Values{"title": {strings.Repeat("t", 3<<20)}, "prompt": {"go"}, "every": {"6"}})
	if loc := answer.Header().Get("Location"); !strings.Contains(loc, "refused=") {
		t.Fatalf("a 3 MB title was kept as a routine's title (%d to %.60q)", answer.Code, loc)
	}
}

// The box takes 60 characters; a longer name sent without the box is refused in words, not with the server's own error.
func TestReview60ALongRoomNameIsRefusedInWords(t *testing.T) {
	site := openOffering(t, twoHarnesses())
	mine := site.as(t, alice)
	made := mine.ask(t, "POST", "/rooms", url.Values{"name": {strings.Repeat("a", 400)}})
	loc, _ := url.QueryUnescape(made.Header().Get("Location"))
	if strings.Contains(loc, "mkdir") || strings.Contains(loc, "/") && strings.Contains(loc, "var") || !strings.Contains(loc, "refused") {
		t.Fatalf("the refusal shows the server's file system: %s", loc)
	}
}

// The profile's box for the specialty takes 80 characters, and a persona is told to the agent at the start of every turn; neither
// may be a megabyte.
func TestReview60AnAgentsSpecialtyAndPersonaAreBounded(t *testing.T) {
	for field, size := range map[string]int{"specialty": 1 << 20, "persona": 3 << 20} {
		site := openOffering(t, twoHarnesses())
		mine := site.as(t, alice)
		form := url.Values{"name": {"Atlas"}, "harness": {"other"}, "model": {"platform/test-model"}, field: {strings.Repeat("x", size)}}
		made := mine.ask(t, "POST", "/members/agents", form)
		if loc := made.Header().Get("Location"); !strings.Contains(loc, "refused") {
			t.Errorf("an agent was made with a %d byte %s: %.60q", size, field, loc)
		}
	}
}

// The box for an agent's title takes a short line; a title sent without the box may not be megabytes kept in the agent's record.
func TestReview60AnAgentsTitleIsBounded(t *testing.T) {
	site := open(t)
	site.signIn(t)
	started := site.ask(t, "POST", "/instances", url.Values{"harness": {"fixture"}, "title": {strings.Repeat("t", 3<<20)}})
	if loc := started.Header().Get("Location"); !strings.Contains(loc, "refused") {
		t.Fatalf("an agent was started with a 3 MB title: %.60q", loc)
	}
}

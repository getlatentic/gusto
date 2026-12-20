package web

import (
	"net/url"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/crew"
)

// An agent kept before the limits existed may hold a longer specialty; changing only its name must still work.
func TestReview61RenamingAnAgentWithALongStoredSpecialtyIsNotRefused(t *testing.T) {
	site := openOffering(t, twoHarnesses())
	mine := site.as(t, alice)
	old, err := site.server.crew.Make(crew.Agent{Name: "Atlas", Harness: "other", Model: "platform/test-model", Owner: alice, Specialty: strings.Repeat("s", 500)})
	if err != nil {
		t.Fatal(err)
	}
	got := mine.ask(t, "POST", "/members/agents/"+old.ID, url.Values{"name": {"Atlas Two"}})
	if loc := got.Header().Get("Location"); strings.Contains(loc, "refused") {
		t.Fatalf("renaming an agent was refused because of its stored specialty: %.200s", loc)
	}
}

// A task's brief is shown in the jobs list and kept in the index for every page that lists work; megabytes of it may not be kept.
func TestReview61ATaskBriefIsBounded(t *testing.T) {
	site := open(t)
	site.signIn(t)
	where := startedInstance(t, site)
	got := site.ask(t, "POST", where+"/tasks", url.Values{"brief": {strings.Repeat("b", 3<<20)}, "gate": {"true"}})
	if loc := got.Header().Get("Location"); !strings.Contains(loc, "refused") {
		kept := 0
		for _, rec := range site.index.List() {
			kept = max(kept, len(rec.Brief))
		}
		listed := 0
		for _, path := range []string{"/jobs", "/admin/records"} {
			listed = max(listed, site.ask(t, "GET", path, nil).Body.Len())
		}
		t.Fatalf("a 3 MB brief was accepted (%d to %.60q); longest kept brief %d bytes, largest listing %d bytes", got.Code, loc, kept, listed)
	}
}

// Every routine opens a conversation and is read again by every add and every scheduler tick; one agent may not hold any number.
func TestReview61AnAgentsRoutinesAreCounted(t *testing.T) {
	site := open(t)
	site.signIn(t)
	where := startedInstance(t, site)
	refused := false
	for i := 0; i < 400 && !refused; i++ {
		answer := site.ask(t, "POST", where+"/routines", url.Values{"title": {"r"}, "prompt": {"go"}, "every": {"6"}})
		refused = strings.Contains(answer.Header().Get("Location"), "refused=")
	}
	id := strings.TrimPrefix(where, "/instances/")
	kept, _ := site.server.instances.Routines(id)
	if !refused {
		t.Fatalf("400 routines were added to one agent with no refusal (%d kept)", len(kept))
	}
}

// A person may make any number of rooms.
func TestReview61RoomsMadeByOnePersonAreCounted(t *testing.T) {
	site := openOffering(t, twoHarnesses())
	mine := site.as(t, alice)
	refused := false
	made := 0
	for i := 0; i < 300 && !refused; i++ {
		answer := mine.ask(t, "POST", "/rooms", url.Values{"name": {"room " + strings.Repeat("x", i%7) + string(rune('a'+i%26)) + strings.Repeat("y", i/26)}})
		refused = strings.Contains(answer.Header().Get("Location"), "refused")
		if !refused {
			made++
		}
	}
	if !refused {
		t.Fatalf("%d rooms were made by one person with no refusal", made)
	}
}

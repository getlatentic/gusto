package web

import (
	"net/url"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/crew"
)

// A thread's title is shown in every list of conversations; startInstance limits it to 120 characters, opening a thread does not.
func TestReview62AThreadTitleIsBounded(t *testing.T) {
	site := open(t)
	site.signIn(t)
	where := startedInstance(t, site)
	got := site.ask(t, "POST", where+"/threads", url.Values{"title": {strings.Repeat("t", 3<<20)}})
	if loc := got.Header().Get("Location"); !strings.Contains(loc, "refused") {
		id := strings.TrimPrefix(where, "/instances/")
		longest := 0
		for _, th := range site.server.instances.Threads(id) {
			longest = max(longest, len(th.Title))
		}
		t.Fatalf("a 3 MB thread title was accepted (%d to %.60q); longest kept title %d bytes", got.Code, loc, longest)
	}
}

// Who may use an agent is kept in the agent's own file and read with it; an address is a short thing.
func TestReview62AnAgentAccessAddressIsBounded(t *testing.T) {
	site := openOffering(t, twoHarnesses())
	mine := site.as(t, alice)
	made, err := site.server.crew.Make(crew.Agent{Name: "Atlas", Harness: "other", Model: "platform/test-model", Owner: alice})
	if err != nil {
		t.Fatal(err)
	}
	got := mine.ask(t, "POST", "/members/agents/"+made.ID+"/access", url.Values{"who": {strings.Repeat("a", 3<<20) + "@x.io"}, "action": {"add"}})
	kept, _ := site.server.crew.Get(made.ID)
	if len(kept.Access) > 0 && len(kept.Access[0]) > 1000 {
		t.Fatalf("a 3 MB address was kept as access (%d to %.60q): %d bytes", got.Code, got.Header().Get("Location"), len(kept.Access[0]))
	}
}

// Each agent a person makes is read by every list of agents and by every name check.
func TestReview62AgentsMadeByOnePersonAreCounted(t *testing.T) {
	site := openOffering(t, twoHarnesses())
	mine := site.as(t, alice)
	made := 0
	refused := false
	for i := 0; i < 300 && !refused; i++ {
		name := "Agent " + strings.Repeat("x", i%7) + string(rune('a'+i%26)) + strings.Repeat("y", i/26)
		if len(name) > 32 {
			name = name[:32]
		}
		answer := mine.ask(t, "POST", "/members/agents", url.Values{"name": {name}, "harness": {"other"}})
		refused = strings.Contains(answer.Header().Get("Location"), "refused")
		if !refused {
			made++
		}
	}
	if !refused {
		t.Fatalf("%d agents were made by one person with no refusal", made)
	}
}

// A conversation is read whole to number the next one, and listed whole; one agent may not hold any number.
func TestReview62ThreadsOfOneAgentAreCounted(t *testing.T) {
	site := open(t)
	site.signIn(t)
	where := startedInstance(t, site)
	refused := false
	for i := 0; i < 600 && !refused; i++ {
		answer := site.ask(t, "POST", where+"/threads", url.Values{"title": {"t"}})
		refused = strings.Contains(answer.Header().Get("Location"), "refused")
	}
	if !refused {
		t.Fatalf("600 conversations were opened on one agent with no refusal")
	}
}

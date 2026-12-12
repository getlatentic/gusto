package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/crew"
	"github.com/getlatentic/gusto/pkg/spend"
)

const notesPatch = "diff --git a/notes/@Atlas.md b/notes/@Atlas.md\nnew file mode 100644\n--- /dev/null\n+++ b/notes/@Atlas.md\n@@ -0,0 +1 @@\n+hello @Atlas\n"

// scoutsChanges is a room with Scout and Atlas in which Scout made a change, and where its changes are.
func scoutsChanges(t *testing.T, work *roomWork) (*site, string, string, string) {
	t.Helper()
	work.patch = notesPatch
	site, id, thread := aRoom(t, work, [2]string{"Scout", "fixture"}, [2]string{"Atlas", "other"})
	site.as(t, alice).ask(t, "POST", thread+"/say", url.Values{"said": {"@Scout write the notes"}})
	work.waitTurns(t, site, 1)
	turns := site.server.instances.Latest(id).Turns
	return site, id, thread, thread + "/changes/" + turns[len(turns)-1]
}

func commentForm(file, quote, said string) url.Values {
	return url.Values{"file": {file}, "quote": {quote}, "line": {"1"}, "side": {"new"}, "said": {said}}
}

// A comment in a room asks the agent that made the change and nobody else, though the file's name and the line name another.
func TestACommentInARoomAsksOnlyTheAgentThatMadeTheChange(t *testing.T) {
	work := &roomWork{}
	site, _, thread, changes := scoutsChanges(t, work)
	sent := site.as(t, alice).ask(t, "POST", changes+"/comment", commentForm("notes/@Atlas.md", "hello @Atlas", "please fix"))
	if where := sent.Header().Get("Location"); sent.Code != http.StatusSeeOther || !strings.HasPrefix(where, thread+"#") {
		t.Fatalf("the comment answered %d to %s", sent.Code, where)
	}
	heard := work.waitTurns(t, site, 2)
	if len(heard) != 2 || heard[1].Agent != heard[0].Agent {
		t.Fatalf("the comment asked %+v", heard)
	}
	if !strings.Contains(heard[1].Brief, "says to you:\n@Scout\nAbout notes/@Atlas.md, line 1:\n> hello @Atlas\n\nplease fix") {
		t.Errorf("Scout was given %q", heard[1].Brief)
	}
}

// A comment to an agent that has spent its allowance in the room is refused, and says why.
func TestACommentToAnAgentPastItsAllowanceIsRefused(t *testing.T) {
	work := &roomWork{patch: notesPatch}
	site, id, thread := aRoomWithBob(t, work)
	ledger := spend.NewLedger(spend.Policy{})
	site.server.UseLedger(ledger)
	atlas := aCrewAgent(t, site, alice, "Atlas", "fixture")
	site.as(t, alice).ask(t, "POST", "/rooms/"+id+"/members/add", url.Values{"agent": {atlas.ID}, "allowance": {"1"}})
	site.as(t, alice).ask(t, "POST", thread+"/say", url.Values{"said": {"@Atlas write the notes"}})
	work.waitTurns(t, site, 1)
	held, _ := site.server.instances.Get(id)
	agent, _ := held.AgentCalled("Atlas")
	dollar := 1.0
	ledger.Begin("earlier", spend.Terms{Allowance: spend.AllowanceOf(id, agent.ID)})
	ledger.Count("earlier", spend.Call{Path: "/v1/chat/completions", Model: "m", AtUnix: time.Now().Unix(), Status: 200, USD: &dollar})
	turns := site.server.instances.Latest(id).Turns
	sent := site.as(t, alice).ask(t, "POST", thread+"/changes/"+turns[len(turns)-1]+"/comment", commentForm("notes/@Atlas.md", "x", "again"))
	if where := sent.Header().Get("Location"); !strings.Contains(where, "refused") || !strings.Contains(where, "allowance") {
		t.Errorf("a comment past the allowance landed at %s", where)
	}
	if len(work.turns()) != 1 {
		t.Errorf("Atlas was asked again: %+v", work.turns())
	}
}

// A comment to an agent that has left the room asks nobody, and says so.
func TestACommentToAnAgentThatLeftTheRoomIsRefused(t *testing.T) {
	work := &roomWork{}
	site, id, _, changes := scoutsChanges(t, work)
	held, _ := site.server.instances.Get(id)
	scout, _ := held.AgentCalled("Scout")
	site.as(t, alice).ask(t, "POST", "/rooms/"+id+"/agents/"+scout.ID+"/remove", nil)
	sent := site.as(t, alice).ask(t, "POST", changes+"/comment", commentForm("a.md", "x", "please fix"))
	if where := sent.Header().Get("Location"); !strings.Contains(where, "refused") {
		t.Errorf("a comment to an agent that left landed at %s", where)
	}
	if len(work.turns()) != 1 {
		t.Errorf("somebody was asked: %+v", work.turns())
	}
}

// In a person's own conversation the comment is the message, with the file and line as they are, and a long line cut.
func TestACommentIsAMessageQuotingTheFileAndLine(t *testing.T) {
	here, thread, id := aTurnThatPulled(t)
	form := commentForm("own.txt", "@app.route(\"/\") "+strings.Repeat("x", 300), "why this route?")
	form.Set("side", "old")
	form.Set("line", "7")
	sent := here.as(t, alice).ask(t, "POST", thread+"/changes/"+id+"/comment", form)
	if sent.Code != http.StatusSeeOther || strings.Contains(sent.Header().Get("Location"), "refused") {
		t.Fatalf("the comment answered %d to %s", sent.Code, sent.Header().Get("Location"))
	}
	turns := here.as(t, alice).conversation(t, thread)
	said := turns.Turns[len(turns.Turns)-1].Said
	if len(turns.Queued) > 0 {
		said = turns.Queued[len(turns.Queued)-1].Said
	}
	want := "About own.txt, the line 7 it removed:\n> @app.route(\"/\") " + strings.Repeat("x", 200-len("@app.route(\"/\") ")) + "…\n\nwhy this route?"
	if said != want {
		t.Errorf("the message is\n%q\nnot\n%q", said, want)
	}
}

// A comment that says nothing, or names no line, is refused; and nobody comments on a turn they may not read.
func TestACommentIsRefusedWithoutWordsOrALineAndForStrangers(t *testing.T) {
	here, thread, id := aTurnThatPulled(t)
	path := thread + "/changes/" + id + "/comment"
	for name, form := range map[string]url.Values{"no words": commentForm("own.txt", "x", " "), "no line": {"file": {"own.txt"}, "said": {"hi"}}} {
		if got := here.as(t, alice).ask(t, "POST", path, form); !strings.Contains(got.Header().Get("Location"), "refused") {
			t.Errorf("a comment with %s landed at %s", name, got.Header().Get("Location"))
		}
	}
	if got := here.as(t, bob).ask(t, "POST", path, commentForm("own.txt", "x", "hi")); got.Code != http.StatusNotFound {
		t.Errorf("bob commented on alice's turn: %d", got.Code)
	}
}

// The changes page names the agent by the name the comment then asks it by, after its team renamed it.
func TestTheChangesPageNamesTheAgentAsItIsNow(t *testing.T) {
	work := &roomWork{}
	site, id, _, changes := scoutsChanges(t, work)
	held, _ := site.server.instances.Get(id)
	scout, _ := held.AgentCalled("Scout")
	if _, err := site.server.crew.Change(scout.Member, func(a *crew.Agent) error { a.Name = "Scribe"; return nil }); err != nil {
		t.Fatal(err)
	}
	var page changesJSON
	site.as(t, alice).data(t, changes, &page)
	site.as(t, alice).ask(t, "POST", changes+"/comment", commentForm("notes/@Atlas.md", "x", "please fix"))
	heard := work.waitTurns(t, site, 2)
	if page.Agent != "Scribe" || !strings.Contains(heard[1].Brief, "says to you:\n@Scribe\nAbout notes/@Atlas.md") {
		t.Errorf("the page names %q and the comment asked %q", page.Agent, heard[1].Brief)
	}
}

// A comment on a file the turn did not change is refused, so a page made to send one cannot make the message name any file.
func TestACommentOnAFileTheTurnDidNotChangeIsRefused(t *testing.T) {
	work := &roomWork{}
	site, _, _, changes := scoutsChanges(t, work)
	sent := site.as(t, alice).ask(t, "POST", changes+"/comment", commentForm("elsewhere.md", "x", "please fix"))
	if where := sent.Header().Get("Location"); !strings.Contains(where, "refused") {
		t.Errorf("a comment on another file landed at %s", where)
	}
	if len(work.turns()) != 1 {
		t.Errorf("the agent was asked: %+v", work.turns())
	}
}

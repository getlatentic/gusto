package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/tasks"
	"github.com/getlatentic/gusto/pkg/task"
)

// queuedSaids is what the conversation lists as waiting, in order.
func queuedSaids(page conversationJSON) []string {
	var saids []string
	for _, each := range page.Queued {
		saids = append(saids, each.Said)
	}
	return saids
}

// Messages sent while a reply is written wait above the box, out of the conversation, until their turn comes: each can be
// changed, sent now or taken back, and only by whoever may use the conversation.
func TestMessagesSentDuringAReplyWaitAndCanBeChangedSentNowOrTakenBack(t *testing.T) {
	started := holding(t)
	here := withTokens(t)
	ada := here.as(t, alice)
	_, thread := started2(t, here, alice)
	ada.ask(t, "POST", thread+"/say", url.Values{"said": {"a long piece of work"}})
	<-started
	for _, said := range []string{"then the tests", "and the docs", "and a changelog"} {
		ada.ask(t, "POST", thread+"/say", url.Values{"said": {said}})
	}
	page := ada.conversation(t, thread)
	running := page.Latest
	if got := strings.Join(queuedSaids(page), "|"); got != "then the tests|and the docs|and a changelog" || len(page.Turns) != 1 || page.Turns[0].ID != running {
		t.Fatalf("waiting %q, turns %d, latest %s", got, len(page.Turns), running)
	}
	tests, docs, changelog := page.Queued[0].ID, page.Queued[1].ID, page.Queued[2].ID

	for _, path := range []string{"", "/now", "/remove"} {
		if got := here.as(t, bob).ask(t, "POST", thread+"/queued/"+docs+path, url.Values{"said": {"mine now"}}); got.Code != http.StatusNotFound {
			t.Errorf("bob's %q of alice's message answered %d", path, got.Code)
		}
	}
	if got := ada.ask(t, "POST", thread+"/queued/"+running, url.Values{"said": {"rewrite history"}}); !strings.Contains(got.Header().Get("Location"), "refused") {
		t.Errorf("the running turn was changed: %d %s", got.Code, got.Header().Get("Location"))
	}

	if got := ada.ask(t, "POST", thread+"/queued/"+tests, url.Values{"said": {"then only the unit tests"}}); got.Code != http.StatusSeeOther || got.Header().Get("Location") != thread {
		t.Fatalf("changing answered %d to %q", got.Code, got.Header().Get("Location"))
	}
	record, _ := here.index.Get(tests)
	if spec, err := task.Read(record.Dir(here.index.Root())); err != nil || spec.Brief != "then only the unit tests" || record.Brief != spec.Brief {
		t.Errorf("the change reached the task as %q and its spec as %q (%v)", record.Brief, spec.Brief, err)
	}
	if got := ada.ask(t, "POST", thread+"/queued/"+tests, url.Values{"said": {"  "}}); !strings.Contains(got.Header().Get("Location"), "refused") {
		t.Errorf("a message was emptied: %s", got.Header().Get("Location"))
	}

	if got := ada.ask(t, "POST", thread+"/queued/"+docs+"/remove", nil); got.Code != http.StatusSeeOther {
		t.Fatalf("removing answered %d", got.Code)
	}
	if _, found := here.index.Get(docs); found {
		t.Error("a removed message is still a task")
	}

	if got := ada.ask(t, "POST", thread+"/queued/"+changelog+"/now", nil); got.Code != http.StatusSeeOther {
		t.Fatalf("sending now answered %d", got.Code)
	}
	if stopped := turnDone(t, here, running); stopped.State != tasks.Interrupted || stopped.StoppedBy != alice {
		t.Errorf("the reply was not stopped by alice: %+v", stopped)
	}
	select {
	case path := <-started:
		if !strings.HasSuffix(path, changelog) {
			t.Errorf("%s ran next, want the message sent now, %s", path, changelog)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the message sent now never ran")
	}
	page = ada.conversation(t, thread)
	var order []string
	for _, each := range page.Turns {
		order = append(order, each.Said)
	}
	if got := strings.Join(order, "|"); got != "a long piece of work|and a changelog" || strings.Join(queuedSaids(page), "|") != "then only the unit tests" || page.Latest != changelog {
		t.Errorf("turns %q, waiting %q, latest %s", got, queuedSaids(page), page.Latest)
	}
	ada.ask(t, "POST", "/jobs/"+changelog+"/stop", url.Values{"back": {thread}})
	turnDone(t, here, changelog)
	ada.ask(t, "POST", "/jobs/"+tests+"/stop", url.Values{"back": {thread}})
	turnDone(t, here, tests)
}

// Steering from the box goes before what already waits: the reply stops, the steered message runs next, and what waited
// keeps waiting behind it.
func TestSteeringFromTheBoxGoesBeforeWhatAlreadyWaits(t *testing.T) {
	started := holding(t)
	here := withTokens(t)
	ada := here.as(t, alice)
	_, thread := started2(t, here, alice)
	ada.ask(t, "POST", thread+"/say", url.Values{"said": {"a long piece of work"}})
	<-started
	ada.ask(t, "POST", thread+"/say", url.Values{"said": {"then the tests"}})
	running := ada.conversation(t, thread).Latest
	ada.ask(t, "POST", thread+"/say", url.Values{"said": {"stop, use the other file"}, "now": {"1"}})
	turnDone(t, here, running)
	select {
	case path := <-started:
		if record, _ := here.index.Get(path[strings.LastIndex(path, "/")+1:]); record.Brief != "stop, use the other file" {
			t.Errorf("%q ran next, want the steered message", record.Brief)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("nothing ran after the reply was stopped")
	}
	page := ada.conversation(t, thread)
	if last := page.Turns[len(page.Turns)-1]; last.Said != "stop, use the other file" || strings.Join(queuedSaids(page), "|") != "then the tests" {
		t.Errorf("the last turn is %q and %q waits", last.Said, queuedSaids(page))
	}
	for _, id := range []string{page.Latest, page.Queued[0].ID} {
		ada.ask(t, "POST", "/jobs/"+id+"/stop", url.Values{"back": {thread}})
		turnDone(t, here, id)
	}
}

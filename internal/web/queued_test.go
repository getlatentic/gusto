package web

import (
	"context"
	"net/http"
	"net/url"
	"os"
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

// Steering stops only the reply the person saw running. One that ended before the steer arrived is not replaced by stopping
// the message queued behind it, which started meanwhile.
func TestSteeringStopsOnlyTheReplyThePersonSaw(t *testing.T) {
	started := holding(t)
	here := withTokens(t)
	ada := here.as(t, alice)
	_, thread := started2(t, here, alice)
	ada.ask(t, "POST", thread+"/say", url.Values{"said": {"a long piece of work"}})
	<-started
	ada.ask(t, "POST", thread+"/say", url.Values{"said": {"then the tests"}})
	seen := ada.conversation(t, thread)
	a, b := seen.Latest, seen.Queued[0].ID
	// A ends (here by a stop from elsewhere, standing in for it finishing), and B starts.
	ada.ask(t, "POST", "/jobs/"+a+"/stop", url.Values{"back": {thread}})
	turnDone(t, here, a)
	select {
	case path := <-started:
		if !strings.HasSuffix(path, b) {
			t.Fatalf("%s started, want %s", path, b)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("B never started")
	}
	// The page the person steers from still says A is the reply being written.
	ada.ask(t, "POST", thread+"/say", url.Values{"said": {"stop A, use the other file"}, "now": {"1"}, "running": {a}})
	page := ada.conversation(t, thread)
	if record, _ := here.index.Get(b); record.State != tasks.Running || page.Latest != b {
		t.Errorf("steering away from A, which had ended, left B %s and the page at %s", record.State, page.Latest)
	}
	if strings.Join(queuedSaids(page), "|") != "stop A, use the other file" {
		t.Errorf("waiting %q, want the steered message next", queuedSaids(page))
	}
	ada.ask(t, "POST", "/jobs/"+b+"/stop", url.Values{"back": {thread}})
	turnDone(t, here, b)
	next := ada.conversation(t, thread).Latest
	ada.ask(t, "POST", "/jobs/"+next+"/stop", url.Values{"back": {thread}})
	turnDone(t, here, next)
}

// The announcer remembers a queued turn once however often it is changed, and forgets it when it is taken back.
func TestTheAnnouncerForgetsAQueuedTurnTakenBack(t *testing.T) {
	index, err := tasks.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := newAnnouncer(nil)
	defer a.stop()
	index.OnChange(a.note)
	index.OnWithdraw(a.withdrawn)
	add := func(brief string) tasks.Record {
		id, err := index.Reserve(brief, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		record := tasks.Record{ID: id, State: tasks.Queued, Brief: brief, Instance: "chat-a", Thread: "1", Asked: "ada", Queued: tasks.Now()}
		if err := os.MkdirAll(record.Dir(index.Root()).Path(), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := index.Add(record); err != nil {
			t.Fatal(err)
		}
		return record
	}
	add("first")
	second := add("second")
	for range 5 {
		if _, err := index.Rewrite(second.ID, "second again", func(tasks.Record) error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if err := index.Withdraw(second.ID); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if left := len(a.waiting["chat-a"]); left != 1 {
		t.Fatalf("the announcer still holds %d waiting turns for chat-a after the withdrawn one went: %v", left, a.waiting["chat-a"])
	}
}

// A reply whose work is being kept cannot be stopped. Steering then says the message runs when the reply ends, and queues it.
func TestSteeringSaysSoWhenTheReplyCannotBeStopped(t *testing.T) {
	started, release := make(chan string, 4), make(chan struct{})
	testWork = func(ctx context.Context, dir task.Dir) (int, error) {
		started <- dir.Path()
		select {
		case <-release:
		case <-ctx.Done():
		}
		return 0, nil
	}
	t.Cleanup(func() { testWork = nil })
	here := withTokens(t)
	ada := here.as(t, alice)
	_, thread := started2(t, here, alice)
	ada.ask(t, "POST", thread+"/say", url.Values{"said": {"work that gets kept"}})
	<-started
	running := ada.conversation(t, thread).Latest
	if err := here.index.Commit(running); err != nil {
		t.Fatal(err)
	}
	got := ada.ask(t, "POST", thread+"/say", url.Values{"said": {"and then this"}, "now": {"1"}, "running": {running}})
	if where, _ := url.QueryUnescape(got.Header().Get("Location")); !strings.Contains(where, "could not be stopped") {
		t.Errorf("the steer went to %q", where)
	}
	page := ada.conversation(t, thread)
	if record, _ := here.index.Get(running); record.State != tasks.Running || strings.Join(queuedSaids(page), "|") != "and then this" {
		t.Errorf("the reply is %s and %q waits", record.State, queuedSaids(page))
	}
	close(release)
	turnDone(t, here, running)
	turnDone(t, here, page.Queued[0].ID)
}

// The current turn is the one running, and what waits is in the order it runs, even when the thread lists a turn put ahead
// before the one the queue took in the meantime.
func TestTheCurrentTurnIsTheOneRunningWhereverTheThreadListsIt(t *testing.T) {
	of := func(id string, state tasks.State, seq int64) turn {
		return turn{Record: tasks.Record{ID: id, State: state, Seq: seq}, Said: id}
	}
	shown, queued, current := splitQueued([]turn{
		of("a", tasks.Passed, 1), of("c", tasks.Queued, 5), of("b", tasks.Running, 3), of("d", tasks.Queued, 4),
	})
	if current != "b" || len(shown) != 2 || shown[1].ID != "b" || len(queued) != 2 || queued[0].ID != "d" || queued[1].ID != "c" {
		t.Errorf("current %s, shown %v, queued %v", current, shown, queued)
	}
	if _, queued, current := splitQueued([]turn{of("a", tasks.Passed, 1), of("c", tasks.Queued, 6), of("d", tasks.Queued, 4)}); current != "d" || len(queued) != 1 || queued[0].ID != "c" {
		t.Errorf("with nothing running, current %s and queued %v; want the next the queue takes", current, queued)
	}
}

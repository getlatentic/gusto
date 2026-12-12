package web

import (
	"context"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/instance"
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
	if !page.Queued[0].Mine {
		t.Error("alice's own message is not hers to change")
	}

	for _, path := range []string{"", "/now", "/remove"} {
		if got := here.as(t, bob).ask(t, "POST", thread+"/queued/"+docs+path, url.Values{"said": {"mine now"}}); got.Code != http.StatusNotFound {
			t.Errorf("bob's %q of alice's message answered %d", path, got.Code)
		}
	}
	here.signIn(t)
	if got := here.ask(t, "POST", thread+"/queued/"+docs, url.Values{"said": {"an admin's words"}}); !strings.Contains(got.Header().Get("Location"), "refused") {
		t.Errorf("an admin changed alice's words: %d %s", got.Code, got.Header().Get("Location"))
	}
	if record, _ := here.index.Get(docs); record.Brief != "and the docs" {
		t.Errorf("alice's message reads %q", record.Brief)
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
	if record, _ := here.index.Get(docs); record.State != tasks.Interrupted || record.StoppedBy != alice || record.Started != 0 {
		t.Errorf("a removed message is %+v, want ended unstarted, by alice", record)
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
	store, err := instance.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := newAnnouncer(store)
	defer a.stop()
	index.OnChange(a.note)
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
	if _, err := index.Drop(second.ID, "ada"); err != nil {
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
	}, "")
	if current != "b" || len(shown) != 2 || shown[1].ID != "b" || len(queued) != 2 || queued[0].ID != "d" || queued[1].ID != "c" {
		t.Errorf("current %s, shown %v, queued %v", current, shown, queued)
	}
	if _, queued, current := splitQueued([]turn{of("a", tasks.Passed, 1), of("c", tasks.Queued, 6), of("d", tasks.Queued, 4)}, ""); current != "d" || len(queued) != 1 || queued[0].ID != "c" {
		t.Errorf("with nothing running, current %s and queued %v; want the next the queue takes", current, queued)
	}
}

// Steering in one conversation does not pass a message waiting in another conversation of the same agent.
func TestSteeringDoesNotPassAnotherConversationsMessage(t *testing.T) {
	started := holding(t)
	here := withTokens(t)
	ada := here.as(t, alice)
	where, first := started2(t, here, alice)
	opened := ada.ask(t, "POST", where+"/threads", url.Values{})
	second := opened.Header().Get("Location")
	if !strings.Contains(second, "/threads/") || second == first {
		t.Fatalf("no second thread: %d %q", opened.Code, second)
	}
	ada.ask(t, "POST", first+"/say", url.Values{"said": {"long work in the first"}})
	<-started
	running := ada.conversation(t, first).Latest
	// The second conversation's message waits for the agent, which the first conversation's reply holds.
	ada.ask(t, "POST", second+"/say", url.Values{"said": {"waiting in the second"}})
	waiting := ada.conversation(t, second).Latest
	// A steer in the first conversation.
	ada.ask(t, "POST", first+"/say", url.Values{"said": {"steer in the first"}, "now": {"1"}, "running": {running}})
	turnDone(t, here, running)
	select {
	case path := <-started:
		if !strings.HasSuffix(path, waiting) {
			record, _ := here.index.Get(path[strings.LastIndex(path, "/")+1:])
			t.Errorf("%q ran next, passing the second conversation's message that waited before it", record.Brief)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("nothing ran")
	}
	for _, id := range []string{waiting, ada.conversation(t, first).Latest} {
		ada.ask(t, "POST", "/jobs/"+id+"/stop", url.Values{"back": {first}})
		turnDone(t, here, id)
	}
}

// A message taken back stays taken back when its send is retried with the same Idempotency-Key.
func TestARetriedSendDoesNotBringBackAMessageTakenBack(t *testing.T) {
	started := holding(t)
	here := withTokens(t)
	ada := here.as(t, alice)
	_, thread := started2(t, here, alice)
	device := signInADevice(t, here, alice)
	_, first := here.say("/api"+thread+"/say", device, "long work", "")
	<-started
	_, queued := here.say("/api"+thread+"/say", device, "later", "retry-key-1")
	id := queued["job"].(string)
	if got := ada.ask(t, "POST", thread+"/queued/"+id+"/remove", nil); got.Code != http.StatusSeeOther {
		t.Fatalf("remove answered %d", got.Code)
	}
	_, again := here.say("/api"+thread+"/say", device, "later", "retry-key-1")
	if again["already"] != true {
		t.Errorf("the retry of a send whose message was taken back made a new turn %v: %v", again["job"], again)
	}
	if again["job"] != id || again["state"] != string(tasks.Interrupted) {
		t.Errorf("the retry answered %v, want the message taken back, %s, as it was left", again, id)
	}
	if page := ada.conversation(t, thread); len(page.Queued) != 0 {
		t.Errorf("the message taken back waits again: %v", queuedSaids(page))
	}
	ada.ask(t, "POST", "/jobs/"+first["job"].(string)+"/stop", url.Values{"back": {thread}})
	turnDone(t, here, first["job"].(string))
}

// Sending now a message that no longer waits says why it was not done, and leaves the thread as it was.
func TestSendingNowAMessageNoLongerWaitingSaysSo(t *testing.T) {
	started := holding(t)
	here := withTokens(t)
	ada := here.as(t, alice)
	where, thread := started2(t, here, alice)
	ada.ask(t, "POST", thread+"/say", url.Values{"said": {"long work"}})
	<-started
	ada.ask(t, "POST", thread+"/say", url.Values{"said": {"q waits"}})
	ada.ask(t, "POST", thread+"/say", url.Values{"said": {"m waits"}})
	page := ada.conversation(t, thread)
	running, q, m := page.Latest, page.Queued[0].ID, page.Queued[1].ID
	// m is stopped elsewhere (another tab, the API) while it waits; this page still lists it as waiting.
	ada.ask(t, "POST", "/jobs/"+m+"/stop", url.Values{"back": {thread}})
	turnDone(t, here, m)
	got := ada.ask(t, "POST", thread+"/queued/"+m+"/now", url.Values{"running": {running}})
	if loc := got.Header().Get("Location"); !strings.Contains(loc, "refused") {
		t.Errorf("send now on a message that had ended answered %d to %q, saying nothing", got.Code, loc)
	}
	held, _ := here.server.instances.Thread(where[strings.LastIndex(where, "/")+1:], thread[strings.LastIndex(thread, "/")+1:])
	if want := strings.Join([]string{running, q, m}, ","); strings.Join(held.Turns, ",") != want {
		t.Errorf("the thread was reordered to %v, want %v", held.Turns, want)
	}
	for _, id := range []string{running, q} {
		ada.ask(t, "POST", "/jobs/"+id+"/stop", url.Values{"back": {thread}})
		turnDone(t, here, id)
	}
}

// The owner of a conversation may use it, so may send now or remove a message an admin queued in it.
func TestTheOwnerMayRemoveAMessageAnAdminQueued(t *testing.T) {
	started := holding(t)
	here := withTokens(t)
	ada := here.as(t, alice)
	_, thread := started2(t, here, alice)
	ada.ask(t, "POST", thread+"/say", url.Values{"said": {"long work"}})
	<-started
	here.signIn(t)
	if got := here.ask(t, "POST", thread+"/say", url.Values{"said": {"an admin's message"}}); got.Code != http.StatusSeeOther {
		t.Fatalf("admin say answered %d", got.Code)
	}
	page := ada.conversation(t, thread)
	if len(page.Queued) != 1 {
		t.Fatalf("queued %v", queuedSaids(page))
	}
	running, theirs := page.Latest, page.Queued[0].ID
	got := ada.ask(t, "POST", thread+"/queued/"+theirs+"/remove", nil)
	if got.Code != http.StatusSeeOther {
		t.Errorf("the owner removing an admin's message in their own conversation answered %d", got.Code)
	}
	for _, id := range []string{running, theirs} {
		here.ask(t, "POST", "/jobs/"+id+"/stop", url.Values{"back": {thread}})
		turnDone(t, here, id)
	}
}

// Steering while a reply runs that the person may not stop says so.
func TestSteeringOverAReplyThePersonMayNotStopSaysSo(t *testing.T) {
	started := holding(t)
	here := withTokens(t)
	ada := here.as(t, alice)
	_, thread := started2(t, here, alice)
	here.signIn(t)
	here.ask(t, "POST", thread+"/say", url.Values{"said": {"admin's long work"}})
	<-started
	running := ada.conversation(t, thread).Latest
	got := ada.ask(t, "POST", thread+"/say", url.Values{"said": {"steer"}, "now": {"1"}, "running": {running}})
	where, _ := url.QueryUnescape(got.Header().Get("Location"))
	record, _ := here.index.Get(running)
	if record.State == tasks.Running && record.StoppedBy == "" && !strings.Contains(where, "refused") {
		t.Errorf("the steer stopped nothing and said nothing: went to %q", where)
	}
	page := ada.conversation(t, thread)
	for _, id := range append([]string{running}, func() (ids []string) {
		for _, q := range page.Queued {
			ids = append(ids, q.ID)
		}
		if page.Latest != running {
			ids = append(ids, page.Latest)
		}
		return
	}()...) {
		here.ask(t, "POST", "/jobs/"+id+"/stop", url.Values{"back": {thread}})
		turnDone(t, here, id)
	}
}

// A steer in a conversation whose current turn waits for another conversation of the same agent stops nothing, runs nothing
// now, and should say so.
func TestSteeringWithNothingReplyingSaysSo(t *testing.T) {
	started := holding(t)
	here := withTokens(t)
	ada := here.as(t, alice)
	where, first := started2(t, here, alice)
	second := ada.ask(t, "POST", where+"/threads", url.Values{}).Header().Get("Location")
	ada.ask(t, "POST", first+"/say", url.Values{"said": {"long work in the first"}})
	<-started
	running := ada.conversation(t, first).Latest
	ada.ask(t, "POST", second+"/say", url.Values{"said": {"q in the second"}})
	page := ada.conversation(t, second)
	if !page.Waiting {
		t.Fatalf("the second conversation does not show a reply being written")
	}
	q := page.Latest
	got := ada.ask(t, "POST", second+"/say", url.Values{"said": {"steer in the second"}, "now": {"1"}, "running": {q}})
	where2, _ := url.QueryUnescape(got.Header().Get("Location"))
	after := ada.conversation(t, second)
	t.Logf("went to %q; latest now %s (was %s); waiting %q", where2, after.Latest, q, queuedSaids(after))
	if !strings.Contains(where2, "refused") {
		t.Errorf("steer ran nothing now and said nothing")
	}
	for _, id := range []string{running, after.Latest, q} {
		ada.ask(t, "POST", "/jobs/"+id+"/stop", url.Values{"back": {first}})
		turnDone(t, here, id)
	}
}

// The page showed q1 waiting; since then q2 of the same conversation was sent now from another tab and started. A steer naming
// q1 stops nothing, and says another reply started rather than that nothing replies.
func TestSteeringAfterAnotherReplyStartedSaysSo(t *testing.T) {
	started := holding(t)
	here := withTokens(t)
	ada := here.as(t, alice)
	where, first := started2(t, here, alice)
	second := ada.ask(t, "POST", where+"/threads", url.Values{}).Header().Get("Location")
	ada.ask(t, "POST", first+"/say", url.Values{"said": {"long work in the first"}})
	<-started
	running := ada.conversation(t, first).Latest
	ada.ask(t, "POST", second+"/say", url.Values{"said": {"q1"}})
	q1 := ada.conversation(t, second).Latest
	ada.ask(t, "POST", second+"/say", url.Values{"said": {"q2"}})
	page := ada.conversation(t, second)
	if len(page.Queued) != 1 {
		t.Fatalf("queued %v", queuedSaids(page))
	}
	q2 := page.Queued[0].ID
	ada.ask(t, "POST", second+"/queued/"+q2+"/now", url.Values{"running": {""}})
	stop := ada.ask(t, "POST", "/jobs/"+running+"/stop", url.Values{"back": {first}})
	rr, _ := here.index.Get(running)
	t.Logf("stop answered %d %q; running %s is %v; q1 %s q2 %s", stop.Code, stop.Header().Get("Location"), running, rr.State, q1, q2)
	turnDone(t, here, running)
	waitUntil(t, "a turn of the second to start", func() bool {
		r1, _ := here.index.Get(q1)
		r2, _ := here.index.Get(q2)
		t.Logf("q1 %v q2 %v", r1.State, r2.State)
		return r1.State == tasks.Running || r2.State == tasks.Running
	})
	if r, _ := here.index.Get(q2); r.State != tasks.Running {
		t.Fatalf("q2 is %v", r.State)
	}
	if r, _ := here.index.Get(q1); r.State != tasks.Queued {
		t.Fatalf("q1 is %v", r.State)
	}
	got := ada.ask(t, "POST", second+"/say", url.Values{"said": {"steer"}, "now": {"1"}, "running": {q1}})
	went, _ := url.QueryUnescape(got.Header().Get("Location"))
	t.Logf("went to %q", went)
	after := ada.conversation(t, second)
	if strings.Contains(went, "nothing is replying here yet") {
		t.Errorf("said nothing replies while %s runs in this conversation", q2)
	}
	ids := []string{q2, q1, after.Latest}
	for _, q := range after.Queued {
		ids = append(ids, q.ID)
	}
	for _, id := range ids {
		ada.ask(t, "POST", "/jobs/"+id+"/stop", url.Values{"back": {second}})
	}
	for _, id := range ids {
		turnDone(t, here, id)
	}
}

// The page showed t1 running with q1 waiting. Since then t1 ended and q1 started. A steer naming t1 stops nothing and the
// message waits behind q1; the person should be told, as when the shown turn was still waiting.
func TestSteeringAfterTheShownReplyEndedSaysAnotherStarted(t *testing.T) {
	started := holding(t)
	here := withTokens(t)
	ada := here.as(t, alice)
	_, thread := started2(t, here, alice)
	ada.ask(t, "POST", thread+"/say", url.Values{"said": {"t1"}})
	<-started
	t1 := ada.conversation(t, thread).Latest
	ada.ask(t, "POST", thread+"/say", url.Values{"said": {"q1"}})
	page := ada.conversation(t, thread)
	q1 := page.Queued[0].ID
	ada.ask(t, "POST", "/jobs/"+t1+"/stop", url.Values{"back": {thread}})
	turnDone(t, here, t1)
	<-started
	got := ada.ask(t, "POST", thread+"/say", url.Values{"said": {"steer"}, "now": {"1"}, "running": {t1}})
	went, _ := url.QueryUnescape(got.Header().Get("Location"))
	r, _ := here.index.Get(q1)
	after := ada.conversation(t, thread)
	if r.State != tasks.Running || !strings.Contains(went, "another reply started") {
		t.Errorf("went to %q with q1 %v; want q1 running and the person told another reply started", went, r.State)
	}
	ids := []string{q1}
	for _, q := range after.Queued {
		ids = append(ids, q.ID)
	}
	for _, id := range ids {
		ada.ask(t, "POST", "/jobs/"+id+"/stop", url.Values{"back": {thread}})
	}
	for _, id := range ids {
		turnDone(t, here, id)
	}
}

// The first conversation's page showed t1 being written. Since then t1 ended and the agent took up q1 of the second
// conversation. A steer naming t1 stops nothing, and says the reply the person saw is no longer being written.
func TestSteeringAfterTheAgentMovedToAnotherConversationSaysSo(t *testing.T) {
	started := holding(t)
	here := withTokens(t)
	ada := here.as(t, alice)
	where, first := started2(t, here, alice)
	second := ada.ask(t, "POST", where+"/threads", url.Values{}).Header().Get("Location")
	ada.ask(t, "POST", first+"/say", url.Values{"said": {"t1"}})
	<-started
	t1 := ada.conversation(t, first).Latest
	ada.ask(t, "POST", second+"/say", url.Values{"said": {"q1"}})
	q1 := ada.conversation(t, second).Latest
	ada.ask(t, "POST", "/jobs/"+t1+"/stop", url.Values{"back": {first}})
	turnDone(t, here, t1)
	<-started
	got := ada.ask(t, "POST", first+"/say", url.Values{"said": {"steer"}, "now": {"1"}, "running": {t1}})
	went, _ := url.QueryUnescape(got.Header().Get("Location"))
	steer := ada.conversation(t, first).Latest
	if r, _ := here.index.Get(q1); r.State != tasks.Running || !strings.Contains(went, "no longer being written") {
		t.Errorf("went to %q with q1 %v; want q1 running and the person told their reply is no longer written", went, r.State)
	}
	stopAll(t, here, ada, first, q1, steer)
}

// One agent writes one reply at a time across its conversations, so a steer promises only that the message is next in its
// own conversation: a message of another conversation may be taken before it.
func TestSteeringPromisesOnlyTheNextPlaceInTheConversation(t *testing.T) {
	started := holding(t)
	here := withTokens(t)
	ada := here.as(t, alice)
	where, first := started2(t, here, alice)
	second := ada.ask(t, "POST", where+"/threads", url.Values{}).Header().Get("Location")
	ada.ask(t, "POST", first+"/say", url.Values{"said": {"t1"}})
	<-started
	t1 := ada.conversation(t, first).Latest
	ada.ask(t, "POST", first+"/say", url.Values{"said": {"t2"}})
	t2 := ada.conversation(t, first).Queued[0].ID
	ada.ask(t, "POST", second+"/say", url.Values{"said": {"q1"}})
	q1 := ada.conversation(t, second).Latest
	ada.ask(t, "POST", "/jobs/"+t1+"/stop", url.Values{"back": {first}})
	turnDone(t, here, t1)
	<-started
	got := ada.ask(t, "POST", first+"/say", url.Values{"said": {"steer"}, "now": {"1"}, "running": {t1}})
	went, _ := url.QueryUnescape(got.Header().Get("Location"))
	if !strings.Contains(went, "another reply started") || !strings.Contains(went, "next in this conversation") {
		t.Errorf("went to %q; want another reply started, and the message next in this conversation", went)
	}
	steer := ada.conversation(t, first).Queued[0].ID
	stopAll(t, here, ada, first, t2, q1, steer)
}

// The second conversation's page showed q1 waiting for the agent, so its Steer said nothing would be stopped, and the page
// sent that it saw no reply. q1 started since. The steer leaves q1 running and says another reply started.
func TestSteeringWhenThePageSawNoReplyStopsNone(t *testing.T) {
	started := holding(t)
	here := withTokens(t)
	ada := here.as(t, alice)
	where, first := started2(t, here, alice)
	second := ada.ask(t, "POST", where+"/threads", url.Values{}).Header().Get("Location")
	ada.ask(t, "POST", first+"/say", url.Values{"said": {"t1"}})
	<-started
	t1 := ada.conversation(t, first).Latest
	ada.ask(t, "POST", second+"/say", url.Values{"said": {"q1"}})
	q1 := ada.conversation(t, second).Latest
	ada.ask(t, "POST", "/jobs/"+t1+"/stop", url.Values{"back": {first}})
	turnDone(t, here, t1)
	<-started
	got := ada.ask(t, "POST", second+"/say", url.Values{"said": {"steer"}, "now": {"1"}, "running": {""}})
	went, _ := url.QueryUnescape(got.Header().Get("Location"))
	steer := ada.conversation(t, second).Queued[0].ID
	if r, _ := here.index.Get(q1); r.State != tasks.Running || r.StoppedBy != "" || !strings.Contains(went, "a reply started here") {
		t.Errorf("went to %q with q1 %v stopped by %q; want q1 left running and the person told", went, r.State, r.StoppedBy)
	}
	stopAll(t, here, ada, second, q1, steer)
}

// stopAll stops turns that hold the agent, and waits for each to end.
func stopAll(t *testing.T, here *tokened, as *site, back string, ids ...string) {
	t.Helper()
	for _, id := range ids {
		as.ask(t, "POST", "/jobs/"+id+"/stop", url.Values{"back": {back}})
	}
	for _, id := range ids {
		turnDone(t, here, id)
	}
}

// The person saw t1 running and steered; t1 is stopped, but q1 of the second conversation runs before the steered message,
// and the steered message's waiting line says the agent is replying in another conversation.
func TestAMessageWaitingBehindAnotherConversationSaysSo(t *testing.T) {
	started := holding(t)
	here := withTokens(t)
	ada := here.as(t, alice)
	where, first := started2(t, here, alice)
	second := ada.ask(t, "POST", where+"/threads", url.Values{}).Header().Get("Location")
	ada.ask(t, "POST", first+"/say", url.Values{"said": {"t1"}})
	<-started
	t1 := ada.conversation(t, first).Latest
	ada.ask(t, "POST", second+"/say", url.Values{"said": {"q1"}})
	q1 := ada.conversation(t, second).Latest
	ada.ask(t, "POST", first+"/say", url.Values{"said": {"steer"}, "now": {"1"}, "running": {t1}})
	turnDone(t, here, t1)
	var next string
	select {
	case path := <-started:
		next = path[strings.LastIndex(path, "/")+1:]
	case <-time.After(10 * time.Second):
		t.Fatal("nothing ran")
	}
	page := ada.conversation(t, first)
	steer := page.Latest
	if next != q1 || !strings.Contains(page.Holding, "another conversation") {
		t.Errorf("%s ran next and the steered message says %q; want q1 next, and the wait named", next, page.Holding)
	}
	stopAll(t, here, ada, first, q1, steer)
}

// The page showed t1 running and q waiting. t1 ended and q started; the person presses send now on q.
func TestSendingNowAMessageThatJustStartedIsDone(t *testing.T) {
	started := holding(t)
	here := withTokens(t)
	ada := here.as(t, alice)
	_, thread := started2(t, here, alice)
	ada.ask(t, "POST", thread+"/say", url.Values{"said": {"t1"}})
	<-started
	ada.ask(t, "POST", thread+"/say", url.Values{"said": {"q"}})
	page := ada.conversation(t, thread)
	t1, q := page.Latest, page.Queued[0].ID
	ada.ask(t, "POST", "/jobs/"+t1+"/stop", url.Values{"back": {thread}})
	turnDone(t, here, t1)
	<-started
	got := ada.ask(t, "POST", thread+"/queued/"+q+"/now", url.Values{"running": {t1}})
	went, _ := url.QueryUnescape(got.Header().Get("Location"))
	if strings.Contains(went, "refused") {
		t.Errorf("send now of a message that is now running was answered as refused: %q", went)
	}
	stopAll(t, here, ada, thread, q)
}

// t1 runs in the first conversation, qa waits there, qb waits in the second, and the person steers in the first. Ahead gives
// the steered message qa's place, before qb, so it runs next and nobody goes first.
func TestSteeringPastTheConversationsOwnQueueRunsNext(t *testing.T) {
	started := holding(t)
	here := withTokens(t)
	ada := here.as(t, alice)
	where, first := started2(t, here, alice)
	second := ada.ask(t, "POST", where+"/threads", url.Values{}).Header().Get("Location")
	ada.ask(t, "POST", first+"/say", url.Values{"said": {"t1"}})
	<-started
	t1 := ada.conversation(t, first).Latest
	ada.ask(t, "POST", first+"/say", url.Values{"said": {"qa"}})
	qa := ada.conversation(t, first).Queued[0].ID
	ada.ask(t, "POST", second+"/say", url.Values{"said": {"qb"}})
	qb := ada.conversation(t, second).Latest
	ada.ask(t, "POST", first+"/say", url.Values{"said": {"steer"}, "now": {"1"}, "running": {t1}})
	turnDone(t, here, t1)
	var next string
	select {
	case path := <-started:
		next = path[strings.LastIndex(path, "/")+1:]
	case <-time.After(10 * time.Second):
		t.Fatal("nothing ran")
	}
	steer := next
	if strings.Contains(next, "-qa") || strings.Contains(next, "-qb") {
		t.Errorf("%s ran next (qa %s, qb %s); want the steered message next", next, qa, qb)
	}
	stopAll(t, here, ada, first, steer, qa, qb)
}

// A task given to the instance runs in no conversation. A message waiting behind it says the agent is finishing a task.
func TestAMessageBehindATaskIsNotToldOfAnotherConversation(t *testing.T) {
	started := holding(t)
	here := withTokens(t)
	ada := here.as(t, alice)
	where, first := started2(t, here, alice)
	ada.ask(t, "POST", where+"/tasks", url.Values{"brief": {"count the files"}, "gate": {"true"}})
	<-started
	ada.ask(t, "POST", first+"/say", url.Values{"said": {"then this"}})
	page := ada.conversation(t, first)
	if !strings.HasPrefix(page.Holding, "Waiting for this agent to finish a task.") {
		t.Errorf("behind a task, the message says %q", page.Holding)
	}
	var task string
	for _, record := range here.index.Unfinished(mustGet(t, here, page.Latest).Lane()) {
		if record.State == tasks.Running {
			task = record.ID
		}
	}
	stopAll(t, here, ada, first, task, page.Latest)
}

// A task waiting behind a conversation's reply is in no conversation itself: it waits for a reply in a conversation.
func TestATaskBehindAConversationIsNotToldOfAnotherConversation(t *testing.T) {
	started := holding(t)
	here := withTokens(t)
	ada := here.as(t, alice)
	where, first := started2(t, here, alice)
	ada.ask(t, "POST", first+"/say", url.Values{"said": {"a long reply"}})
	<-started
	reply := ada.conversation(t, first).Latest
	ada.ask(t, "POST", where+"/tasks", url.Values{"brief": {"count the files"}, "gate": {"true"}})
	var task string
	for _, record := range here.index.Unfinished(mustGet(t, here, reply).Lane()) {
		if record.State == tasks.Queued {
			task = record.ID
		}
	}
	if task == "" {
		t.Fatal("the task is not waiting behind the reply")
	}
	if words := here.server.waiting(task); !strings.HasPrefix(words, "Waiting for this agent to finish a reply in a conversation.") {
		t.Errorf("the task waiting behind a reply says %q", words)
	}
	stopAll(t, here, ada, first, reply, task)
}

func mustGet(t *testing.T, here *tokened, id string) tasks.Record {
	t.Helper()
	record, found := here.index.Get(id)
	if !found {
		t.Fatalf("no task %s", id)
	}
	return record
}

package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/roomlive"
	"github.com/getlatentic/gusto/internal/roomlive/livetest"
	"github.com/getlatentic/gusto/internal/tasks"
)

// replyFrom reads a socket's live channel until a reply frame passes the test, or fails.
func replyFrom(t *testing.T, c *livetest.Client, what string, ok func(replyFrame) bool) replyFrame {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		p, more := c.Next(time.Until(deadline))
		if !more {
			t.Fatalf("no reply frame came that %s", what)
		}
		var frame replyFrame
		if strings.HasPrefix(p.Channel, "live:") && json.Unmarshal(p.Data, &frame) == nil && frame.Type == roomlive.FrameReply && ok(frame) {
			return frame
		}
	}
}

// wrote gives a running turn what it said so far, and the steps it took with how much it had said when each ran.
func wrote(t *testing.T, site *site, id, said string, steps map[int64]string) {
	t.Helper()
	record, _ := site.index.Get(id)
	dir := record.Dir(site.index.Root())
	if err := os.MkdirAll(dir.Out(), 0o755); err != nil {
		t.Fatal(err)
	}
	var lines strings.Builder
	for at := int64(0); at <= int64(len(said)); at++ {
		if path, found := steps[at]; found {
			line, _ := json.Marshal(map[string]any{"tool": "read", "input": map[string]string{"path": path}, "at": at})
			lines.Write(append(line, '\n'))
		}
	}
	if err := os.WriteFile(dir.OutFile("commands.jsonl"), []byte(lines.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir.OutFile("transcript.log"), []byte(said), 0o644); err != nil {
		t.Fatal(err)
	}
}

// liveConversation is a one-agent conversation with the live layer on, served over a real listener, and the socket of the person
// who started it, following its live channel.
func liveConversation(t *testing.T) (*site, string, *livetest.Client) {
	t.Helper()
	site := open(t)
	site.signIn(t)
	where := startedThread(t, site)
	if err := site.server.UseLive(roomlive.Options{}); err != nil {
		t.Fatal(err)
	}
	site.handler = site.server.Handler()
	served := httptest.NewServer(site.handler)
	t.Cleanup(func() {
		served.CloseClientConnections()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = site.server.CloseLive(ctx)
		served.Close()
	})
	id := strings.TrimPrefix(where[:strings.Index(where, "/threads/")], "/instances/")
	header := http.Header{"Cookie": {site.cookie.Name + "=" + site.cookie.Value}}
	c, status, err := livetest.Connect(t, served.URL, "/live?room="+id, header, false)
	if err != nil {
		t.Fatalf("the conversation's socket: %v (%d)", err, status)
	}
	t.Cleanup(c.Close)
	if got := c.Subscribe(roomlive.LiveChannel(id), nil); got.Err != nil {
		t.Fatalf("following the conversation: %s", got.Err.Message)
	}
	return site, where, c
}

func TestAOneAgentConversationsReplyComesOverTheSocketAsItIsWritten(t *testing.T) {
	work := newGatedWork()
	withWorkers(t, 1, work)
	site, where, c := liveConversation(t)
	if page := site.conversation(t, where); page.Live == nil || page.Stream != nil {
		t.Fatalf("a conversation that is not a room has its live channel and no stream: %+v %+v", page.Live, page.Stream)
	}
	site.ask(t, "POST", where+"/say", url.Values{"said": {"make a page"}})
	work.waitEntered(t, 1)
	turn := runningIn(site)[0].ID

	wrote(t, site, turn, "Looking first.", map[int64]string{14: "brief.md"})
	first := replyFrom(t, c, "has the first step", func(f replyFrame) bool { return f.Turn == turn && f.Steps == 1 })
	if first.Timeline == nil || first.Timeline.From != 0 || first.Timeline.Count != 2 || first.What != "Read" || first.Detail != "brief.md" {
		t.Fatalf("the first telling is the whole timeline: %+v %+v", first, first.Timeline)
	}

	wrote(t, site, turn, "Looking first. Now writing", map[int64]string{14: "brief.md"})
	next := replyFrom(t, c, "carries the new words", func(f replyFrame) bool { return f.Timeline != nil && f.Timeline.Count == 3 })
	if next.Timeline.From != 2 || len(next.Timeline.Items) != 1 || next.Timeline.Items[0].Text != "Now writing" {
		t.Fatalf("only what changed is told: %+v", next.Timeline)
	}

	work.release()
	if ended := replyFrom(t, c, "says it ended", func(f replyFrame) bool { return f.Done }); ended.Turn != turn {
		t.Fatalf("the end was told of %s, not %s", ended.Turn, turn)
	}
}

func TestARoomIsToldEachRunningReplysStepAndNotItsWholeTimeline(t *testing.T) {
	work := newGatedWork()
	withWorkers(t, 1, work)
	l := newLiveRoom(t, &roomWork{}, [2]string{"Scout", "fixture"})
	ben := l.socket(bob)
	l.site.as(t, alice).ask(t, "POST", l.thread+"/say", url.Values{"said": {"@Scout go"}})
	work.waitEntered(t, 1)
	turn := runningIn(l.site)[0].ID
	aStep(t, l.site, turn, "brief.md", "notes.md")

	got := replyFrom(t, ben, "has both steps", func(f replyFrame) bool { return f.Turn == turn && f.Steps == 2 })
	if got.What != "Read" || got.Detail != "notes.md" || got.Thread != l.threadID() || got.Timeline != nil {
		t.Fatalf("a room's reply frame: %+v", got)
	}
	work.release()
	replyFrom(t, ben, "says it ended", func(f replyFrame) bool { return f.Turn == turn && f.Done })
}

func TestSomebodyWhoStartsFollowingIsToldEverythingAgain(t *testing.T) {
	work := newGatedWork()
	withWorkers(t, 1, work)
	l := newLiveRoom(t, &roomWork{}, [2]string{"Scout", "fixture"})
	ada := l.socket(alice)
	l.site.as(t, alice).ask(t, "POST", l.thread+"/say", url.Values{"said": {"@Scout go"}})
	work.waitEntered(t, 1)
	turn := runningIn(l.site)[0].ID
	aStep(t, l.site, turn, "brief.md")
	replyFrom(t, ada, "has the step", func(f replyFrame) bool { return f.Steps == 1 })

	// Nothing moved on, and yet bob, who joins now, is told where the reply is.
	ben := l.socket(bob)
	if got := replyFrom(t, ben, "is the step again", func(f replyFrame) bool { return f.Turn == turn }); got.Steps != 1 {
		t.Fatalf("bob was told %+v", got)
	}
	work.release()
}

func TestAConversationsLiveChannelIsOnlyForWhoMayOpenIt(t *testing.T) {
	_, where, _ := liveConversation(t)
	id := strings.TrimPrefix(where[:strings.Index(where, "/threads/")], "/instances/")
	l := newLiveRoom(t, &roomWork{})
	carol := "carol@example.com"
	c, _, err := livetest.Connect(t, l.http.URL, "/live", l.header(carol), false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if got := c.Subscribe(roomlive.LiveChannel(id), nil); got.Err == nil {
		t.Fatal("somebody else followed a conversation they cannot open")
	}
	if got := c.Subscribe(roomlive.LiveChannel(l.id), nil); got.Err == nil {
		t.Fatal("carol followed a room she is not in")
	}
}

func TestATimelineIsToldFromWhereItChanged(t *testing.T) {
	said := func(text string) liveItem { return liveItem{Kind: "said", Text: text} }
	step := func(what string) liveItem { return liveItem{Kind: "step", What: what} }
	before := toldReply{items: []liveItem{said("a"), step("Read")}, skip: 0}
	for name, tc := range map[string]struct {
		now  liveTurn
		from int
	}{
		"words added":      {liveTurn{Items: []liveItem{said("a"), step("Read"), said("b")}}, 2},
		"last words grown": {liveTurn{Items: []liveItem{said("ab")}}, 0},
		"nothing new":      {liveTurn{Items: []liveItem{said("a"), step("Read")}}, 2},
		"start left out":   {liveTurn{Items: []liveItem{said("a"), step("Read"), said("b")}, Skip: 9, Cut: true}, 0},
	} {
		change := changeOf(before, tc.now)
		if change.From != tc.from || change.Count != len(tc.now.Items) || len(change.Items) != len(tc.now.Items)-tc.from {
			t.Errorf("%s: told %+v", name, change)
		}
	}
}

func TestARepliesPulseForgetsWhatEnded(t *testing.T) {
	p := newReplyPulse(nil, nil, time.Hour)
	p.note(tasks.Record{ID: "t1", Instance: "r", Thread: "1", State: tasks.Running})
	p.note(tasks.Record{ID: "t1", Instance: "r", Thread: "1", State: tasks.Passed})
	open, ended, _ := p.takeChanges()
	if len(open) != 0 || ended["r"]["t1"].thread != "1" {
		t.Fatalf("open %v, ended %v", open, ended)
	}
	if _, again, _ := p.takeChanges(); len(again) != 0 {
		t.Fatalf("an end was told twice: %v", again)
	}
}

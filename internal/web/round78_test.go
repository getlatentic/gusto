package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// A text under the 48 KB length cap must be drawn, as Markdown or as text, in a time a page may take. "-\t" repeated opens a list inside a
// list at each step, and goldmark's cost grows with the square of the depth.
func TestReview78ANestedListUnderTheCapIsDrawnWithinTwoSeconds(t *testing.T) {
	text := strings.Repeat("-\t", (mostMarkdown-4)/2) + "x"
	start := time.Now()
	markdown(text)
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("%d bytes of nested list took %v to draw", len(text), took)
	}
}

// The same cost through the path a reply takes, with a different shape: unclosed emphasis left open at every step.
func TestReview78UnclosedEmphasisUnderTheCapIsDrawnWithinOneSecond(t *testing.T) {
	text := strings.Repeat("*a_", mostMarkdown/3)
	start := time.Now()
	markdown(text)
	if took := time.Since(start); took > time.Second {
		t.Errorf("%d bytes of emphasis marks took %v to draw", len(text), took)
	}
}

// A routine takes the next free id of its agent, so one removed and made again within the minute of its first run has the same id,
// and so the same key for that minute's slot: its first turn is taken for one already made, and its own conversation is left empty.
func TestReview78ARoutineMadeAgainInTheMinuteOfTheOldOnesRunStartsItsOwnTurn(t *testing.T) {
	site := open(t)
	site.signIn(t)
	id, where := aRoutine(t, site, url.Values{"title": {"Morning"}, "prompt": {"what changed?"}, "every": {"6"}})
	first := routinesOf(t, site, id)[0]
	slot := time.Now().Truncate(time.Minute)
	site.server.StartDueRoutines(slot)
	if answer := site.ask(t, "POST", where+"/routines/"+first.ID+"/remove", url.Values{}); answer.Code != http.StatusSeeOther {
		t.Fatalf("the routine was not removed: %d", answer.Code)
	}
	if answer := site.ask(t, "POST", where+"/routines", url.Values{"title": {"Morning"}, "prompt": {"what changed since?"}, "every": {"6"}}); answer.Code != http.StatusSeeOther {
		t.Fatalf("the routine was not made again: %d", answer.Code)
	}
	second := routinesOf(t, site, id)[0]
	if second.ID != first.ID || second.Thread == first.Thread {
		t.Fatalf("the test expects the same id and a new conversation: %+v and %+v", first, second)
	}
	site.server.StartDueRoutines(slot.Add(30 * time.Second))
	thread, _ := site.server.instances.Thread(id, second.Thread)
	if len(thread.Turns) != 1 {
		t.Errorf("the new routine's conversation holds %d turns after its first slot, and its last run is %+v", len(thread.Turns), routinesOf(t, site, id)[0].Last)
	}
}

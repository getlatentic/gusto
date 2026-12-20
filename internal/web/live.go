package web

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/getlatentic/gusto/pkg/task"
)

// liveItem is one thing in a running turn, in the order it happened: words the agent said, or a step it took.
type liveItem struct {
	// Kind is "said" or "step".
	Kind   string `json:"kind"`
	Text   string `json:"text,omitempty"`
	What   string `json:"what,omitempty"`
	Detail string `json:"detail,omitempty"`
	Failed bool   `json:"failed,omitempty"`
	Worked bool   `json:"worked,omitempty"`
}

// liveTurn is what a turn that is running has done so far, for the page to show while it waits: all of it, as it came, with the words
// between the steps where they were said.
type liveTurn struct {
	// Turn is the turn this is, which a page drawn before another took its place reads to know it must look again.
	Turn  string     `json:"turn"`
	Items []liveItem `json:"items"`
	Steps int        `json:"steps"`
	// Cut is whether the start of a very long turn is left out, and Skip how many bytes of what it said were; two timelines with
	// the same Skip begin at the same place, so one can be carried on from the other.
	Cut  bool `json:"cut,omitempty"`
	Skip int  `json:"skip"`
	// Holding is what a turn that has not started waits for.
	Holding string `json:"holding,omitempty"`
}

// liveRead is the most of the transcript a page is given; a turn is not the place to read a megabyte.
const liveRead = 128 * 1024

// turnLive answers what the thread's running turn has done so far.
func (s *Server) turnLive(w http.ResponseWriter, r *http.Request) {
	held, found := s.sharedOr404(w, r)
	if !found {
		return
	}
	thread, found := s.instances.Thread(held.ID, r.PathValue("thread"))
	if !found || len(thread.Turns) == 0 {
		http.NotFound(w, r)
		return
	}
	record, found := s.currentTurn(thread)
	if !found {
		http.NotFound(w, r)
		return
	}
	live := timelineOf(record.Dir(s.index.Root()))
	live.Turn = record.ID
	live.Holding = s.waiting(record.ID)
	w.Header().Set("Cache-Control", "no-store")
	answerJSON(w, http.StatusOK, live)
}

// timelineOf reads what a turn said and ran into one list in the order it happened. A step says how much had been said when it ran;
// a run from before that was kept has no such place, and is given as its steps and then its words.
func timelineOf(dir task.Dir) liveTurn {
	said, cut := transcriptOf(dir)
	ran, steps := ranByCounted(dir)
	live := liveTurn{Items: []liveItem{}, Steps: steps, Cut: leftOut(cut, steps, len(ran)), Skip: cut.dropped}
	placed := true
	for _, each := range ran {
		placed = placed && each.At != nil
	}
	if !placed {
		for _, each := range ran {
			shown := describe(each)
			live.Items = append(live.Items, liveItem{Kind: "step", What: shown.What, Detail: shown.Detail, Failed: shown.Failed, Worked: shown.Worked})
		}
		if text := readable(said); text != "" {
			live.Items = append(live.Items, liveItem{Kind: "said", Text: text})
		}
		return live
	}
	at := 0
	for _, each := range ran {
		end := min(max(int(*each.At)-cut.dropped, at), len(said))
		for end > at && end < len(said) && !utf8.RuneStart(said[end]) {
			end++
		}
		if text := readable(said[at:end]); text != "" {
			live.Items = append(live.Items, liveItem{Kind: "said", Text: text})
		}
		at = end
		shown := describe(each)
		live.Items = append(live.Items, liveItem{Kind: "step", What: shown.What, Detail: shown.Detail, Failed: shown.Failed, Worked: shown.Worked})
	}
	if text := readable(said[at:]); text != "" {
		live.Items = append(live.Items, liveItem{Kind: "said", Text: text})
	}
	return live
}

// readable is the words of a piece of the transcript with stray bytes that are not text left out. They are left out here, not
// from the transcript, since a step's place is a byte count into the transcript as it was written.
func readable(piece string) string {
	return strings.TrimSpace(strings.ToValidUTF8(piece, ""))
}

// leftOut is whether the start of a turn is not shown: some of the transcript, or some of the steps, were dropped.
func leftOut(cut dropped, steps, shown int) bool {
	return cut.dropped > 0 || steps > shown
}

// dropped is how many bytes of the start of the transcript were left out.
type dropped struct{ dropped int }

// transcriptOf is the transcript as far as a page is given it. When it is longer than that its start is left out, at a place where a
// word begins, so that no word is shown cut in two.
func transcriptOf(dir task.Dir) (string, dropped) {
	if !dir.PlainOut("transcript.log") {
		return "", dropped{}
	}
	text, unread, err := dir.ReadOutEnd("transcript.log", liveRead)
	if err != nil {
		return "", dropped{}
	}
	skip := 0
	if unread > 0 {
		for skip < len(text) && text[skip] != ' ' && text[skip] != '\n' {
			skip++
		}
		// Words with no break in them are cut at a character, not left out whole.
		if skip == len(text) {
			skip = 0
			for skip < len(text) && !utf8.RuneStart(text[skip]) {
				skip++
			}
		}
	}
	return string(text[skip:]), dropped{dropped: int(unread) + skip}
}

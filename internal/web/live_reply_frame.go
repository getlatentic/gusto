package web

import (
	"os"
	"slices"
	"time"

	"github.com/getlatentic/gusto/internal/instance"
	"github.com/getlatentic/gusto/internal/roomlive"
	"github.com/getlatentic/gusto/internal/tasks"
	"github.com/getlatentic/gusto/pkg/task"
)

// What a reply still being written has done, as it goes out on a conversation's live channel. A room's page shows each running
// reply as one line, the step it is on, so a room is told that alone. A conversation with one agent shows everything its reply
// has said and done, so it is told that too, as the part of the list that changed since it was last told.

// replyFrame is one reply's news on the live channel.
type replyFrame struct {
	V      int    `json:"v"`
	Type   string `json:"type"`
	Room   string `json:"room"`
	Thread string `json:"thread"`
	Turn   string `json:"turn"`
	// Done says the reply has finished, and nothing more will be told of it.
	Done bool `json:"done,omitempty"`
	// Holding is what a reply that has not started waits for.
	Holding string `json:"holding,omitempty"`
	// What and Detail are the step the reply is on, and Steps how many it has taken.
	What   string `json:"what,omitempty"`
	Detail string `json:"detail,omitempty"`
	Steps  int    `json:"steps"`
	// Timeline is what it has said and done, for a conversation that is not a room.
	Timeline *timelineChange `json:"timeline,omitempty"`
}

// timelineChange is the end of a reply's list of what it said and did, from the first item that changed: a page keeps its own
// first From items and puts Items after them, which leaves it with Count items. A page with fewer than From items, or whose list
// began at another Skip, has missed something and starts again from the next change with From zero.
type timelineChange struct {
	From  int        `json:"from"`
	Items []liveItem `json:"items"`
	Count int        `json:"count"`
	Skip  int        `json:"skip"`
	Cut   bool       `json:"cut,omitempty"`
}

// replyLook is what says, without reading them, whether a reply's files moved on: how long its transcript and its record of
// steps are, whether it runs, and what it waits for.
type replyLook struct {
	said, ran int64
	state     tasks.State
	holding   string
}

// replyLookOf is how a reply's files and state look now.
func replyLookOf(dir task.Dir, record tasks.Record, holding string) replyLook {
	return replyLook{said: sizeOf(dir.OutFile("transcript.log")), ran: sizeOf(dir.OutFile("commands.jsonl")), state: record.State, holding: holding}
}

func sizeOf(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return -1
	}
	return info.Size()
}

// toldReply is what the people following were last told of a reply, which the next change is told against.
type toldReply struct {
	look  replyLook
	at    time.Time
	items []liveItem
	skip  int
	// cut says the reply is long enough that the start of what it said is left out, which moves its whole list each time it says
	// more; such a reply is told less often.
	cut bool
}

// replyNews is what to publish of a reply that moved on, and what will have been told once it is. A reply that has not started
// says only what it waits for.
func replyNews(held instance.Instance, record tasks.Record, dir task.Dir, look replyLook, before toldReply) (replyFrame, toldReply) {
	frame := replyFrame{
		V: roomlive.Version, Type: roomlive.FrameReply, Room: held.ID, Thread: record.Thread, Turn: record.ID, Holding: look.holding,
	}
	told := toldReply{look: look}
	if record.State != tasks.Running {
		return frame, told
	}
	if held.Room {
		frame.What, frame.Detail, frame.Steps = latestStep(ranBy(dir))
		return frame, told
	}
	live := timelineOf(dir)
	frame.Steps = live.Steps
	frame.What, frame.Detail = lastStepOf(live.Items)
	frame.Timeline = changeOf(before, live)
	told.items, told.skip, told.cut = live.Items, live.Skip, live.Cut
	return frame, told
}

// latestStep is the step a reply took last, in words, and how many it has taken.
func latestStep(ran []ran) (what, detail string, steps int) {
	if len(ran) == 0 {
		return "", "", 0
	}
	shown := describe(ran[len(ran)-1])
	return shown.What, shown.Detail, len(ran)
}

// lastStepOf is the last step in a timeline, in words.
func lastStepOf(items []liveItem) (what, detail string) {
	for _, item := range slices.Backward(items) {
		if item.Kind == "step" {
			return item.What, item.Detail
		}
	}
	return "", ""
}

// changeOf is the part of a timeline that is not what was told before. A timeline only grows at its end, its last words going on
// until a step follows them, except when the start of a long one is left out, which moves every item; then it is told whole.
func changeOf(before toldReply, now liveTurn) *timelineChange {
	from := 0
	if before.skip == now.Skip {
		from = sharedPrefix(before.items, now.Items)
	}
	return &timelineChange{From: from, Items: now.Items[from:], Count: len(now.Items), Skip: now.Skip, Cut: now.Cut}
}

// sharedPrefix is how many items two timelines begin with alike.
func sharedPrefix(a, b []liveItem) int {
	most := min(len(a), len(b))
	for at := range most {
		if a[at] != b[at] {
			return at
		}
	}
	return most
}

package web

import (
	"encoding/json"
	"log/slog"
	"maps"
	"sync"
	"time"

	"github.com/getlatentic/gusto/internal/roomlive"
	"github.com/getlatentic/gusto/internal/tasks"
)

// A reply being written is told to the people following its conversation from here, once for all of them, instead of each page
// asking for it every second or two. The index says which replies are open; every replyEvery the pulse looks at the open replies
// of the conversations somebody follows, reads those whose files moved on, and publishes what changed. When a reply ends, that is
// told once. Somebody who starts following a conversation is told everything again, so that a page needs no snapshot of its own.

// replyEvery is how often the open replies are looked at: under a second, so a step shows about as it happens.
const replyEvery = 750 * time.Millisecond

// longEvery is how often a reply so long that its whole list moves each time is told, since each telling is the whole of it.
const longEvery = 3 * time.Second

// replyChannel is what the pulse needs of the live layer: who follows what, and a way to tell them.
type replyChannel interface {
	Watched() []string
	Publish(room string, data []byte) error
}

// openReply is a reply that has not finished, by the conversation it is in.
type openReply struct{ thread string }

type replyPulse struct {
	s       *Server
	channel replyChannel
	every   time.Duration

	mu    sync.Mutex
	quit  bool
	open  map[string]map[string]openReply
	ended map[string]map[string]openReply
	fresh map[string]bool

	// told is what each followed conversation's people were last told of each reply. Only run touches it.
	told map[string]map[string]toldReply

	quitting chan struct{}
	finished chan struct{}
}

func newReplyPulse(s *Server, channel replyChannel, every time.Duration) *replyPulse {
	return &replyPulse{
		s: s, channel: channel, every: every,
		open: map[string]map[string]openReply{}, ended: map[string]map[string]openReply{}, fresh: map[string]bool{},
		told: map[string]map[string]toldReply{}, quitting: make(chan struct{}), finished: make(chan struct{}),
	}
}

// note keeps track of which replies are open. It is called with the index's lock held, so it only notes the change.
func (p *replyPulse) note(record tasks.Record) {
	if record.Instance == "" || record.Thread == "" {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.quit {
		return
	}
	reply := openReply{thread: record.Thread}
	if !record.State.Done() {
		putReply(p.open, record.Instance, record.ID, reply)
		return
	}
	if _, was := p.open[record.Instance][record.ID]; was {
		takeReply(p.open, record.Instance, record.ID)
		putReply(p.ended, record.Instance, record.ID, reply)
	}
}

// forget stops looking at a reply that is gone, or ended without the index saying so here.
func (p *replyPulse) forget(room, turn string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	takeReply(p.open, room, turn)
}

// again tells everything again, at the next look, to the people following a conversation, because somebody joined them.
func (p *replyPulse) again(room string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fresh[room] = true
}

func (p *replyPulse) run() {
	defer close(p.finished)
	ticker := time.NewTicker(p.every)
	defer ticker.Stop()
	for {
		select {
		case <-p.quitting:
			return
		case <-ticker.C:
			p.look(time.Now())
		}
	}
}

func (p *replyPulse) stop() {
	p.mu.Lock()
	p.quit = true
	p.mu.Unlock()
	select {
	case <-p.quitting:
	default:
		close(p.quitting)
	}
	<-p.finished
}

// look tells the people following each conversation what changed in its replies since they were last told.
func (p *replyPulse) look(now time.Time) {
	watched := map[string]bool{}
	for _, room := range p.channel.Watched() {
		watched[room] = true
	}
	open, ended, fresh := p.takeChanges()
	for room := range p.told {
		if !watched[room] || fresh[room] {
			delete(p.told, room)
		}
	}
	for room := range watched {
		for turn, reply := range ended[room] {
			p.tellEnded(room, turn, reply)
		}
		for turn := range open[room] {
			p.tellOpen(room, turn, now)
		}
	}
}

// takeChanges is the replies open now, those that ended since the last look, and the conversations somebody joined.
func (p *replyPulse) takeChanges() (open, ended map[string]map[string]openReply, fresh map[string]bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	open = make(map[string]map[string]openReply, len(p.open))
	for room, replies := range p.open {
		open[room] = maps.Clone(replies)
	}
	ended, fresh = p.ended, p.fresh
	p.ended, p.fresh = map[string]map[string]openReply{}, map[string]bool{}
	return open, ended, fresh
}

// tellOpen publishes what an open reply did since it was last told, when its files say it did anything.
func (p *replyPulse) tellOpen(room, turn string, now time.Time) {
	held, found := p.s.instances.Get(room)
	record, known := p.s.index.Get(turn)
	if !found || !known || record.State.Done() {
		p.forget(room, turn)
		return
	}
	before, toldBefore := p.told[room][turn]
	if toldBefore && before.cut && now.Sub(before.at) < longEvery {
		return
	}
	dir := record.Dir(p.s.index.Root())
	look := replyLookOf(dir, record, p.s.waiting(record.ID))
	if toldBefore && look == before.look {
		return
	}
	frame, told := replyNews(held, record, dir, look, before)
	told.at = now
	if p.publish(room, frame) {
		putReply(p.told, room, turn, told)
	}
}

// tellEnded says once that a reply finished, to a conversation that was told of it or follows it.
func (p *replyPulse) tellEnded(room, turn string, reply openReply) {
	takeReply(p.told, room, turn)
	p.publish(room, replyFrame{V: roomlive.Version, Type: roomlive.FrameReply, Room: room, Thread: reply.thread, Turn: turn, Done: true})
}

func (p *replyPulse) publish(room string, frame replyFrame) bool {
	data, err := json.Marshal(frame)
	if err == nil {
		err = p.channel.Publish(room, data)
	}
	if err != nil {
		slog.Debug("a reply's progress could not be told", "room", room, "turn", frame.Turn, "error", err)
		return false
	}
	return true
}

func putReply[T any](into map[string]map[string]T, room, turn string, value T) {
	if into[room] == nil {
		into[room] = map[string]T{}
	}
	into[room][turn] = value
}

func takeReply[T any](from map[string]map[string]T, room, turn string) {
	delete(from[room], turn)
	if len(from[room]) == 0 {
		delete(from, room)
	}
}

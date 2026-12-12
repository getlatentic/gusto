package web

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/getlatentic/gusto/internal/instance"
	"github.com/getlatentic/gusto/internal/tasks"
	"github.com/getlatentic/gusto/pkg/task"
)

// queuedView is a message waiting in a conversation for the turn before it to end, as the box it waits above shows it.
type queuedView struct {
	ID     string
	Said   string
	Queued int64
	// Mine says the person looking sent it, and so may change its words.
	Mine bool
}

// splitQueued takes a conversation's messages that wait behind its current turn out of its turns. The current turn is the one
// running, or else the queued one the queue takes next; what else is queued waits above the box, in the order it will run,
// where it can be changed, sent now or taken back until its turn comes.
func splitQueued(turns []turn, who string) (shown []turn, queued []queuedView, current string) {
	records := make([]tasks.Record, len(turns))
	for at, each := range turns {
		records[at] = each.Record
	}
	if at, found := currentOf(records); found {
		current = records[at].ID
	}
	var waiting []turn
	for _, each := range turns {
		if each.State == tasks.Queued && each.ID != current {
			waiting = append(waiting, each)
		} else {
			shown = append(shown, each)
		}
	}
	sort.Slice(waiting, func(a, b int) bool { return tasks.TakenBefore(waiting[a].Record, waiting[b].Record) })
	for _, each := range waiting {
		queued = append(queued, queuedView{ID: each.ID, Said: each.Said, Queued: each.Queued, Mine: each.Asked == who})
	}
	return shown, queued, current
}

// currentOf is where among a thread's turns the agent is: the turn running, or else the queued one the queue takes next.
// It goes by state and place in line, not by where a turn is listed, since a turn put ahead and the queue taking the next
// can cross.
func currentOf(records []tasks.Record) (int, bool) {
	next := -1
	for at, record := range records {
		switch {
		case record.State == tasks.Running:
			return at, true
		case record.State == tasks.Queued && (next < 0 || tasks.TakenBefore(record, records[next])):
			next = at
		}
	}
	return next, next >= 0
}

// currentTurn is the turn of a thread the agent is at, and its last when every turn has finished.
func (s *Server) currentTurn(thread instance.Thread) (tasks.Record, bool) {
	var records []tasks.Record
	for _, id := range thread.Turns {
		if record, known := s.index.Get(id); known {
			records = append(records, record)
		}
	}
	if at, found := currentOf(records); found {
		return records[at], true
	}
	if len(records) == 0 {
		return tasks.Record{}, false
	}
	return records[len(records)-1], true
}

// queuedTurn is the waiting message a request names, in the conversation it names. Whoever may use the conversation may send
// it now or take it back; only its sender may change its words.
func (s *Server) queuedTurn(w http.ResponseWriter, r *http.Request) (instance.Thread, tasks.Record, bool) {
	held, found := s.sharedOr404(w, r)
	if !found {
		return instance.Thread{}, tasks.Record{}, false
	}
	thread, found := s.instances.Thread(held.ID, r.PathValue("thread"))
	record, known := s.index.Get(r.PathValue("turn"))
	if !found || held.Room || !known || record.Instance != held.ID || record.Thread != thread.ID {
		http.NotFound(w, r)
		return instance.Thread{}, tasks.Record{}, false
	}
	return thread, record, true
}

// editQueued gives a waiting message new words. The task's spec is written with them before the queue can take it.
func (s *Server) editQueued(w http.ResponseWriter, r *http.Request) {
	thread, record, found := s.queuedTurn(w, r)
	if !found {
		return
	}
	said := strings.TrimSpace(r.FormValue("said"))
	if record.Asked != s.keeper.who(r) {
		s.turnAway(w, r, threadPath(thread), "only who sent a message can change its words")
		return
	}
	if said == "" {
		s.turnAway(w, r, threadPath(thread), "a message needs words; to take it back, remove it")
		return
	}
	_, err := s.index.Rewrite(record.ID, said, func(waiting tasks.Record) error {
		dir := waiting.Dir(s.index.Root())
		spec, err := task.Read(dir)
		if err != nil {
			return err
		}
		spec.Brief = said
		return spec.Write(dir)
	})
	s.afterQueued(w, r, thread, err)
}

// steerQueued takes a waiting message up now. It stops the reply the page showed running, and no other.
func (s *Server) steerQueued(w http.ResponseWriter, r *http.Request) {
	thread, record, found := s.queuedTurn(w, r)
	if !found {
		return
	}
	note, err := s.takeUpNow(r, record, s.keeper.who(r), seenIn(r))
	if now, _ := s.index.Get(record.ID); errors.Is(err, tasks.ErrStarted) && now.State == tasks.Running {
		// It started while the person looked, which is what they asked for.
		err = nil
	}
	if err == nil && note != "" {
		s.turnAway(w, r, threadPath(thread), note)
		return
	}
	s.afterQueued(w, r, thread, err)
}

// seenReply is the reply a person saw being written when they asked for a message to go now. A caller that names none stops
// whichever reply is being written in the conversation; naming an empty one says they saw none, and stops nothing.
type seenReply struct {
	named bool
	id    string
}

// seenIn reads the reply a form says the person saw being written: the field running, which the page always sends.
func seenIn(r *http.Request) seenReply {
	id := r.FormValue("running")
	_, named := r.Form["running"]
	return seenReply{named: named, id: id}
}

// takeUpNow makes a waiting turn the next of its thread: it goes before the others waiting, in the thread and in the queue,
// and the reply the person saw being written is stopped; a reply that started after they looked is not the one they meant
// to stop. A turn that has already started is taken up as it is. The note says what the person should know when what they
// saw is not what happened.
func (s *Server) takeUpNow(r *http.Request, record tasks.Record, by string, seen seenReply) (note string, err error) {
	thread, found := s.instances.Thread(record.Instance, record.Thread)
	if !found {
		return "", fmt.Errorf("the conversation of %s is gone", record.ID)
	}
	ahead, err := s.index.Ahead(record.ID)
	if err != nil {
		return "", err
	}
	order := append([]string{record.ID}, s.waitingInOrder(record.Instance, thread.ID, record.ID)...)
	if err := s.instances.Arrange(record.Instance, thread.ID, order); err != nil {
		return "", err
	}
	return s.interrupt(r, ahead, by, seen), nil
}

// waitingInOrder is a thread's turns that have not started, but for one, in the order the queue takes them, read as the
// thread and the queue stand now.
func (s *Server) waitingInOrder(id, threadID, but string) []string {
	thread, found := s.instances.Thread(id, threadID)
	if !found {
		return nil
	}
	var waiting []tasks.Record
	for _, turn := range thread.Turns {
		if record, known := s.index.Get(turn); known && record.State == tasks.Queued && turn != but {
			waiting = append(waiting, record)
		}
	}
	sort.Slice(waiting, func(a, b int) bool { return tasks.TakenBefore(waiting[a], waiting[b]) })
	order := make([]string, len(waiting))
	for at, record := range waiting {
		order[at] = record.ID
	}
	return order
}

// removeQueued takes a waiting message back: it ends without running and leaves the conversation. Its task stays, stopped
// by who took it back, so a send of it that is retried finds it and is not sent again.
func (s *Server) removeQueued(w http.ResponseWriter, r *http.Request) {
	thread, record, found := s.queuedTurn(w, r)
	if !found {
		return
	}
	_, err := s.index.Drop(record.ID, s.keeper.who(r))
	if err == nil {
		err = s.instances.Unsay(record.Instance, thread.ID, record.ID)
	}
	s.afterQueued(w, r, thread, err)
}

// afterQueued sends the person back to the conversation, saying why when what they asked of a waiting message was not done.
func (s *Server) afterQueued(w http.ResponseWriter, r *http.Request, thread instance.Thread, err error) {
	switch {
	case err == nil:
		http.Redirect(w, r, threadPath(thread), http.StatusSeeOther)
	case errors.Is(err, tasks.ErrStarted):
		s.turnAway(w, r, threadPath(thread), err.Error())
	default:
		s.turnAway(w, r, threadPath(thread), "that message could not be changed: "+err.Error())
	}
}

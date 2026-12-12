package web

import (
	"errors"
	"fmt"
	"net/http"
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
}

// splitQueued takes a conversation's messages that wait behind its current turn out of its turns. The current turn is
// the first that has not finished, running or about to; what is queued after it waits above the box, where it can be
// changed, sent now or taken back, until its turn comes.
func splitQueued(turns []turn) (shown []turn, queued []queuedView, current string) {
	for _, each := range turns {
		switch {
		case current == "" && !each.State.Done():
			current = each.ID
			shown = append(shown, each)
		case current != "" && each.State == tasks.Queued:
			queued = append(queued, queuedView{ID: each.ID, Said: each.Said, Queued: each.Queued})
		default:
			shown = append(shown, each)
		}
	}
	return shown, queued, current
}

// currentTurn is the turn of a thread that runs or runs next, the first not finished, and the last when all have: what
// waits behind it is not what the agent is doing.
func (s *Server) currentTurn(thread instance.Thread) (tasks.Record, bool) {
	var last tasks.Record
	found := false
	for _, id := range thread.Turns {
		record, known := s.index.Get(id)
		if !known {
			continue
		}
		if !record.State.Done() {
			return record, true
		}
		last, found = record, true
	}
	return last, found
}

// queuedTurn is the waiting message a request names, in the conversation it names, when the person asking may change it.
func (s *Server) queuedTurn(w http.ResponseWriter, r *http.Request) (instance.Thread, tasks.Record, bool) {
	held, found := s.sharedOr404(w, r)
	if !found {
		return instance.Thread{}, tasks.Record{}, false
	}
	thread, found := s.instances.Thread(held.ID, r.PathValue("thread"))
	record, known := s.index.Get(r.PathValue("turn"))
	if !found || held.Room || !known || record.Instance != held.ID || record.Thread != thread.ID || !s.mayUseRecord(r, record) {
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

// steerQueued takes a waiting message up now.
func (s *Server) steerQueued(w http.ResponseWriter, r *http.Request) {
	thread, record, found := s.queuedTurn(w, r)
	if !found {
		return
	}
	s.afterQueued(w, r, thread, s.takeUpNow(r, record, s.keeper.who(r)))
}

// takeUpNow makes a waiting turn the next of its thread: it goes before the others waiting, in the queue and in the thread,
// and what runs in the thread is stopped. The agent keeps what the stopped turn did in its session. A turn that has already
// started is taken up as it is.
func (s *Server) takeUpNow(r *http.Request, record tasks.Record, by string) error {
	thread, found := s.instances.Thread(record.Instance, record.Thread)
	if !found {
		return fmt.Errorf("the conversation of %s is gone", record.ID)
	}
	first := s.firstWaiting(thread)
	ahead, err := s.index.Ahead(record.ID)
	if errors.Is(err, tasks.ErrStarted) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.instances.MoveBefore(record.Instance, thread.ID, record.ID, first); err != nil {
		return err
	}
	s.interrupt(r, ahead, by)
	return nil
}

// firstWaiting is the first turn of a thread that has not started.
func (s *Server) firstWaiting(thread instance.Thread) string {
	for _, id := range thread.Turns {
		if record, found := s.index.Get(id); found && record.State == tasks.Queued {
			return id
		}
	}
	return ""
}

// removeQueued takes a waiting message back, as if it had not been sent.
func (s *Server) removeQueued(w http.ResponseWriter, r *http.Request) {
	thread, record, found := s.queuedTurn(w, r)
	if !found {
		return
	}
	err := s.index.Withdraw(record.ID)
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
		s.turnAway(w, r, threadPath(thread), "that message has started, so it can no longer be changed")
	default:
		s.turnAway(w, r, threadPath(thread), "that message could not be changed: "+err.Error())
	}
}

package web

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/getlatentic/gusto/internal/instance"
	"github.com/getlatentic/gusto/internal/notify"
	"github.com/getlatentic/gusto/internal/tasks"
	"github.com/getlatentic/gusto/pkg/task"
)

// RunRoutines starts the turns routines are due for, every interval until ctx ends. A routine is a turn like any other:
// it goes through the proxy, counts against the cap, lands in the signed record, and is announced to the person who added it
// the way any turn of theirs is, on the events a tray listens to.
func (s *Server) RunRoutines(ctx context.Context, every time.Duration) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		s.StartDueRoutines(time.Now())
		s.tellRoutines()
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// StartDueRoutines starts each routine whose slot has come and says nothing of the rest. A routine whose agent is still
// answering its last turn skips the slot, and the skip is kept, so the page says why nothing started.
func (s *Server) StartDueRoutines(now time.Time) {
	for _, held := range s.instances.List() {
		routines, err := s.instances.Routines(held.ID)
		if err != nil {
			slog.Error("no routine of this agent runs until its routines can be read", "instance", held.ID, "error", err)
			continue
		}
		for _, routine := range routines {
			if routine.Due(now) {
				s.startRoutine(now, held, routine)
			}
		}
	}
}

// UseRoutineNews has the server tell these how each run of a routine ended, and link the run at publicURL when it is given.
func (s *Server) UseRoutineNews(news notify.Every, publicURL string) {
	s.routineNews, s.publicURL = news, strings.TrimRight(publicURL, "/")
}

// maxTries is how many times news of a run is offered before it is given up on.
const maxTries = 5

// tellRoutines offers the news of each ended run, the latest and the owed, to the channels that have not taken it.
func (s *Server) tellRoutines() {
	if len(s.routineNews) == 0 {
		return
	}
	for _, held := range s.instances.List() {
		routines, _ := s.instances.Routines(held.ID)
		for _, routine := range routines {
			for _, ran := range routine.Untold() {
				s.tellRun(held.ID, routine, ran)
			}
		}
	}
}

// tellRun offers one run's news. A run whose turn has not ended waits, and one whose turn is gone is given up on.
func (s *Server) tellRun(instanceID string, routine instance.Routine, ran instance.Ran) {
	record, found := s.index.Get(ran.Task)
	if !found {
		_ = s.instances.NoteRun(instanceID, routine.ID, ran.Task, func(r *instance.Ran) {
			r.Notified, r.NotifyError = true, "its turn is gone"
		})
		return
	}
	if !record.State.Done() {
		return
	}
	taken, err := s.routineNews.Offer(s.routineEvent(instanceID, routine, record), ran.Told)
	_ = s.instances.NoteRun(instanceID, routine.ID, ran.Task, func(r *instance.Ran) {
		r.Told = taken
		if err == nil {
			r.Notified, r.NotifyError = true, ""
			return
		}
		r.Tries++
		r.NotifyError = err.Error()
		r.Notified = r.Tries >= maxTries
	})
}

func (s *Server) routineEvent(instanceID string, routine instance.Routine, record tasks.Record) notify.Event {
	state := map[tasks.State]string{tasks.Passed: "finished", tasks.Failed: "failed", tasks.Interrupted: "interrupted"}[record.State]
	event := notify.Event{
		Name: "routine." + state, Instance: instanceID, Routine: routine.ID, Title: routine.Title,
		Task: record.ID, State: state, At: record.Ended, Who: routine.Who,
		Answer: lastWords(record.Dir(s.index.Root())),
	}
	if s.publicURL != "" {
		event.Link = s.publicURL + "/jobs/" + record.ID
	}
	return event
}

// lastWords is the end of what the agent said, for a mail that says how the run went.
func lastWords(dir task.Dir) string {
	// Of the end of the transcript, a few times what a mail holds: the start is not read, and a pipe is not waited on.
	text, _, err := dir.ReadOutEnd("transcript.log", 16<<10)
	if err != nil {
		return ""
	}
	words := []rune(strings.TrimSpace(strings.ToValidUTF8(string(text), "")))
	if len(words) > 1500 {
		return "…" + string(words[len(words)-1500:])
	}
	return string(words)
}

// mayRunRoutine says whether the person a routine runs as may still use the agent: its owner, or an admin the server names.
func (s *Server) mayRunRoutine(held instance.Instance, who string) bool {
	return strings.EqualFold(who, held.Who) || s.admins[strings.ToLower(strings.TrimSpace(who))]
}

func (s *Server) startRoutine(now time.Time, held instance.Instance, routine instance.Routine) {
	thread, found := s.instances.Thread(held.ID, routine.Thread)
	if !found {
		_ = s.instances.RoutineRan(held.ID, routine.ID, instance.Ran{At: now.Unix(), Skipped: "its conversation is gone"})
		return
	}
	if !held.Room && !s.mayRunRoutine(held, routine.Who) {
		_ = s.instances.RoutineRan(held.ID, routine.ID, instance.Ran{At: now.Unix(), Skipped: "its owner may no longer use this agent"})
		return
	}
	if held.Room && held.RoleOf(routine.Who) == "" {
		_ = s.instances.RoutineRan(held.ID, routine.ID, instance.Ran{At: now.Unix(), Skipped: "its owner is no longer in the room"})
		return
	}
	if last := s.latestTurn(thread); last.ID != "" && !last.State.Done() {
		_ = s.instances.RoutineRan(held.ID, routine.ID, instance.Ran{At: now.Unix(), Skipped: "the last run was still answering"})
		return
	}
	// The slot is the key, so a restart that finds the same slot due starts one turn and not two.
	key := "routine-" + held.ID + "-" + routine.Thread + "-" + strconv.FormatInt(now.Unix()/60, 10)
	record, _, err := s.startTurn(routine.Who, held, thread, "[routine] "+routine.Title+": "+routine.Prompt, key)
	// With no channel to tell, there is no news to keep.
	ran := instance.Ran{At: now.Unix(), Task: record.ID, Notified: len(s.routineNews) == 0}
	if err != nil {
		ran = instance.Ran{At: now.Unix(), Skipped: err.Error()}
	}
	_ = s.instances.RoutineRan(held.ID, routine.ID, ran)
}

// addRoutine keeps a routine on an agent: a title, what to ask, and when.
func (s *Server) addRoutine(w http.ResponseWriter, r *http.Request) {
	held, found := s.ownProject(w, r)
	if !found {
		return
	}
	if !s.isOwner(r, held.Who) {
		http.NotFound(w, r)
		return
	}
	every, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("every")))
	routine := instance.Routine{
		Title:  strings.TrimSpace(r.FormValue("title")),
		Prompt: strings.TrimSpace(r.FormValue("prompt")),
		Daily:  strings.TrimSpace(r.FormValue("daily")),
		Every:  every,
		Who:    s.keeper.who(r),
	}
	where := "/instances/" + held.ID + "#routines"
	if routine.Title == "" || routine.Prompt == "" {
		s.turnAway(w, r, where, "a routine needs a title and what to ask")
		return
	}
	// The title is the subject of the mail about each run, and a subject is one line.
	if strings.ContainsAny(routine.Title, "\r\n") {
		s.turnAway(w, r, where, "a routine's title is one line")
		return
	}
	if !within(routine.Title, mostTitle) || !within(routine.Prompt, mostPrompt) {
		s.turnAway(w, r, where, "a routine's title is at most 120 characters, and what to ask at most 20,000")
		return
	}
	if _, err := s.instances.AddRoutine(held.ID, routine); err != nil {
		s.turnAway(w, r, where, err.Error())
		return
	}
	http.Redirect(w, r, where, http.StatusSeeOther)
}

// changeRoutine pauses, resumes or removes a routine, by the last word of the path.
func (s *Server) changeRoutine(w http.ResponseWriter, r *http.Request) {
	held, found := s.mine(w, r)
	if !found {
		return
	}
	id := r.PathValue("routine")
	var err error
	switch r.PathValue("action") {
	case "pause":
		err = s.instances.PauseRoutine(held.ID, id, true)
	case "resume":
		err = s.instances.PauseRoutine(held.ID, id, false)
	case "remove":
		err = s.instances.RemoveRoutine(held.ID, id)
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		s.turnAway(w, r, "/instances/"+held.ID+"#routines", err.Error())
		return
	}
	http.Redirect(w, r, "/instances/"+held.ID+"#routines", http.StatusSeeOther)
}

// routineRow is a routine as the page shows it: what it is, when it runs, and how its last slot went.
type routineRow struct {
	instance.Routine
	When string
	Last string
}

func (s *Server) routineRows(id string) ([]routineRow, error) {
	routines, err := s.instances.Routines(id)
	var rows []routineRow
	for _, routine := range routines {
		row := routineRow{Routine: routine, When: routine.When()}
		switch {
		case routine.Last == nil:
			row.Last = "not yet"
		case routine.Last.Skipped != "":
			row.Last = fmt.Sprintf("skipped: %s", routine.Last.Skipped)
		default:
			row.Last = "ran"
		}
		rows = append(rows, row)
	}
	return rows, err
}

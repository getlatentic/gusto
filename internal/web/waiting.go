package web

import (
	"fmt"

	"github.com/getlatentic/gusto/internal/tasks"
)

// waiting says in words where a queued task stands and what it waits for, or
// nothing for a task that is not queued.
func (s *Server) waiting(id string) string {
	wait, queued := s.index.WaitOf(id)
	if !queued {
		return ""
	}
	if wait.Reason != tasks.AgentBusy {
		return waitWords(wait)
	}
	if doing := s.agentDoing(id); doing != "" {
		return fmt.Sprintf("Waiting for this agent to finish %s. Number %d in line.", doing, wait.Position)
	}
	return waitWords(wait)
}

// agentDoing is what the agent of a queued turn or task is doing instead, when it is not the reply before it in the same
// conversation: one agent works on one thing at a time across its conversations and the tasks given to it. A task given to
// the instance is in no conversation.
func (s *Server) agentDoing(id string) string {
	record, found := s.index.Get(id)
	if !found || record.Lane() == "" {
		return ""
	}
	for _, other := range s.index.Unfinished(record.Lane()) {
		if other.State != tasks.Running || other.ID == id {
			continue
		}
		switch {
		case other.Thread == "":
			return "a task"
		case record.Thread == "":
			return "a reply in a conversation"
		case other.Thread != record.Thread:
			return "a reply in another conversation"
		}
	}
	return ""
}

func waitWords(wait tasks.Wait) string {
	place := fmt.Sprintf("Number %d in line.", wait.Position)
	switch wait.Reason {
	case tasks.AgentBusy:
		return "Waiting for this agent to finish its last message. " + place
	case tasks.PersonAtLimit:
		return fmt.Sprintf("%s already has %d running, the most one person may run at once. It starts when one ends. %s",
			askerOf(wait.Who), wait.Running, place)
	case tasks.TeamAtLimit:
		return fmt.Sprintf("The team %s already has %d running, the most a team may run at once. It starts when one ends. %s",
			wait.Who, wait.Running, place)
	case tasks.OrgAtLimit:
		return fmt.Sprintf("This organization may run %d at a time and has %d running. It starts when one ends. %s", wait.Limit, wait.Running, place)
	case tasks.PoolFull:
		return fmt.Sprintf("Every runner is busy: %d of %d. It starts when one is free. %s", wait.Running, wait.Limit, place)
	}
	return "Starting now."
}

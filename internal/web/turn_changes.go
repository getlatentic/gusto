package web

import (
	"net/http"
	"slices"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/internal/tasks"
)

// changesRoute is the page of what one turn of a conversation changed, drawn as a diff a person can comment on line by line.
const changesRoute = conversationRoute + "/changes/{turn}"

func changesHref(conversation, turn string) string {
	return conversation + "/changes/" + turn
}

// hasTurnChanges says whether the path names a turn of a conversation the person asking may open.
func (s *Server) hasTurnChanges(r *http.Request) bool {
	_, found := s.changesAsked(r)
	return found
}

// changesAsked is the turn the path names, when it is a turn of the conversation the path names and the person may open that.
func (s *Server) changesAsked(r *http.Request) (tasks.Record, bool) {
	held, found := s.shared(r)
	if !found {
		return tasks.Record{}, false
	}
	thread, found := s.instances.Thread(held.ID, r.PathValue("thread"))
	if !found || !slices.Contains(thread.Turns, r.PathValue("turn")) {
		return tasks.Record{}, false
	}
	return s.index.Get(r.PathValue("turn"))
}

// changesData is one turn's patch file by file, cut where a page should stop, with what a comment on a line needs: the
// conversation it is sent to, and the agent it asks, which in a room is named in it. Files counts the whole patch, which a cut
// page lists only the start of. Agent is empty when the room's agent that made the change has left it, and nobody can be asked.
func (s *Server) changesData(r *http.Request) (map[string]any, error) {
	record, found := s.changesAsked(r)
	if !found {
		return nil, failed{http.StatusNotFound, "there is no such turn"}
	}
	held, _ := s.instances.Get(record.Instance)
	dir := record.Dir(s.index.Root())
	name := turnPatchName(dir)
	page := map[string]any{"Turn": record.ID, "Said": record.Brief, "Conversation": "/instances/" + record.Instance + "/threads/" + record.Thread,
		"Room": held.Room, "Agent": s.agentOf(held).Name, "Done": record.State.Done(),
		"Own": name == runner.OwnPatch, "Files": len(summarizePatch(dir, name).Names), "Patch": nil}
	if held.Room {
		page["Agent"] = ""
		if agent, in := held.AgentByID(record.Agent); in {
			page["Agent"] = agent.Name
		}
	}
	if patch, found := readPatch(dir, record.ID, name); found {
		page["Patch"] = patchFilesView{Empty: patch.Empty(), Files: patch.Files, cutView: cutOf(patch.excerpt)}
	}
	return page, nil
}

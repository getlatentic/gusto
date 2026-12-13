package web

import (
	"net/http"
	"slices"

	"github.com/getlatentic/gusto/internal/instance"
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

// mostLeftOut is how many of the files left out of a turn's own changes are named; the rest are counted.
const mostLeftOut = 50

// changesData is one turn's patch file by file, cut where a page should stop, with what a comment on a line needs: the
// conversation it is sent to, and the agent it asks. It is the turn's own changes when the runner told them apart, with the files
// the whole difference also has named, since what the agent's repository says was brought is the agent's to write; asked for
// whole, it is the whole difference. Files counts the whole of the patch shown, which a cut page lists only the start of.
// Unstaged names what the snapshots left out of both patches, which the folder may have changed.
func (s *Server) changesData(r *http.Request) (map[string]any, error) {
	record, found := s.changesAsked(r)
	if !found {
		return nil, failed{http.StatusNotFound, "there is no such turn"}
	}
	// The conversation is the one the turn was found in, as the path names it: a turn from before conversations had threads names
	// none of its own.
	held, _ := s.instances.Get(r.PathValue("id"))
	dir := record.Dir(s.index.Root())
	agent, unasked := s.changesAgent(held, record)
	split := dir.PlainOut(runner.OwnPatch)
	own := split && r.URL.Query().Get("whole") != "1"
	name := "diff.patch"
	if own {
		name = runner.OwnPatch
	}
	shown := s.patches.summary(dir, name)
	left, mixed := []string{}, []string{}
	if own {
		left, mixed = againstWhole(shown, s.patches.summary(dir, "diff.patch"))
	}
	page := map[string]any{"Turn": record.ID, "Said": record.Brief, "Conversation": "/instances/" + held.ID + "/threads/" + r.PathValue("thread"),
		"Room": held.Room, "Agent": agent, "Unasked": unasked, "Done": record.State.Done(), "Split": split, "Own": own,
		"Files": len(shown.Names), "LeftOut": left[:min(len(left), mostLeftOut)], "LeftOutCount": len(left),
		"AlsoBrought": mixed[:min(len(mixed), mostLeftOut)], "AlsoBroughtCount": len(mixed), "Patch": nil}
	unstaged, _ := unstagedOf(dir)
	page["Unstaged"], page["UnstagedCount"], page["UnstagedAll"] = unstaged.Paths, unstaged.Count, unstaged.All
	if patch, found := readPatch(dir, record.ID, name); found {
		page["Patch"] = patchFilesView{Empty: patch.Empty(), Files: patch.Files, cutView: cutOf(patch.excerpt)}
	}
	return page, nil
}

// changesAgent is who a comment on a turn's changes asks, by the name it has now: the agent that made them. When nobody can be
// asked, the name is empty and unasked says why: the agent has "left" the room, is "waiting" to be accepted again, or the room is
// "archived".
func (s *Server) changesAgent(held instance.Instance, record tasks.Record) (name, unasked string) {
	if !held.Room {
		return s.agentOf(held).Name, ""
	}
	held = s.liveRoom(held)
	agent, in := held.AgentByID(record.Agent)
	switch {
	case held.Archived != 0:
		return "", "archived"
	case !in:
		return "", "left"
	case agent.Pending:
		return "", "waiting"
	}
	return agent.Name, ""
}

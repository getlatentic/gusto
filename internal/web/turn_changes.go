package web

import (
	"net/http"
	"slices"

	"github.com/getlatentic/gusto/internal/instance"
	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/internal/tasks"
	"github.com/getlatentic/gusto/pkg/task"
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
func (s *Server) changesData(r *http.Request) (map[string]any, error) {
	record, found := s.changesAsked(r)
	if !found {
		return nil, failed{http.StatusNotFound, "there is no such turn"}
	}
	held, _ := s.instances.Get(record.Instance)
	dir := record.Dir(s.index.Root())
	split := dir.PlainOut(runner.OwnPatch)
	own := split && r.URL.Query().Get("whole") != "1"
	name := "diff.patch"
	if own {
		name = runner.OwnPatch
	}
	shown := summarizePatch(dir, name)
	left, mixed := againstWhole(dir, shown, own)
	page := map[string]any{"Turn": record.ID, "Said": record.Brief, "Conversation": "/instances/" + record.Instance + "/threads/" + record.Thread,
		"Room": held.Room, "Agent": s.changesAgent(held, record), "Done": record.State.Done(), "Split": split, "Own": own,
		"Files": len(shown.Names), "LeftOut": left[:min(len(left), mostLeftOut)], "LeftOutCount": len(left),
		"AlsoBrought": mixed[:min(len(mixed), mostLeftOut)], "AlsoBroughtCount": len(mixed), "Patch": nil}
	if patch, found := readPatch(dir, record.ID, name); found {
		page["Patch"] = patchFilesView{Empty: patch.Empty(), Files: patch.Files, cutView: cutOf(patch.excerpt)}
	}
	return page, nil
}

// changesAgent is who a comment on a turn's changes asks, by the name it has now: the agent that made them, or nobody when it has
// left the room, waits to be accepted again, or the room is archived.
func (s *Server) changesAgent(held instance.Instance, record tasks.Record) string {
	if !held.Room {
		return s.agentOf(held).Name
	}
	held = s.liveRoom(held)
	if agent, in := held.AgentByID(record.Agent); in && !agent.Pending && held.Archived == 0 {
		return agent.Name
	}
	return ""
}

// againstWhole compares the turn's own changes, shown, with the whole difference: left is each file the whole difference has that
// they do not, and mixed each file they both have but say different things of, or that only they have. A file in mixed was
// changed by what was brought as well, as the agent's repository tells it, so the reader is told to look at it whole.
func againstWhole(dir task.Dir, shown patchSummary, own bool) (left, mixed []string) {
	left, mixed = []string{}, []string{}
	if !own {
		return left, mixed
	}
	whole := summarizePatch(dir, "diff.patch")
	for _, name := range whole.Names {
		switch {
		case shown.sums[name] == nil:
			left = append(left, name)
		case !shown.sameAs(whole, name):
			mixed = append(mixed, name)
		}
	}
	for _, name := range shown.Names {
		if whole.sums[name] == nil {
			mixed = append(mixed, name)
		}
	}
	return slices.Compact(left), slices.Compact(mixed)
}

package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/getlatentic/gusto/internal/instance"
	"github.com/getlatentic/gusto/internal/tasks"
)

// Most of a line a comment quotes, and most a comment may say: enough to find the line, and not a minified file's whole line.
const (
	mostQuoted   = 200
	mostComment  = 16 << 10
	mostFileName = 1 << 10
)

// lineComment is a comment on one line of a turn's changes, as its form sends it. Old says the line is one the turn removed,
// numbered as it was before the turn.
type lineComment struct {
	file, quote, words string
	line               int
	old                bool
}

// commentOf reads a comment's form, and refuses one that names no line or says nothing.
func commentOf(r *http.Request) (lineComment, error) {
	line, err := strconv.Atoi(r.FormValue("line"))
	comment := lineComment{file: r.FormValue("file"), quote: r.FormValue("quote"), words: strings.TrimSpace(r.FormValue("said")),
		line: line, old: r.FormValue("side") == "old"}
	switch {
	case err != nil || line < 1 || comment.file == "" || len(comment.file) > mostFileName:
		return lineComment{}, fmt.Errorf("the comment names no line of the changes")
	case comment.words == "":
		return lineComment{}, fmt.Errorf("the comment says nothing")
	case len(comment.words) > mostComment:
		return lineComment{}, fmt.Errorf("the comment is longer than %d KB", mostComment>>10)
	}
	return comment, nil
}

// message is the comment as the agent reads it: the file and the line, the line quoted, then what the person said. The file's
// name and the line are the agent's own text, so in a room an @ in them that names somebody there is kept from naming them.
func (c lineComment) message(names []string) string {
	where := fmt.Sprintf("line %d", c.line)
	if c.old {
		where = fmt.Sprintf("the line %d it removed", c.line)
	}
	quote := ""
	if strings.TrimSpace(c.quote) != "" {
		quote = "\n> " + unmentioned(cutRunes(c.quote, mostQuoted), names)
	}
	return fmt.Sprintf("About %s, %s:%s\n\n%s", unmentioned(c.file, names), where, quote, c.words)
}

// unmentioned is text with a zero-width joiner after the @ of each mention of the names, so the room reads none of them as one.
func unmentioned(text string, names []string) string {
	spans := mentionSpans(text, names)
	for i := len(spans) - 1; i >= 0; i-- {
		at := spans[i].start + 1
		text = text[:at] + "‍" + text[at:]
	}
	return text
}

func cutRunes(text string, most int) string {
	if utf8.RuneCountInString(text) <= most {
		return text
	}
	return string([]rune(text)[:most]) + "…"
}

// sayRoutes are the ways a person says something in a conversation: a message, and a comment on a line of a turn's changes.
func (s *Server) sayRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /instances/{id}/threads/{thread}/say", s.guard(s.say))
	mux.HandleFunc("POST "+changesRoute+"/comment", s.guard(s.commentOnChanges))
}

// commentOnChanges sends a comment on a line of a turn's changes to the agent that made them, in the conversation the turn is
// in: queued like any message while a reply is written. In a room it asks that agent and nobody else, whatever the text says.
func (s *Server) commentOnChanges(w http.ResponseWriter, r *http.Request) {
	record, found := s.changesAsked(r)
	if !found {
		http.NotFound(w, r)
		return
	}
	held, _ := s.instances.Get(record.Instance)
	thread, _ := s.instances.Thread(held.ID, r.PathValue("thread"))
	back := threadPath(thread)
	comment, err := commentOf(r)
	if err != nil {
		s.turnAway(w, r, back, err.Error())
		return
	}
	who := s.keeper.who(r)
	var sent tasks.Record
	if held.Room {
		sent, err = s.commentInRoom(who, held, thread, record, comment)
	} else {
		sent, _, err = s.startTurn(who, held, thread, comment.message(nil), "")
	}
	if err != nil {
		s.turnAway(w, r, back, err.Error())
		return
	}
	http.Redirect(w, r, back+"#"+sent.ID, http.StatusSeeOther)
}

// commentInRoom asks the room's agent that made the changes, when it is still in the room and may spend there.
func (s *Server) commentInRoom(who string, held instance.Instance, thread instance.Thread, made tasks.Record, comment lineComment) (tasks.Record, error) {
	held = s.liveRoom(held)
	if held.Archived != 0 {
		return tasks.Record{}, fmt.Errorf("%s", roomArchivedWords)
	}
	agent, in := held.AgentByID(made.Agent)
	if !in || agent.Pending {
		return tasks.Record{}, fmt.Errorf("the agent that made these changes is no longer in the room, so nobody was asked")
	}
	if over := s.overAllowance(held, agent); over != "" {
		return tasks.Record{}, fmt.Errorf("%s", over)
	}
	said := "@" + agent.Name + " " + comment.message(s.roomNames(held))
	return s.startRoomTurn(who, held, thread, said, agent, roomAsk{})
}

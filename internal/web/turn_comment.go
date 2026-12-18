package web

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/getlatentic/gusto/internal/instance"
	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/internal/tasks"
	"github.com/getlatentic/gusto/pkg/task"
)

// Most of a line a comment quotes, and most a comment may say: enough to find the line, and not a minified file's whole line.
const (
	mostQuoted   = 200
	mostComment  = 16 << 10
	mostFileName = 4 << 10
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
	quote := r.FormValue("quote")
	comment := lineComment{file: r.FormValue("file"), quote: quote[:min(len(quote), 4*(mostQuoted+1))], words: strings.TrimSpace(r.FormValue("said")),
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
// name and the line are given as they are, so the agent can find them; nobody they mention is asked, since a comment asks only
// the agent that made the change.
func (c lineComment) message() string {
	return c.fitted(func(text string) string { return text }).compose()
}

// shownMessage is the message as the room shows it and counts mentions in. The file's name and the line are the agent's words, so
// a word joiner, which shows as nothing, follows each @ in them, and they never read as the person mentioning somebody.
func (c lineComment) shownMessage() string {
	return c.fitted(func(text string) string { return strings.ReplaceAll(text, "@", "@\u2060") }).compose()
}

// fitted is the comment with the file's name and the quoted line made fit to stand in a message, each passed through also.
func (c lineComment) fitted(also func(string) string) lineComment {
	c.file = also(oneLine(c.file))
	c.quote = also(oneLine(cutRunes(c.quote, mostQuoted)))
	return c
}

// compose writes the message from parts already fit to stand in it.
func (c lineComment) compose() string {
	where := fmt.Sprintf("line %d", c.line)
	if c.old {
		where = fmt.Sprintf("the line %d it removed", c.line)
	}
	quote := ""
	if strings.TrimSpace(c.quote) != "" {
		quote = "\n> " + c.quote
	}
	return fmt.Sprintf("About %s, %s:%s\n\n%s", c.file, where, quote, c.words)
}

// oneLine is text from a file, its name or a line of it, as it may stand in a message the person sends: as it is when it is all
// printable, else quoted, so no newline or other control in it can start a line that reads as the person's own.
func oneLine(text string) string {
	text = strings.TrimSuffix(text, "\r")
	for _, r := range text {
		if !unicode.IsPrint(r) && r != '\t' {
			return strconv.Quote(text)
		}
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
	held, _ := s.instances.Get(r.PathValue("id"))
	thread, _ := s.instances.Thread(held.ID, r.PathValue("thread"))
	back := threadPath(thread)
	comment, err := commentOf(r)
	if err == nil && !s.namesFile(record.Dir(s.index.Root()), comment.file) {
		err = errors.New("that file is not among the reply's changes")
	}
	if err != nil {
		s.turnAway(w, r, back, err.Error())
		return
	}
	who := s.keeper.who(r)
	var sent tasks.Record
	if held.Room {
		sent, err = s.commentInRoom(who, held, thread, record, comment)
	} else {
		sent, _, err = s.startTurn(who, held, thread, comment.message(), "")
	}
	if err != nil {
		s.turnAway(w, r, back, err.Error())
		return
	}
	http.Redirect(w, r, back+"#"+sent.ID, http.StatusSeeOther)
}

// namesFile says whether a turn's patches, its own or the whole difference, change the file.
func (s *Server) namesFile(dir task.Dir, file string) bool {
	file = comparableName(file)
	same := func(name string) bool { return comparableName(name) == file }
	for _, name := range []string{runner.OwnPatch, "diff.patch"} {
		summary := s.patches.summary(dir, name)
		if slices.ContainsFunc(summary.Names, same) || slices.ContainsFunc(summary.Sources, same) {
			return true
		}
	}
	return false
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
	// A line break ends the agent's name, so a longer name in the room that begins with it, as "Scout About" does "Scout", is not
	// read as the one mentioned.
	said := "@" + agent.Name + "\n" + comment.message()
	shown := "@" + agent.Name + "\n" + comment.shownMessage()
	return s.startRoomTurn(who, held, thread, said, agent, roomAsk{shown: shown})
}

// comparableName is a file's name as the page may send it back. A byte that is not UTF-8 reaches the page as U+FFFD: one for each
// byte when git quoted the name and JSON carried its bytes, one for a run when git printed the name raw and the patch's line was
// made valid. Each run of them is one here, so either matches.
func comparableName(name string) string {
	var made strings.Builder
	last := rune(0)
	for _, each := range name {
		if each != utf8.RuneError || last != utf8.RuneError {
			made.WriteRune(each)
		}
		last = each
	}
	return made.String()
}

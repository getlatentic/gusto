package web

import (
	"html/template"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/getlatentic/gusto/internal/team"

	"github.com/getlatentic/gusto/internal/crew"
	"github.com/getlatentic/gusto/internal/instance"
)

// A room's agents are team agents. The room keeps which ones it holds, and takes their name, agent type, model, skills and
// persona from the team each time, so a change made to an agent reaches every room it is in.

// liveRoom is a room with each of its agents as the team has it now. An agent the team no longer has stays as the room
// last knew it, so what it said still reads.
func (s *Server) liveRoom(held instance.Instance) instance.Instance {
	if s.crew == nil {
		return held
	}
	held.Agents = slices.Clone(held.Agents)
	for i, agent := range held.Agents {
		if member, found := s.crew.Get(agent.Member); found {
			held.Agents[i] = liveAgent(agent, member)
		}
	}
	return held
}

func liveAgent(agent instance.Agent, member crew.Agent) instance.Agent {
	agent.Name, agent.Harness, agent.Model, agent.Job = member.Name, member.Harness, member.Model, member.Specialty
	agent.Setup, agent.Persona = member.Setup, member.Persona
	return agent
}

// ownerOf is who made a room's agent, as the team has it now, or nobody for an agent the team no longer keeps or one
// kept from before agents had owners.
func (s *Server) ownerOf(agent instance.Agent) string {
	if s.crew == nil {
		return ""
	}
	member, _ := s.crew.Get(agent.Member)
	return member.Owner
}

// ownerLabel is whose an agent is, as the person looking reads it.
func (s *Server) ownerLabel(owner, you string) string {
	if owner == "" {
		return ""
	}
	if strings.EqualFold(owner, you) {
		return "your agent"
	}
	return s.personName(owner) + "'s agent"
}

// crewFor is every agent of a team the person asking may work with.
func (s *Server) crewFor(who, space string) []crew.Agent {
	if s.crew == nil {
		return nil
	}
	var mine []crew.Agent
	for _, member := range s.crew.List() {
		if member.MayUse(who) && team.Same(member.Team, space) {
			mine = append(mine, member)
		}
	}
	return mine
}

// span is where a mention of a name sits in a text.
type span struct {
	start, end int
	name       string
}

// mentionSpans is each @ and name in the text, for the names given, the longest name winning where two start at the same @, so
// "@Ada Lovelace" is not also "@Ada". A name counts only where it is not part of a longer word.
func mentionSpans(text string, names []string) []span {
	sorted := slices.Clone(names)
	slices.SortFunc(sorted, func(a, b string) int { return utf8.RuneCountInString(b) - utf8.RuneCountInString(a) })
	var found []span
	for at := strings.IndexByte(text, '@'); at >= 0; {
		resume := at + 1
		if at == 0 || !wordy(lastRune(text[:at])) {
			if each, ok := mentionAt(text, at, sorted); ok {
				found = append(found, each)
				resume = each.end
			}
		}
		next := strings.IndexByte(text[resume:], '@')
		if next < 0 {
			break
		}
		at = resume + next
	}
	return found
}

// mentionAt is the mention of the longest of the names, given longest first, that the @ at starts, if any. What follows a mention
// is searched after its end, so no two mentions overlap.
func mentionAt(text string, at int, sorted []string) (span, bool) {
	for _, name := range sorted {
		if end, ok := foldedPrefix(text[at+1:], name); ok && name != "" && (at+1+end == len(text) || !wordy(firstRune(text[at+1+end:]))) {
			return span{at, at + 1 + end, name}, true
		}
	}
	return span{}, false
}

func wordy(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '@' }

func lastRune(text string) rune { r, _ := utf8.DecodeLastRuneInString(text); return r }

func firstRune(text string) rune { r, _ := utf8.DecodeRuneInString(text); return r }

// mentionsIn is a message as HTML: each mention of somebody in the room is <span class="mention">@Name</span>, and the rest is
// escaped, so nothing a person wrote is ever markup.
func mentionsIn(text string, names []string) string {
	var shown strings.Builder
	last := 0
	for _, each := range mentionSpans(text, names) {
		shown.WriteString(template.HTMLEscapeString(text[last:each.start]))
		shown.WriteString(`<span class="mention">` + template.HTMLEscapeString(text[each.start:each.end]) + `</span>`)
		last = each.end
	}
	shown.WriteString(template.HTMLEscapeString(text[last:]))
	return shown.String()
}

// roomNames is everybody a message in the room can mention: its agents and its people.
func (s *Server) roomNames(held instance.Instance) []string {
	names := make([]string, 0, len(held.Agents)+len(held.Members))
	for _, agent := range held.Agents {
		names = append(names, agent.Name)
	}
	for _, member := range held.Members {
		names = append(names, s.personName(member.Who))
	}
	return names
}

// foldedPrefix is how many bytes of text spell name, letter for letter, the case of a letter not mattering: a letter and the one it
// folds to may take different numbers of bytes, so the text is read a letter at a time and never cut inside one.
func foldedPrefix(text, name string) (int, bool) {
	used := 0
	for _, want := range name {
		got, size := utf8.DecodeRuneInString(text[used:])
		if size == 0 || got == utf8.RuneError && size == 1 || !strings.EqualFold(string(got), string(want)) {
			return 0, false
		}
		used += size
	}
	return used, true
}

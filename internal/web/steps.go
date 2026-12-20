package web

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/getlatentic/gusto/pkg/task"
)

// step is one thing an agent did during a turn, said the way a person would:
// "Read adder.sh", "Searched memory for favorite color".
// step is one call in words. Failed and Worked are how it went; a call whose end the agent never said is neither.
type step struct {
	What   string
	Detail string
	Failed bool
	Worked bool
}

// verbs are the tool names harnesses use, by what they do.
var verbs = map[string]string{
	"read": "Read", "read_file": "Read", "view": "Read", "cat": "Read",
	"edit": "Edited", "patch": "Edited", "apply_patch": "Edited", "multiedit": "Edited",
	"write": "Wrote", "write_file": "Wrote", "create": "Wrote",
	"bash": "Ran", "shell": "Ran", "execute": "Ran", "terminal": "Ran", "exec": "Ran", "command": "Ran",
	"glob": "Searched", "grep": "Searched", "search": "Searched", "search_files": "Searched", "list": "Looked in", "ls": "Looked in",
	"fetch": "Fetched", "webfetch": "Fetched", "web_search": "Searched the web",
	"skill": "Used skill", "todowrite": "Planned", "todo": "Planned", "think": "Thought",
}

// stepsOf is what a turn did, in words.
func stepsOf(dir task.Dir) []step {
	return stepsFrom(ranBy(dir))
}

func stepsFrom(ran []ran) []step {
	var steps []step
	for _, done := range ran {
		steps = append(steps, describe(done))
	}
	return steps
}

func describe(done ran) step {
	shown := inWords(done)
	shown.Failed, shown.Worked = done.Failed, done.Worked
	return shown
}

// inWords is a step in words: its verb, or the server and tool it called, and what it was about.
func inWords(done ran) step {
	tool := cutToACharacter(strings.ToLower(strings.TrimSpace(done.Tool)), mostStepText)
	about := subjectOf(done)
	if server, name, found := strings.Cut(strings.TrimPrefix(tool, "mcp__"), "__"); found && strings.HasPrefix(tool, "mcp__") {
		shown := step{What: capital(server), Detail: words(name)}
		if about != "" {
			shown.Detail += ": " + about
		}
		return shown
	}
	if verb, found := verbs[tool]; found {
		if tool == "skill" {
			about = capital(words(about))
		}
		return step{What: verb, Detail: about}
	}
	return step{What: capital(words(tool)), Detail: about}
}

// subjectOf is what a step was about: the file, the command, the query. A
// harness that titled the step already said it.
func subjectOf(done ran) string {
	var input map[string]any
	if json.Unmarshal(done.Input, &input) == nil {
		for _, key := range []string{"file_path", "filePath", "path", "command", "cmd", "query", "pattern", "name", "url", "names"} {
			if value, found := input[key]; found {
				return tidy(value)
			}
		}
	}
	if done.Title != "" {
		_, after, found := strings.Cut(done.Title, ": ")
		if found {
			return tidy(after)
		}
		return tidy(done.Title)
	}
	var plain string
	if json.Unmarshal(done.Input, &plain) == nil {
		return tidy(plain)
	}
	return ""
}

// tidy is a value as a person reads it: a path inside the agent's folder by
// its name there, a list by its members, and nothing longer than a line.
func tidy(value any) string {
	var text string
	switch held := value.(type) {
	case string:
		text = held
	case []any:
		parts := make([]string, 0, len(held))
		for _, each := range held {
			parts = append(parts, tidy(each))
		}
		text = strings.Join(parts, ", ")
	default:
		encoded, _ := json.Marshal(held)
		text = string(encoded)
	}
	text = inAgentFolder(text)
	text = strings.Join(strings.Fields(text), " ")
	if len(text) > mostStepText {
		text = cutToACharacter(text, mostStepText) + "…"
	}
	return text
}

// mostStepText is how many bytes a step's name or detail holds.
const mostStepText = 120

// cutToACharacter is the first most bytes of text, ended at a whole character.
func cutToACharacter(text string, most int) string {
	if len(text) <= most {
		return text
	}
	for most > 0 && !utf8.RuneStart(text[most]) {
		most--
	}
	return text[:most]
}

// agentFolderRoot is where an agent's folder is on whatever it runs in: /job/workspace in a container, and in a computer
// /sandbox/jobs/<instance>/workspace. A person reads a file by its name in the folder, not by where the folder is.
var agentFolderRoot = regexp.MustCompile(`/(?:job|sandbox/jobs/[A-Za-z0-9._-]+)/workspace/?`)

// inAgentFolder is the text with the agent's folder taken off the front of each path in it: a path in the folder is its
// name there, and the folder on its own is called the folder.
func inAgentFolder(text string) string {
	return agentFolderRoot.ReplaceAllStringFunc(text, func(found string) string {
		if strings.HasSuffix(found, "/") {
			return ""
		}
		return "the folder"
	})
}

func words(name string) string {
	return strings.ReplaceAll(strings.ReplaceAll(name, "_", " "), "-", " ")
}

func capital(text string) string {
	first, size := utf8.DecodeRuneInString(text)
	if size == 0 {
		return text
	}
	return string(unicode.ToUpper(first)) + text[size:]
}

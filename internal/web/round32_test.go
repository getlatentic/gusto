package web

import (
	"os"
	"strings"
	"testing"
	"unicode/utf8"
)

// A half-written last line of commands.jsonl, as a running turn leaves it, is not a step: the live view counts the steps that
// were written and does not say the start of the turn was left out.
func TestAHalfWrittenStepLineIsNotCountedAsAStep(t *testing.T) {
	dir := dirWith(t, map[string]string{"commands.jsonl": stepLines(2) + "{\"tool\":\"ba", "transcript.log": "hi\n"})
	live := timelineOf(dir)
	if live.Steps != 2 || live.Cut {
		t.Errorf("2 steps written and a third half written: Steps=%d Cut=%v", live.Steps, live.Cut)
	}
}

func TestBlankLinesInStepsAreNotSteps(t *testing.T) {
	dir := dirWith(t, map[string]string{"commands.jsonl": stepLines(2) + "\n\n", "transcript.log": "hi\n"})
	live := timelineOf(dir)
	if live.Steps != 2 || live.Cut {
		t.Errorf("Steps=%d Cut=%v", live.Steps, live.Cut)
	}
}

// A file written from a person's computer is not put in git's directory under another spelling of its name: on a file system that
// does not tell .git from .GIT, the viewer refuses it already, and so must the sync.
func TestTheSyncWriteRefusesGitDirectoryInOtherCase(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(root+"/.git", 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".GIT/config", ".Git/hooks/pre-commit", "sub/.GIT/config"} {
		if full, err := folderPath(root, name); err == nil {
			t.Errorf("%s may be written, at %s", name, full)
		}
		if _, ok := resolveInFolder(root, "/"+name); ok {
			t.Errorf("the viewer opens %s", name)
		}
	}
}

// A step about a long path in a language written in more than one byte a character is cut at a character, not in the middle of
// one, so the step list holds only text.
func TestAStepCutToALineIsCutAtACharacter(t *testing.T) {
	long := "a" + strings.Repeat("あ", 50)
	step := describe(ran{Tool: "read", Input: []byte(`{"file_path":"` + long + `"}`)})
	if !utf8.ValidString(step.Detail) {
		t.Errorf("the step's detail %q is not valid UTF-8", step.Detail)
	}
}

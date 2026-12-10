package web

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/tasks"
	"github.com/getlatentic/gusto/pkg/task"
)

func taskWith(t *testing.T, commands, transcript string) task.Dir {
	t.Helper()
	dir := task.Dir(t.TempDir())
	if err := dir.Make(); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"commands.jsonl": commands, "transcript.log": transcript} {
		if err := os.WriteFile(dir.OutFile(name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestAStepIsFailedAsTheAgentLaterSaid(t *testing.T) {
	dir := taskWith(t, strings.Join([]string{
		`{"tool":"bash","id":"c1","status":"pending","input":{"command":"make test"}}`,
		`{"tool":"read","id":"c2","input":{"path":"a.txt"}}`,
		`{"of":"c2","failed":false}`,
		`{"of":"c1","failed":true}`,
		`{"tool":"grep","status":"failed","input":{"pattern":"x"}}`,
		`{"of":"nobody","failed":true}`,
	}, "\n"), "")
	var went []string
	for _, each := range stepsOf(dir) {
		went = append(went, fmt.Sprintf("%v/%v", each.Failed, each.Worked))
	}
	if strings.Join(went, " ") != "true/false false/true true/false" {
		t.Fatalf("failed/worked = %v, want the first by its outcome line and the third by its own status", went)
	}
}

func TestAStepWhoseEndWasNeverSaidNeitherFailedNorWorked(t *testing.T) {
	dir := taskWith(t, strings.Join([]string{
		`{"tool":"bash","id":"c1","status":"in_progress"}`,
		`{"tool":"read"}`,
	}, "\n"), "")
	for _, each := range stepsOf(dir) {
		if each.Failed || each.Worked {
			t.Errorf("a step with no end read %+v", each)
		}
	}
}

func TestOutcomesAfterTheKeptCallsAreStillRead(t *testing.T) {
	var lines []string
	for i := range mostCalls + 50 {
		lines = append(lines, fmt.Sprintf(`{"tool":"read","id":"c%d"}`, i))
	}
	lines = append(lines, `{"of":"c0","failed":true}`)
	ran := ranBy(taskWith(t, strings.Join(lines, "\n"), ""))
	if len(ran) != mostCalls || !ran[0].Failed {
		t.Fatalf("kept %d calls, the first failed: %v", len(ran), ran[0].Failed)
	}
}

func TestTheLastWordsAreWhatCameAfterTheLastStepWordsFollowed(t *testing.T) {
	said := "Looking.\n\nThe tests pass now."
	for _, tc := range []struct {
		name, commands, want string
	}{
		{"after the last step", `{"tool":"read","at":8}`, "The tests pass now."},
		{"a last step with nothing after", `{"tool":"read","at":8}` + "\n" + fmt.Sprintf(`{"tool":"bash","at":%d}`, len(said)), "The tests pass now."},
		{"no steps", "", ""},
		{"steps that do not say where", `{"tool":"read"}`, ""},
		{"words only before the steps", `{"tool":"read","at":0}`, ""},
	} {
		_, final := wordsOf(taskWith(t, tc.commands, said), tasks.Record{State: tasks.Passed})
		if final != tc.want {
			t.Errorf("%s: final = %q, want %q", tc.name, final, tc.want)
		}
	}
}

func TestTheLastWordsComeAfterTheLastStepOfAll(t *testing.T) {
	var said strings.Builder
	var commands []string
	for i := range mostCalls + 5 {
		commands = append(commands, fmt.Sprintf(`{"tool":"read","at":%d}`, said.Len()))
		fmt.Fprintf(&said, "Narration after step %d.\n\n", i)
	}
	said.WriteString("THE ANSWER.")
	_, final := wordsOf(taskWith(t, strings.Join(commands, "\n"), said.String()), tasks.Record{State: tasks.Passed})
	if final != fmt.Sprintf("Narration after step %d.\n\nTHE ANSWER.", mostCalls+4) {
		t.Errorf("final = %q", final)
	}
}

func TestAStoppedOrFailedTurnShowsAllItWrote(t *testing.T) {
	said := "First I found the bug in a.go.\n\nNow fixing it."
	commands := `{"tool":"read","at":0}` + "\n" + `{"tool":"edit","at":31}`
	for _, record := range []tasks.Record{{State: tasks.Interrupted, StoppedBy: "ada"}, {State: tasks.Failed}} {
		if _, final := wordsOf(taskWith(t, commands, said), record); final != "" {
			t.Errorf("%s turn: final = %q, want none, so all it wrote shows", record.State, final)
		}
	}
	if _, final := wordsOf(taskWith(t, commands, said), tasks.Record{State: tasks.Passed}); final != "Now fixing it." {
		t.Errorf("a passed turn: final = %q", final)
	}
}

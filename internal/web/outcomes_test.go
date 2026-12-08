package web

import (
	"fmt"
	"os"
	"strings"
	"testing"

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
	var failed []bool
	for _, each := range stepsOf(dir) {
		failed = append(failed, each.Failed)
	}
	if fmt.Sprint(failed) != "[true false true]" {
		t.Fatalf("failed = %v, want the first by its outcome line and the third by its own status", failed)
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
		_, final := wordsOf(taskWith(t, tc.commands, said), ranBy(taskWith(t, tc.commands, said)))
		if final != tc.want {
			t.Errorf("%s: final = %q, want %q", tc.name, final, tc.want)
		}
	}
}

package web

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/tasks"
	"github.com/getlatentic/gusto/pkg/task"
)

func stepLines(n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "{\"tool\":\"bash\",\"input\":{\"command\":\"step %d\"},\"at\":%d}\n", i, i)
	}
	return b.String()
}

func dirWith(t *testing.T, files map[string]string) task.Dir {
	t.Helper()
	dir := task.Dir(t.TempDir())
	os.MkdirAll(dir.Out(), 0o755)
	for name, text := range files {
		os.WriteFile(dir.OutFile(name), []byte(text), 0o644)
	}
	return dir
}

// A running turn that has taken 300 steps is shown, in the conversation's progress, as 300 steps, as the live page counts them.
func TestProgressCountsEveryStep(t *testing.T) {
	site := open(t)
	record := tasks.Record{ID: "20260101-000000-abcd"}
	dir := record.Dir(site.index.Root())
	os.MkdirAll(dir.Out(), 0o755)
	os.WriteFile(dir.OutFile("commands.jsonl"), []byte(stepLines(300)), 0o644)
	if live := timelineOf(dir); live.Steps != 300 {
		t.Fatalf("live counts %d", live.Steps)
	}
	if got := site.server.progressOf(record).Steps; got != 300 {
		t.Errorf("the progress of a turn that took 300 steps says %d", got)
	}
}

// A very long line of steps does not hide the steps after it.
func TestAHugeStepLineDoesNotHideLaterSteps(t *testing.T) {
	big := "{\"tool\":\"bash\",\"input\":\"" + strings.Repeat("x", 5<<20) + "\"}\n"
	dir := dirWith(t, map[string]string{"commands.jsonl": stepLines(3) + big + stepLines(2)})
	_, total := ranByCounted(dir)
	if total < 5 {
		t.Errorf("counted %d steps of 6 lines, the steps after the huge line are lost", total)
	}
}

// The live page says the start is left out when steps were dropped from the list.
func TestCutSaysStepsWereDropped(t *testing.T) {
	dir := dirWith(t, map[string]string{"commands.jsonl": stepLines(300), "transcript.log": "hi\n"})
	live := timelineOf(dir)
	steps := 0
	for _, it := range live.Items {
		if it.Kind == "step" {
			steps++
		}
	}
	if steps < live.Steps && !live.Cut {
		t.Errorf("%d of %d steps shown and Cut is false", steps, live.Steps)
	}
}

// A link in the folder that points into git's directory does not open what the directory holds.
func TestALinkIntoGitDirectoryIsRefused(t *testing.T) {
	folder := t.TempDir()
	os.MkdirAll(folder+"/.git", 0o755)
	os.WriteFile(folder+"/.git/config", []byte("[remote \"origin\"]\n\turl = https://token@example.com/x.git\n"), 0o644)
	if err := os.Symlink(".git", folder+"/g"); err != nil {
		t.Skip(err)
	}
	if resolved, ok := resolveInFolder(folder, "/g/config"); ok {
		t.Errorf("/g/config resolves to %s, inside .git", resolved)
	}
}

// A transcript of 200 KB with no space or line break in it still shows its end: the page is given the last part, not nothing.
func TestUnbrokenTranscriptStillShowsItsEnd(t *testing.T) {
	dir := dirWith(t, map[string]string{"transcript.log": strings.Repeat("a", 200<<10)})
	live := timelineOf(dir)
	if len(live.Items) == 0 {
		t.Errorf("a running turn that wrote 200 KB with no space shows %d items and Cut is %v", len(live.Items), live.Cut)
	}
}

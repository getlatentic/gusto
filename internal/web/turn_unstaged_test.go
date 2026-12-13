package web

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

// What the runner could not record is named on the changes page, so a reader knows the patch may be missing changes.
func TestTheChangesPageNamesWhatTheRecordLeftOut(t *testing.T) {
	paths := make([]string, mostLeftOut+5)
	for at := range paths {
		paths[at] = "deep/" + string(rune('a'+at%26))
	}
	listed, err := json.Marshal(runner.Unstaged{Paths: paths, Count: len(paths) + 10, All: true})
	if err != nil {
		t.Fatal(err)
	}
	testWork = func(ctx context.Context, dir task.Dir) (int, error) {
		os.MkdirAll(dir.Out(), 0o755)
		os.WriteFile(dir.OutFile("diff.patch"), []byte(wholePatch), 0o644)
		os.WriteFile(dir.OutFile(runner.UnstagedList), listed, 0o644)
		return 0, os.WriteFile(dir.OutFile("transcript.log"), []byte("done\n"), 0o644)
	}
	t.Cleanup(func() { testWork = nil })
	here := withTokens(t)
	_, thread := started2(t, here, alice)
	_, said := here.say("/api"+thread+"/say", signInADevice(t, here, alice), "pull and add a file", "go")
	id := said["job"].(string)
	turnDone(t, here, id)
	var page struct {
		Unstaged      []string
		UnstagedCount int
		UnstagedAll   bool
	}
	here.as(t, alice).data(t, thread+"/changes/"+id, &page)
	if len(page.Unstaged) != mostLeftOut || page.UnstagedCount != len(paths)+10 || page.Unstaged[0] != "deep/a" || !page.UnstagedAll {
		t.Errorf("the page names %d of %d left out: %v", len(page.Unstaged), page.UnstagedCount, page.Unstaged[:min(3, len(page.Unstaged))])
	}
}

// A turn that left nothing out names nothing.
func TestTheChangesPageNamesNothingLeftOutWhenNothingWas(t *testing.T) {
	here, thread, id := aTurnThatPulled(t)
	var page struct {
		Unstaged      []string
		UnstagedCount int
	}
	here.as(t, alice).data(t, thread+"/changes/"+id, &page)
	if page.Unstaged == nil || len(page.Unstaged) != 0 || page.UnstagedCount != 0 {
		t.Errorf("the page names %v, %d left out", page.Unstaged, page.UnstagedCount)
	}
}

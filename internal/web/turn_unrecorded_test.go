package web

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

// A turn whose folder git could not record at all keeps an empty diff.patch and an unstaged.json saying so. The changes page says
// "Git could not record the folder at all", but the conversation offers no link to that page, so the person reading the turn is
// never told its changes were not recorded and takes it for a turn that changed nothing.
func TestATurnWhoseFolderWasNotRecordedLinksToItsChanges(t *testing.T) {
	listed, err := json.Marshal(runner.Unstaged{Paths: []string{"pipe"}, Count: 1, All: true})
	if err != nil {
		t.Fatal(err)
	}
	testWork = func(ctx context.Context, dir task.Dir) (int, error) {
		os.MkdirAll(dir.Out(), 0o755)
		os.WriteFile(dir.OutFile("diff.patch"), nil, 0o644)
		os.WriteFile(dir.OutFile(runner.UnstagedList), listed, 0o644)
		return 0, os.WriteFile(dir.OutFile("transcript.log"), []byte("done\n"), 0o644)
	}
	t.Cleanup(func() { testWork = nil })
	here := withTokens(t)
	_, thread := started2(t, here, alice)
	_, said := here.say("/api"+thread+"/say", signInADevice(t, here, alice), "write the notes", "go")
	id := said["job"].(string)
	turnDone(t, here, id)
	var page struct{ UnstagedAll bool }
	here.as(t, alice).data(t, thread+"/changes/"+id, &page)
	if !page.UnstagedAll {
		t.Fatal("the changes page does not say the folder was not recorded")
	}
	shown, found := here.as(t, alice).conversation(t, thread).turnIn(id)
	if !found {
		t.Fatal("the conversation does not have the turn")
	}
	if shown.Changes == nil {
		t.Error("the turn offers no link to its changes, so nobody learns git could not record the folder")
	}
}

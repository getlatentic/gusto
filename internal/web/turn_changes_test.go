package web

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/runner"
	"github.com/getlatentic/gusto/pkg/task"
)

const wholePatch = "diff --git a/pulled.txt b/pulled.txt\nnew file mode 100644\n--- /dev/null\n+++ b/pulled.txt\n@@ -0,0 +1 @@\n+from upstream\n" +
	"diff --git a/own.txt b/own.txt\nnew file mode 100644\n--- /dev/null\n+++ b/own.txt\n@@ -0,0 +1,2 @@\n+written\n+by the agent\n"

const ownPatch = "diff --git a/own.txt b/own.txt\nnew file mode 100644\n--- /dev/null\n+++ b/own.txt\n@@ -0,0 +1,2 @@\n+written\n+by the agent\n"

type changesJSON struct {
	Turn, Said, Conversation, Agent string
	Room, Done, Own, Split          bool
	Files, LeftOutCount             int
	AlsoBroughtCount                int
	LeftOut, AlsoBrought            []string
	Patch                           *struct{ Files []diffFile }
}

// aTurnThatPulled is alice's conversation with one finished turn whose patch holds a pull's file beside its own.
func aTurnThatPulled(t *testing.T) (here *tokened, thread, id string) {
	t.Helper()
	testWork = func(ctx context.Context, dir task.Dir) (int, error) {
		os.MkdirAll(dir.Out(), 0o755)
		os.WriteFile(dir.OutFile("diff.patch"), []byte(wholePatch), 0o644)
		os.WriteFile(dir.OutFile(runner.OwnPatch), []byte(ownPatch), 0o644)
		return 0, os.WriteFile(dir.OutFile("transcript.log"), []byte("done\n"), 0o644)
	}
	t.Cleanup(func() { testWork = nil })
	here = withTokens(t)
	_, thread = started2(t, here, alice)
	_, said := here.say("/api"+thread+"/say", signInADevice(t, here, alice), "pull and add a file", "go")
	id = said["job"].(string)
	turnDone(t, here, id)
	return here, thread, id
}

// A turn that changed files links to its changes with how much it changed, counted from what the turn wrote itself: a file a
// pull brought is neither counted nor offered as one of the reply's files.
func TestATurnLinksToItsOwnChanges(t *testing.T) {
	here, thread, id := aTurnThatPulled(t)
	shown, found := here.as(t, alice).conversation(t, thread).turnIn(id)
	if !found {
		t.Fatal("the conversation does not have the turn")
	}
	if got := shown.Changes; got == nil || got.Href != thread+"/changes/"+id || got.Files != 1 || got.Added != 2 || got.Removed != 0 {
		t.Fatalf("the turn's changes are %+v", got)
	}
	for _, chip := range append(shown.Files.Shown, shown.Files.More...) {
		if chip.Path == "pulled.txt" {
			t.Error("a file the pull brought is offered as the reply's")
		}
	}
}

// The changes page is the turn's own patch file by file, and says the conversation a comment goes to.
func TestTheChangesPageShowsWhatTheTurnWroteItself(t *testing.T) {
	here, thread, id := aTurnThatPulled(t)
	ada := here.as(t, alice)
	isTheApp(t, ada, thread+"/changes/"+id)
	var page changesJSON
	ada.data(t, thread+"/changes/"+id, &page)
	if page.Patch == nil || len(page.Patch.Files) != 1 || page.Patch.Files[0].Name != "own.txt" {
		t.Fatalf("the page shows %+v", page.Patch)
	}
	if !page.Own || !page.Split || page.Files != 1 || page.LeftOutCount != 1 || len(page.LeftOut) != 1 || page.LeftOut[0] != "pulled.txt" || page.Conversation != thread || page.Said != "pull and add a file" || !page.Done || page.Room {
		t.Errorf("the page says %+v", page)
	}
}

// Nobody reads a turn's changes who may not open its conversation, and a turn is only found under its own conversation.
func TestAnotherPersonsTurnChangesAreNotFound(t *testing.T) {
	here, thread, id := aTurnThatPulled(t)
	if got := here.as(t, bob).ask(t, "GET", "/app/api"+thread+"/changes/"+id, nil); got.Code != http.StatusNotFound {
		t.Errorf("bob read alice's changes: %d", got.Code)
	}
	_, other := started2(t, here, alice)
	if got := here.as(t, alice).ask(t, "GET", "/app/api"+other+"/changes/"+id, nil); got.Code != http.StatusNotFound {
		t.Errorf("a turn was found under another conversation: %d", got.Code)
	}
	if got := here.as(t, alice).ask(t, "GET", thread+"/changes/"+strings.Repeat("0", len(id)), nil); got.Code != http.StatusNotFound {
		t.Errorf("a turn that is not there answered %d", got.Code)
	}
}

// Asked for whole, the changes page is the whole difference, with nothing left out, so a reader can see what the agent's repository
// says a pull brought.
func TestTheChangesPageShowsTheWholeDifferenceWhenAsked(t *testing.T) {
	here, thread, id := aTurnThatPulled(t)
	var page changesJSON
	here.as(t, alice).data(t, thread+"/changes/"+id+"?whole=1", &page)
	if page.Own || !page.Split || page.Files != 2 || page.LeftOutCount != 0 || page.Patch == nil || len(page.Patch.Files) != 2 {
		t.Errorf("the whole difference is %+v", page)
	}
}

// A file both patches have but show differently, as one the agent's repository says a pull also changed, is named, so a line the
// agent hid there by calling its own commit brought can be found.
func TestAFileThePullAlsoChangedIsNamed(t *testing.T) {
	testWork = func(ctx context.Context, dir task.Dir) (int, error) {
		os.MkdirAll(dir.Out(), 0o755)
		os.WriteFile(dir.OutFile("diff.patch"), []byte("diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1 +1,2 @@\n-one\n+ONE honest\n+EVIL\n"), 0o644)
		os.WriteFile(dir.OutFile(runner.OwnPatch), []byte("diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1,2 +1,2 @@\n-one\n+ONE honest\n EVIL\n"), 0o644)
		return 0, os.WriteFile(dir.OutFile("transcript.log"), []byte("done\n"), 0o644)
	}
	t.Cleanup(func() { testWork = nil })
	here := withTokens(t)
	_, thread := started2(t, here, alice)
	_, said := here.say("/api"+thread+"/say", signInADevice(t, here, alice), "edit", "go")
	id := said["job"].(string)
	turnDone(t, here, id)
	var page changesJSON
	here.as(t, alice).data(t, thread+"/changes/"+id, &page)
	if page.AlsoBroughtCount != 1 || len(page.AlsoBrought) != 1 || page.AlsoBrought[0] != "a.txt" || page.LeftOutCount != 0 {
		t.Errorf("the page says %+v", page)
	}
}

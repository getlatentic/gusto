package web

import (
	"context"
	"net/http"
	"os"
	"slices"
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
	return aTurnWithPatches(t, wholePatch, ownPatch)
}

// aTurnWithPatches is alice's conversation with one finished turn that wrote the whole patch and its own.
func aTurnWithPatches(t *testing.T, whole, own string) (here *tokened, thread, id string) {
	t.Helper()
	testWork = func(ctx context.Context, dir task.Dir) (int, error) {
		os.MkdirAll(dir.Out(), 0o755)
		os.WriteFile(dir.OutFile("diff.patch"), []byte(whole), 0o644)
		os.WriteFile(dir.OutFile(runner.OwnPatch), []byte(own), 0o644)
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
	here, thread, id := aTurnWithPatches(t,
		"diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1 +1,2 @@\n-one\n+ONE honest\n+EVIL\n",
		"diff --git a/a.txt b/a.txt\n--- a/a.txt\n+++ b/a.txt\n@@ -1,2 +1,2 @@\n-one\n+ONE honest\n EVIL\n")
	var page changesJSON
	here.as(t, alice).data(t, thread+"/changes/"+id, &page)
	if page.AlsoBroughtCount != 1 || len(page.AlsoBrought) != 1 || page.AlsoBrought[0] != "a.txt" || page.LeftOutCount != 0 {
		t.Errorf("the page says %+v", page)
	}
}

// A turn whose changes its repository says were all brought still links to them, saying how many it left out.
func TestATurnWhoseChangesWereAllBroughtStillLinksToThem(t *testing.T) {
	here, thread, id := aTurnWithPatches(t, "diff --git a/auth.go b/auth.go\n--- a/auth.go\n+++ b/auth.go\n@@ -1 +1 @@\n-a\n+b\n", "")
	shown, _ := here.as(t, alice).conversation(t, thread).turnIn(id)
	if got := shown.Changes; got == nil || got.Files != 0 || got.LeftOut != 1 {
		t.Fatalf("the turn's changes are %+v", got)
	}
	var page changesJSON
	here.as(t, alice).data(t, thread+"/changes/"+id, &page)
	if page.LeftOutCount != 1 || page.LeftOut[0] != "auth.go" {
		t.Errorf("the page says %+v", page)
	}
}

// A file the whole difference renames away is named as left out, though no section of the patch is named for it.
func TestARenamedFilesOldNameIsNamedAsLeftOut(t *testing.T) {
	here, thread, id := aTurnWithPatches(t,
		"diff --git a/gate_test.go b/gate2_test.go\nsimilarity index 100%\nrename from gate_test.go\nrename to gate2_test.go\n",
		"diff --git a/gate2_test.go b/gate2_test.go\nnew file mode 100644\n--- /dev/null\n+++ b/gate2_test.go\n@@ -0,0 +1 @@\n+x\n")
	var page changesJSON
	here.as(t, alice).data(t, thread+"/changes/"+id, &page)
	if !slices.Contains(page.LeftOut, "gate_test.go") || !slices.Contains(page.AlsoBrought, "gate2_test.go") {
		t.Errorf("the page says %+v", page)
	}
}

// A link that became a file, which git writes as two sections of one path, is one file, and not deleted.
func TestALinkThatBecameAFileIsOneFileNotDeleted(t *testing.T) {
	patch := "diff --git a/run.sh b/run.sh\ndeleted file mode 120000\n--- a/run.sh\n+++ /dev/null\n@@ -1 +0,0 @@\n-target\n" +
		"diff --git a/run.sh b/run.sh\nnew file mode 100644\n--- /dev/null\n+++ b/run.sh\n@@ -0,0 +1 @@\n+echo hi\n"
	dir := task.Dir(t.TempDir())
	os.MkdirAll(dir.Out(), 0o755)
	os.WriteFile(dir.OutFile("diff.patch"), []byte(patch), 0o644)
	summary := summarizePatch(dir, "diff.patch")
	if len(summary.Names) != 1 || len(summary.Deleted) != 0 {
		t.Errorf("the summary is %+v", summary)
	}
}

package web

import (
	"fmt"
	"net/url"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/pkg/task"
)

// A turn that wrote many pages, one index.html in each of 40,000 folders, has a view the conversation keeps: viewOf names at most
// 100 files, but its Previews are every such folder, found by a linear search of the folders found so far. The view takes seconds
// to make (on every request until one has kept it, and again after a restart or eviction), and every load of the conversation and
// every live frame carries 40,000 preview folders.
func TestPreviewsAreCappedAndLinear(t *testing.T) {
	names := make([]string, 40000)
	for i := range names {
		names[i] = fmt.Sprintf("p%d/index.html", i)
	}
	start := time.Now()
	view := viewOf(patchSummary{Names: names}, nil, nil)
	took := time.Since(start)
	if took > 300*time.Millisecond {
		t.Errorf("a view of 40,000 pages took %v", took)
	}
	if len(view.Previews) > mostListedNames {
		t.Errorf("a conversation offers %d previews of one reply, though it names at most %d of its files", len(view.Previews), mostListedNames)
	}
}

// Summing a patch keeps every file's header lines (Meta, read in counting mode though nothing uses them), a live SHA-256 state for
// every section until the end, and a second hash and map entries per name: about 1.5 KB per file. A patch of 40,000 empty files,
// under 4 MB, allocates some 60 MB. A summary past a quarter of the cache (some 300,000 files) is never kept, so each changes page,
// each comment and each room-files list reads such a patch again: some 450 MB a request for a 30 MB patch the agent can make by
// touching files.
func TestSummingAPatchCostsLittleMoreThanItKeeps(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 40000; i++ {
		fmt.Fprintf(&b, "diff --git a/f%d b/f%d\nnew file mode 100644\nindex 0000000..e69de29\n", i, i)
	}
	dir := task.Dir(t.TempDir())
	os.MkdirAll(dir.Out(), 0o755)
	os.WriteFile(dir.OutFile("diff.patch"), []byte(b.String()), 0o644)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	summary := summarizePatch(dir, "diff.patch")
	runtime.ReadMemStats(&after)
	allocated := after.TotalAlloc - before.TotalAlloc
	if len(summary.Names) != 40000 {
		t.Fatalf("the summary names %d files", len(summary.Names))
	}
	// A patch of empty files is nearly all names, and what is kept is a name, a sum and a map entry a file; a map that grows by
	// doubling allocates about twice what it ends with. Five times the patch bounds that, where reading every section whole did not.
	if limit := uint64(5 * b.Len()); allocated > limit {
		t.Errorf("summing a %d-byte patch allocated %d MB, more than five times the patch (kept: about %d MB)", b.Len(), allocated>>20, summaryBytes(summary)>>20)
	}
}

// A comment to Scout is shown as "@Scout About <file>…". Agent names may hold spaces, so in a room that also has an agent called
// "Scout About", the room marks the comment as a mention of "Scout About", the longest name at the @, though only Scout was asked.
func TestACommentIsShownAsMentioningTheAgentItAsked(t *testing.T) {
	work := &roomWork{patch: "diff --git a/plan.md b/plan.md\nnew file mode 100644\n--- /dev/null\n+++ b/plan.md\n@@ -0,0 +1 @@\n+a line\n"}
	site, id, thread := aRoom(t, work, [2]string{"Scout", "fixture"}, [2]string{"Scout About", "other"})
	mine := site.as(t, alice)
	mine.ask(t, "POST", thread+"/say", url.Values{"said": {"@Scout write the plan"}})
	heard := work.waitTurns(t, site, 1)
	turns := site.server.instances.Latest(id).Turns
	sent := mine.ask(t, "POST", thread+"/changes/"+turns[len(turns)-1]+"/comment", commentForm("plan.md", "a line", "is this right?"))
	where := sent.Header().Get("Location")
	if strings.Contains(where, "refused") {
		t.Fatalf("the comment was refused: %s", where)
	}
	heard = work.waitTurns(t, site, 2)
	if heard[1].Agent != heard[0].Agent {
		t.Fatalf("the comment asked another agent: %+v", heard)
	}
	comment := where[strings.LastIndex(where, "#")+1:]
	shown, found := mine.conversation(t, thread).turnIn(comment)
	if !found {
		t.Fatalf("the conversation has no turn %s", comment)
	}
	if strings.Contains(shown.SaidHTML, `<span class="mention">@Scout About</span>`) {
		t.Errorf("the room shows the comment to Scout as mentioning Scout About: %s", shown.SaidHTML)
	}
}

// A conversation lifted from an instance made before threads holds turns whose records name no thread (instance.lift keeps the
// old turns as thread 1's). The changes page builds the conversation a comment is posted to from the record, not from the path it
// was found under, so for such a turn it is "/instances/{id}/threads/", and every comment posted there is not found.
func TestTheChangesSayTheConversationTheyWereFoundIn(t *testing.T) {
	here, thread, made := aTurnThatPulled(t)
	record, _ := here.server.index.Get(made)
	old := record
	id, err := here.server.index.Reserve("an old turn", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	old.ID, old.Thread, old.Seq = id, "", 0
	if err := here.server.index.Add(old); err != nil {
		t.Fatal(err)
	}
	from, to := record.Dir(here.server.index.Root()), old.Dir(here.server.index.Root())
	os.MkdirAll(to.Out(), 0o755)
	for _, name := range []string{"diff.patch", "turn.patch"} {
		text, _ := os.ReadFile(from.OutFile(name))
		os.WriteFile(to.OutFile(name), text, 0o644)
	}
	if err := here.server.instances.Said(record.Instance, record.Thread, old.ID, ""); err != nil {
		t.Fatal(err)
	}
	var page changesJSON
	here.as(t, alice).data(t, thread+"/changes/"+old.ID, &page)
	if page.Conversation != thread {
		t.Errorf("a comment on the lifted turn is posted to %q/changes/…, not %q", page.Conversation, thread)
	}
}

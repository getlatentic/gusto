package web

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A finished job's transcript is the agent's, so what the page does with it must cost time in proportion to its length.
func TestReview77TranscriptOfLinkOpeningsIsDrawnInTime(t *testing.T) {
	site := open(t)
	site.signIn(t)
	id := aTask(t, site, url.Values{"brief": {"files"}, "gate": {"true"}})
	<-site.ran
	record, _ := site.index.Get(id)
	dir := record.Dir(site.index.Root())
	hostile := strings.Repeat("[a](", 64<<10) // 256 KB, the most the page draws
	if err := os.WriteFile(dir.OutFile("transcript.log"), []byte(hostile), 0o644); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	answer := site.ask(t, "GET", "/app/api/jobs/"+id, nil)
	took := time.Since(start)
	if answer.Code != http.StatusOK || took > 3*time.Second {
		t.Errorf("the job page took %v (status %d) to draw a 256 KB transcript of \"[a](\"", took, answer.Code)
	}
}

func TestReview77TranscriptOfNestedQuotesIsDrawnInTime(t *testing.T) {
	site := open(t)
	site.signIn(t)
	id := aTask(t, site, url.Values{"brief": {"files"}, "gate": {"true"}})
	<-site.ran
	record, _ := site.index.Get(id)
	dir := record.Dir(site.index.Root())
	if err := os.WriteFile(dir.OutFile("transcript.log"), []byte(strings.Repeat("> ", 128<<10)), 0o644); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	answer := site.ask(t, "GET", "/app/api/jobs/"+id, nil)
	took := time.Since(start)
	if answer.Code != http.StatusOK || took > 3*time.Second {
		t.Errorf("the job page took %v (status %d) to draw a 256 KB transcript of \"> \"", took, answer.Code)
	}
}

// Two agents of one person each keep a routine; routine ids are numbered per agent, so both are r1. Each is due, and each must run.
func TestReview77TwoAgentsRoutinesOfTheSameNameBothRun(t *testing.T) {
	site := open(t)
	site.signIn(t)
	first, _ := aRoutine(t, site, url.Values{"title": {"Morning"}, "prompt": {"what changed?"}, "every": {"6"}})
	second, _ := aRoutine(t, site, url.Values{"title": {"Evening"}, "prompt": {"what changed?"}, "every": {"6"}})
	if first == second {
		t.Fatalf("both routines are on %s", first)
	}
	site.server.StartDueRoutines(time.Now())
	for _, id := range []string{first, second} {
		routine := routinesOf(t, site, id)[0]
		thread, _ := site.server.instances.Thread(id, routine.Thread)
		if len(thread.Turns) != 1 {
			t.Errorf("the routine %s of %s is due and its conversation holds %d turns (last run %+v)", routine.ID, id, len(thread.Turns), routine.Last)
		}
	}
}

// A person's computer deletes a file only if it is still what the computer saw. An agent that rewrites the file to the same size and puts
// its modification time back has changed it, and the delete must be refused.
func TestReview77DeleteRefusesAFileAnAgentRewroteKeepingSizeAndTime(t *testing.T) {
	here, id, ada, root := aFolder(t)
	full := filepath.Join(root, "a.txt")
	if got := here.put(ada, id, "a.txt", "one", absent); got.Code != http.StatusOK {
		t.Fatalf("%d %s", got.Code, got.Body)
	}
	before, err := os.Stat(full)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(full, before.ModTime(), before.ModTime()); err != nil {
		t.Fatal(err)
	}
	got := here.remove(ada, id, "a.txt", sum("one"))
	if got.Code != http.StatusPreconditionFailed {
		t.Errorf("deleting what the writer saw as %q, when the file holds %q, answered %d", "one", "two", got.Code)
	}
	if _, err := os.Stat(full); err != nil {
		t.Errorf("the agent's changed file was deleted: %v", err)
	}
}

// What a room keeps of each finished reply for its unread counts is a summary, and the kept notes are counted by mostReplyNotes: a reply
// of 40 KB that is nothing but mentions must not be kept whole, or 20,000 of them are 800 MB.
func TestReview77AReplyOfNothingButMentionsIsKeptAsASummary(t *testing.T) {
	reply := strings.Repeat("@a ", 40<<10/3)
	kept := mentionsOf(reply)
	if limit := 8 << 10; len(kept) > limit {
		t.Errorf("a reply of %d bytes is kept as %d bytes; with %d notes held that is %d MB", len(reply), len(kept), mostReplyNotes,
			len(kept)*mostReplyNotes>>20)
	}
}

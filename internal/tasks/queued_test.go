package tasks

import (
	"errors"
	"sync"
	"testing"
)

func TestAQueuedTaskIsRewrittenWithItsFilesAndAStartedOneIsNot(t *testing.T) {
	index := at(t)
	waiting := queued(t, index, "first words")
	var wrote string
	record, err := index.Rewrite(waiting.ID, "second words", func(r Record) error {
		wrote = r.Brief
		return nil
	})
	if err != nil || record.Brief != "second words" || wrote != "second words" {
		t.Fatalf("%+v %q %v", record, wrote, err)
	}
	if got, _ := index.Get(waiting.ID); got.Brief != "second words" {
		t.Errorf("the index kept %q", got.Brief)
	}
	if reopened, err := Open(index.Root()); err != nil {
		t.Fatal(err)
	} else if got, _ := reopened.Get(waiting.ID); got.Brief != "second words" {
		t.Errorf("the task's state on disk kept %q", got.Brief)
	}
	if _, _, err := index.Claim(); err != nil {
		t.Fatal(err)
	}
	if _, err := index.Rewrite(waiting.ID, "too late", func(Record) error { return nil }); !errors.Is(err, ErrStarted) {
		t.Errorf("a started task was rewritten: %v", err)
	}
}

// A rewrite and the queue taking the task race under one lock: the task the queue takes was rewritten whole, or the
// rewrite is refused.
func TestARewriteAndTheQueueTakingTheTaskDoNotInterleave(t *testing.T) {
	for range 50 {
		index := at(t)
		waiting := queued(t, index, "before")
		var files, claimed string
		var rewritten error
		var both sync.WaitGroup
		both.Add(2)
		go func() {
			defer both.Done()
			_, rewritten = index.Rewrite(waiting.ID, "after", func(r Record) error {
				files = r.Brief
				return nil
			})
		}()
		go func() {
			defer both.Done()
			taken, _, _ := index.Claim()
			claimed = taken.Brief
		}()
		both.Wait()
		switch {
		case rewritten == nil && (claimed != "after" || files != "after"):
			t.Fatalf("rewritten, but the queue took %q with files of %q", claimed, files)
		case rewritten != nil && (!errors.Is(rewritten, ErrStarted) || claimed != "before" || files != ""):
			t.Fatalf("refused with %v, the queue took %q, files %q", rewritten, claimed, files)
		}
	}
}

func TestATaskPutAheadIsTheNextOfItsLaneTheQueueTakes(t *testing.T) {
	index := at(t)
	var lane []Record
	for _, brief := range []string{"one", "two", "three"} {
		record, _ := index.Get(queued(t, index, brief).ID)
		record.Instance = "chat-a"
		lane = append(lane, record)
	}
	for _, record := range lane {
		index.guard.Lock()
		index.records[record.ID] = record
		index.guard.Unlock()
	}
	if _, err := index.Ahead(lane[2].ID); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"three", "one", "two"} {
		taken, found, err := index.Claim()
		if err != nil || !found || taken.Brief != want {
			t.Fatalf("took %q (found %v, %v), want %q", taken.Brief, found, err, want)
		}
		// A lane runs one task at a time, so the next is taken once this one is over.
		if err := index.Finish(taken.ID, Passed, 0); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := index.Ahead(lane[0].ID); !errors.Is(err, ErrStarted) {
		t.Errorf("a started task was put ahead: %v", err)
	}
}

func TestADroppedTaskEndsUnstartedAndAStartedOneGoesOn(t *testing.T) {
	index := at(t)
	first, second := queued(t, index, "first"), queued(t, index, "second")
	dropped, err := index.Drop(second.ID, "ada@acme.example")
	if err != nil || dropped.State != Interrupted || dropped.StoppedBy != "ada@acme.example" || dropped.Started != 0 {
		t.Fatalf("%+v %v", dropped, err)
	}
	if reopened, err := Open(index.Root()); err != nil {
		t.Fatal(err)
	} else if got, _ := reopened.Get(second.ID); got.State != Interrupted {
		t.Errorf("a dropped task came back as %s on the next start", got.State)
	}
	if _, _, err := index.Claim(); err != nil {
		t.Fatal(err)
	}
	if _, err := index.Drop(first.ID, "ada@acme.example"); !errors.Is(err, ErrStarted) {
		t.Errorf("a started task was dropped: %v", err)
	}
	if got, _ := index.Get(first.ID); got.State != Running {
		t.Errorf("the started task became %q", got.State)
	}
	if taken, found, _ := index.Claim(); found {
		t.Errorf("the queue took the dropped task %q", taken.Brief)
	}
}

// A task put ahead trades places only within its lane, so it never passes another person's task queued before it.
func TestATaskPutAheadPassesNoOtherLane(t *testing.T) {
	index := at(t)
	index.SetLimits(Limits{Slots: 1})
	set := func(r Record, instance, asked string) Record {
		got, _ := index.Get(r.ID)
		got.Instance, got.Asked = instance, asked
		index.guard.Lock()
		index.records[r.ID] = got
		index.guard.Unlock()
		return got
	}
	running := queued(t, index, "someone's long job")
	if _, _, err := index.Claim(); err != nil {
		t.Fatal(err)
	}
	other := set(queued(t, index, "bob waits his turn"), "chat-b", "bob")
	set(queued(t, index, "ada one"), "chat-a", "ada")
	two := set(queued(t, index, "ada two"), "chat-a", "ada")
	three := set(queued(t, index, "ada three"), "chat-a", "ada")
	if _, err := index.Ahead(two.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := index.Ahead(three.ID); err != nil {
		t.Fatal(err)
	}
	if err := index.Finish(running.ID, Passed, 0); err != nil {
		t.Fatal(err)
	}
	taken, _, _ := index.Claim()
	if taken.ID != other.ID {
		t.Fatalf("the free slot went to %q, ahead of bob's earlier task", taken.Brief)
	}
	seqs := map[int64]string{}
	for _, record := range index.List() {
		if previous, shared := seqs[record.Seq]; shared {
			t.Errorf("%q and %q share a place in line", previous, record.Brief)
		}
		seqs[record.Seq] = record.Brief
	}
}

// A task put ahead passes only what waits in its own conversation, not another conversation of the same agent.
func TestATaskPutAheadStaysWithinItsConversation(t *testing.T) {
	index := at(t)
	place := func(brief, thread string) Record {
		record, _ := index.Get(queued(t, index, brief).ID)
		record.Instance, record.Thread = "chat-a", thread
		index.guard.Lock()
		index.records[record.ID] = record
		index.guard.Unlock()
		return record
	}
	place("waits in the second", "2")
	place("first in the first", "1")
	steered := place("steered in the first", "1")
	if _, err := index.Ahead(steered.ID); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"waits in the second", "steered in the first", "first in the first"} {
		taken, found, err := index.Claim()
		if err != nil || !found || taken.Brief != want {
			t.Fatalf("took %q (found %v, %v), want %q", taken.Brief, found, err, want)
		}
		if err := index.Finish(taken.ID, Passed, 0); err != nil {
			t.Fatal(err)
		}
	}
}

// A crash left two queued tasks of one conversation at the same place in line. Putting the one the queue takes second ahead
// must make it the next the queue takes.
func TestAheadPassesATaskItSharesAPlaceWith(t *testing.T) {
	index := at(t)
	var lane []Record
	for _, brief := range []string{"one", "two"} {
		record, _ := index.Get(queued(t, index, brief).ID)
		record.Instance = "chat-a"
		lane = append(lane, record)
	}
	lane[1].Seq = lane[0].Seq
	index.guard.Lock()
	for _, record := range lane {
		index.records[record.ID] = record
	}
	index.guard.Unlock()
	second := lane[1]
	if TakenBefore(lane[1], lane[0]) {
		second = lane[0]
	}
	if _, err := index.Ahead(second.ID); err != nil {
		t.Fatal(err)
	}
	taken, _, _ := index.Claim()
	if taken.ID != second.ID {
		t.Fatalf("put %q ahead, the queue took %q first", second.Brief, taken.Brief)
	}
}

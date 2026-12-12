package tasks

import (
	"os"
	"sync"
	"testing"
	"time"

	"github.com/getlatentic/gusto/pkg/task"
)

// by queues a task asked for by who, for team, and returns it.
func by(t *testing.T, index *Index, who, team, brief string) Record {
	t.Helper()
	record := Record{ID: reserved(t, index, brief), State: Queued, Brief: brief, Harness: "fixture", Asked: who, Team: team, Queued: Now()}
	if err := os.MkdirAll(record.Dir(index.Root()).Path(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := index.Add(record); err != nil {
		t.Fatal(err)
	}
	return record
}

func claimed(t *testing.T, index *Index) string {
	t.Helper()
	record, found, err := index.Claim()
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		return ""
	}
	return record.Brief
}

// One person queues three tasks ahead of two other people, with two slots and a
// limit of one each: everybody gets a turn and nobody is left behind.
func TestOnePersonCannotTakeEverySlot(t *testing.T) {
	index := at(t)
	index.SetLimits(Limits{Person: 1})
	index.setSlots(2)
	by(t, index, "amy", "", "amy 1")
	by(t, index, "amy", "", "amy 2")
	by(t, index, "amy", "", "amy 3")
	by(t, index, "bo", "", "bo 1")
	by(t, index, "cy", "", "cy 1")

	if got := claimed(t, index); got != "amy 1" {
		t.Fatalf("first job taken: %q", got)
	}
	if got := claimed(t, index); got != "bo 1" {
		t.Fatalf("amy's second job was taken over bo's: %q", got)
	}
	if got := claimed(t, index); got != "" {
		t.Fatalf("a third job started with two slots: %q", got)
	}
}

// Three people and one slot: the pool is the only limit, and each waits for it.
func TestThreePeopleAndOneSlotTakeTurnsInOrder(t *testing.T) {
	index := at(t)
	index.setSlots(1)
	first := by(t, index, "amy", "", "amy")
	by(t, index, "bo", "", "bo")
	by(t, index, "cy", "", "cy")
	if claimed(t, index) != "amy" || claimed(t, index) != "" {
		t.Fatal("more than one job ran in one slot")
	}
	if err := index.Finish(first.ID, Passed, 0); err != nil {
		t.Fatal(err)
	}
	if got := claimed(t, index); got != "bo" {
		t.Fatalf("after amy: %q", got)
	}
}

func TestATaskOverItsPersonsLimitIsTakenWhenTheirOtherTaskEnds(t *testing.T) {
	index := at(t)
	index.SetLimits(Limits{Person: 1})
	first := by(t, index, "amy", "", "amy 1")
	by(t, index, "amy", "", "amy 2")
	claimed(t, index)
	if got := claimed(t, index); got != "" {
		t.Fatalf("amy ran two at once: %q", got)
	}
	if err := index.Finish(first.ID, Failed, 1); err != nil {
		t.Fatal(err)
	}
	if got := claimed(t, index); got != "amy 2" {
		t.Fatalf("her next job did not start: %q", got)
	}
}

func TestATeamLimitHoldsTheTeamAndNoOneElse(t *testing.T) {
	index := at(t)
	index.SetLimits(Limits{Team: 1})
	by(t, index, "amy", "platform", "platform 1")
	by(t, index, "bo", "platform", "platform 2")
	by(t, index, "cy", "growth", "growth 1")
	by(t, index, "di", "", "nobody's team")
	got := []string{claimed(t, index), claimed(t, index), claimed(t, index), claimed(t, index)}
	want := []string{"platform 1", "growth 1", "nobody's team", ""}
	for n := range want {
		if got[n] != want[n] {
			t.Fatalf("taken %q, want %q", got, want)
		}
	}
}

func TestATaskSaysWhyItIsWaiting(t *testing.T) {
	index := at(t)
	index.SetLimits(Limits{Person: 1, Team: 2})
	index.setSlots(2)
	amy1 := by(t, index, "amy", "platform", "amy 1")
	amy2 := by(t, index, "amy", "platform", "amy 2")
	bo := by(t, index, "bo", "platform", "bo")
	cy := by(t, index, "cy", "platform", "cy")
	dee := by(t, index, "dee", "growth", "dee")
	claimed(t, index) // amy 1
	claimed(t, index) // bo

	for name, want := range map[string]Wait{
		amy2.ID: {Reason: PersonAtLimit, Position: 1, Running: 1, Limit: 1, Who: "amy"},
		cy.ID:   {Reason: TeamAtLimit, Position: 2, Running: 2, Limit: 2, Who: "platform"},
		dee.ID:  {Reason: PoolFull, Position: 3, Running: 2, Limit: 2},
	} {
		got, queued := index.WaitOf(name)
		if !queued || got != want {
			t.Errorf("%s: %+v, want %+v", name, got, want)
		}
	}
	if _, queued := index.WaitOf(amy1.ID); queued {
		t.Error("a running job was said to be waiting")
	}
	if _, queued := index.WaitOf(bo.ID); queued {
		t.Error("a running job was said to be waiting")
	}
	waiting := index.Waiting()
	if len(waiting) != 3 || waiting[0].Record.ID != amy2.ID || waiting[2].Record.ID != dee.ID || waiting[1].Wait.Position != 2 {
		t.Fatalf("waiting %+v", waiting)
	}
}

func TestATurnWaitsForItsAgentAndSaysSo(t *testing.T) {
	index := at(t)
	first := turnQueued(t, index, "agent-1", "a", "first message")
	second := turnQueued(t, index, "agent-1", "b", "second message")
	claimed(t, index)
	got, queued := index.WaitOf(second.ID)
	if !queued || got.Reason != AgentBusy {
		t.Fatalf("%+v", got)
	}
	_ = first
}

func TestNoLimitMeansNoLimit(t *testing.T) {
	index := at(t)
	for _, brief := range []string{"a", "b", "c", "d"} {
		by(t, index, "amy", "platform", brief)
	}
	for range 4 {
		if claimed(t, index) == "" {
			t.Fatal("a job waited with no limits set")
		}
	}
}

// With four workers and a limit of one, a person's tasks still never overlap,
// and somebody else's task runs beside them rather than behind them.
func TestTheQueueNeverRunsAPersonsTasksAtOnce(t *testing.T) {
	index := at(t)
	index.SetLimits(Limits{Person: 1})
	tasks := map[string]string{}
	for _, brief := range []string{"amy 1", "amy 2", "amy 3"} {
		tasks[by(t, index, "amy", "", brief).Dir(index.Root()).Path()] = "amy"
	}
	tasks[by(t, index, "bo", "", "bo 1").Dir(index.Root()).Path()] = "bo"

	var mu sync.Mutex
	running := map[string]int{}
	widest := map[string]int{}
	amyDone := 0
	// overlapped says bo started before amy's tasks were all done: bo did not wait behind them.
	overlapped := false
	finished := make(chan struct{}, 4)
	// amy's first task holds until bo's has started, so bo starts while amy runs however slowly a worker wakes; a queue that
	// made bo wait behind amy would leave both waiting until the hold gives up.
	boStarted := make(chan struct{})
	queue := Start(index, func(dir task.Dir) (int, error) {
		who := tasks[dir.Path()]
		mu.Lock()
		running[who]++
		widest[who] = max(widest[who], running[who])
		first := who == "amy" && widest["amy"] == 1 && !overlapped
		if who == "bo" {
			overlapped = amyDone < 3
			close(boStarted)
		}
		mu.Unlock()
		if first {
			select {
			case <-boStarted:
			case <-time.After(5 * time.Second):
			}
		}
		time.Sleep(20 * time.Millisecond)
		mu.Lock()
		running[who]--
		if who == "amy" {
			amyDone++
		}
		mu.Unlock()
		finished <- struct{}{}
		return 0, nil
	}, 4)
	defer queue.Stop()
	for range 4 {
		select {
		case <-finished:
		case <-time.After(10 * time.Second):
			t.Fatal("the queue did not finish")
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if widest["amy"] != 1 {
		t.Errorf("amy's jobs overlapped: %d at once", widest["amy"])
	}
	if !overlapped {
		t.Error("bo waited behind amy's jobs with workers free")
	}
}

// turnBy queues a turn of a conversation, asked for by who, and returns it.
func turnBy(t *testing.T, index *Index, who, instance, thread, brief string) Record {
	t.Helper()
	record := Record{ID: reserved(t, index, brief), State: Queued, Brief: brief, Harness: "fixture", Asked: who, Instance: instance, Thread: thread, Queued: Now()}
	if err := os.MkdirAll(record.Dir(index.Root()).Path(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := index.Add(record); err != nil {
		t.Fatal(err)
	}
	return record
}

// Once the agent's reply ends, the next it takes is the first of its queued turns that no limit holds: bo's turn in another
// conversation is earlier in line, but bo is at his limit, so amy's is next.
func TestNextOnceFreePassesATurnALimitHolds(t *testing.T) {
	index := at(t)
	by(t, index, "bo", "", "bo elsewhere")
	if got := claimed(t, index); got != "bo elsewhere" {
		t.Fatalf("took %q", got)
	}
	turnBy(t, index, "amy", "chat", "1", "amy replying")
	if got := claimed(t, index); got != "amy replying" {
		t.Fatalf("took %q", got)
	}
	bo := turnBy(t, index, "bo", "chat", "2", "bo waiting")
	amy := turnBy(t, index, "amy", "chat", "1", "amy steered")
	if next, _ := index.NextOnceFree(amy.ID); next.ID != bo.ID {
		t.Fatalf("with no limits, next is %q; want bo's, earlier in line", next.Brief)
	}
	index.SetLimits(Limits{Person: 1})
	if next, _ := index.NextOnceFree(amy.ID); next.ID != amy.ID {
		t.Fatalf("next is %q; want amy's, as bo is at his limit", next.Brief)
	}
}

// The stopped reply ended and the queue took the steered turn before NextOnceFree was asked: nothing goes before a turn that
// has started.
func TestNextOnceFreeAnswersNothingForATurnThatStarted(t *testing.T) {
	index := at(t)
	t1 := turnBy(t, index, "amy", "chat", "1", "t1")
	if got := claimed(t, index); got != "t1" {
		t.Fatalf("took %q", got)
	}
	steer := turnBy(t, index, "amy", "chat", "1", "steer")
	turnBy(t, index, "bo", "chat", "2", "qb later")
	if err := index.Finish(t1.ID, Interrupted, -1); err != nil {
		t.Fatal(err)
	}
	if got := claimed(t, index); got != "steer" {
		t.Fatalf("took %q", got)
	}
	if next, found := index.NextOnceFree(steer.ID); found {
		t.Errorf("steer is running, yet NextOnceFree says %q goes first", next.Brief)
	}
}

// Person limit 1. amy's turn t1 runs; queued in order are amy's task outside any conversation, amy's steer in conversation 1,
// and bo's qb in conversation 2. Once t1 ends, the queue takes amy's other task first, which puts amy at her limit, so bo's qb
// runs before the steer, as NextOnceFree says.
func TestNextOnceFreeCountsWhatTheQueueTakesFirstElsewhere(t *testing.T) {
	index := at(t)
	index.setSlots(2)
	t1 := turnBy(t, index, "amy", "chat", "1", "t1")
	if got := claimed(t, index); got != "t1" {
		t.Fatalf("took %q", got)
	}
	by(t, index, "amy", "", "amy elsewhere")
	steer := turnBy(t, index, "amy", "chat", "1", "steer")
	turnBy(t, index, "bo", "chat", "2", "qb")
	index.SetLimits(Limits{Person: 1})
	next, _ := index.NextOnceFree(steer.ID)
	if err := index.Finish(t1.ID, Interrupted, -1); err != nil {
		t.Fatal(err)
	}
	first := claimed(t, index)
	second := claimed(t, index)
	if next.Brief != second {
		t.Errorf("NextOnceFree said %q; the queue took %q then %q", next.Brief, first, second)
	}
}

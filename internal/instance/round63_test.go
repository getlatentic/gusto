package instance

import "testing"

// An instance keeps at most mostThreads conversations; a routine opens one too.
func TestReview63ARoutineOpensNoConversationPastTheCap(t *testing.T) {
	store := opened(t)
	held, err := store.Start("cap", Instance{Harness: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	for len(store.Threads(held.ID)) < mostThreads {
		if _, err := store.NewThread(held.ID, "t"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := store.AddRoutine(held.ID, Routine{Title: "Morning", Prompt: "x", Daily: "08:00", Who: "tosin"}); err == nil {
		t.Fatalf("a routine opened conversation %d on an instance that keeps at most %d", len(store.Threads(held.ID)), mostThreads)
	}
}

package usage_test

import (
	"errors"
	"testing"
	"time"

	"github.com/getlatentic/gusto/internal/usage"
	"github.com/getlatentic/gusto/internal/usage/usagetest"
)

func TestAListenerHearsACallOnlyOnceItIsWritten(t *testing.T) {
	store := &recStore{Fake: usagetest.New(), hold: make(chan struct{})}
	r := usage.NewRecorder(store, recAda, recNamed)
	defer r.Close()
	heard, stop, ok := r.Feed().Listen()
	if !ok {
		t.Fatal("nobody may listen")
	}
	defer stop()
	r.Record("t1", 0, recCall("m1", 5))
	select {
	case <-heard:
		t.Fatal("told before the write")
	case <-time.After(400 * time.Millisecond):
	}
	close(store.hold)
	select {
	case <-heard:
	case <-time.After(3 * time.Second):
		t.Fatal("never told of the write")
	}
	if len(store.All()) != 1 {
		t.Fatalf("rows = %d", len(store.All()))
	}
}

func TestAFailedWriteTellsNobody(t *testing.T) {
	store := &recStore{Fake: usagetest.New(), fail: func(int) error { return errors.New("down") }}
	r := usage.NewRecorderSized(store, recAda, recNamed, 8, time.Millisecond)
	heard, stop, _ := r.Feed().Listen()
	defer stop()
	r.Record("t1", 0, recCall("m1", 5))
	r.Close()
	select {
	case <-heard:
		t.Fatal("told of a write that failed")
	default:
	}
}

func TestASlowListenerIsToldOnceAndNobodyWaits(t *testing.T) {
	feed := usage.NewFeed()
	heard, stop, _ := feed.Listen()
	feed.Tell()
	feed.Tell()
	<-heard
	select {
	case <-heard:
		t.Fatal("two words for one wake")
	default:
	}
	stop()
	stop()
	feed.Tell()
}

func TestTheFeedTurnsAwayListenersPastItsCap(t *testing.T) {
	feed := usage.NewFeed()
	var stops []func()
	for {
		_, stop, ok := feed.Listen()
		if !ok {
			break
		}
		stops = append(stops, stop)
		if len(stops) > 10000 {
			t.Fatal("no cap")
		}
	}
	stops[0]()
	if _, _, ok := feed.Listen(); !ok {
		t.Fatal("a freed place was not given again")
	}
}

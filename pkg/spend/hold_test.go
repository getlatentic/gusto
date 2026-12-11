package spend

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fortyCents is a call that can use 40,000 output tokens, $0.40 at the fixture's price.
var fortyCents = Ask{Model: "fixture-model", Most: Usage{Output: 40_000}}

// Calls in flight hold what they can cost, so a cap with room for two refuses the third that leaves with them, and has
// room again once one of them is counted.
// asked is a context that has ended, so a call kept out only by calls in flight is refused rather than waiting.
func asked(t *testing.T) context.Context {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	return ctx
}

func TestCallsInFlightHoldRoomUnderACapUntilTheyAreCounted(t *testing.T) {
	ledger := fixedLedger(september)
	ledger.Begin("a-job", Terms{CapUSD: dollars(1)})
	first, refusal := ledger.Allow(t.Context(), "a-job", fortyCents)
	if refusal != nil {
		t.Fatalf("the first call was refused: %+v", refusal)
	}
	if _, refusal := ledger.Allow(t.Context(), "a-job", fortyCents); refusal != nil {
		t.Fatalf("the second call was refused: %+v", refusal)
	}
	if _, refusal := ledger.Allow(t.Context(), "a-job", fortyCents); refusal != nil {
		t.Fatalf("the third call was refused with $0.80 held of $1: %+v", refusal)
	}
	_, refusal = ledger.Allow(asked(t), "a-job", fortyCents)
	if refusal == nil || refusal.Cap != "job" || refusal.SpentUSD != 0 || !near(refusal.InFlightUSD, 1.2) ||
		!strings.Contains(refusal.Reason, "calls still running may spend $1.2000 more") {
		t.Fatalf("a fourth call with $1.20 held: %+v", refusal)
	}
	ledger.Count("a-job", answered(0.1, september))
	ledger.Release(first)
	ledger.Release(first)
	_, refusal = ledger.Allow(t.Context(), "a-job", fortyCents)
	if refusal != nil {
		t.Fatalf("refused with $0.10 spent and $0.80 held: %+v", refusal)
	}
}

// A hold is taken under every cap a task answers to, so tasks that share a team, a person or the organization cannot
// each find the same room.
func TestAHoldIsTakenUnderTheTeamThePersonAndTheOrganization(t *testing.T) {
	prices := fixturePolicy().Prices
	for _, each := range []struct {
		cap    string
		terms  Terms
		policy Policy
	}{
		{"team", Terms{Team: "platform"}, Policy{Prices: prices, Teams: map[string]TeamCap{"platform": {USDPerMonth: 0.5}}}},
		{"person", Terms{Person: "ada@acme.com"}, Policy{Prices: prices}},
		{"organisation", Terms{}, Policy{Prices: prices, Organization: &TeamCap{USDPerMonth: 0.5}}},
	} {
		t.Run(each.cap, func(t *testing.T) {
			ledger := NewLedger(each.policy)
			ledger.now = func() time.Time { return september }
			ledger.UsePersonBudgets(func(string) (float64, bool) { return 0.5, each.cap == "person" })
			ledger.Begin("first", each.terms)
			ledger.Begin("second", each.terms)
			if _, refusal := ledger.Allow(t.Context(), "first", fortyCents); refusal != nil {
				t.Fatalf("the first call was refused: %+v", refusal)
			}
			hold, refusal := ledger.Allow(t.Context(), "second", fortyCents)
			if refusal != nil {
				t.Fatalf("the second call was refused with $0.40 held: %+v", refusal)
			}
			_, refusal = ledger.Allow(asked(t), "first", fortyCents)
			if refusal == nil || refusal.Cap != each.cap || !near(refusal.InFlightUSD, 0.8) {
				t.Fatalf("a third call with $0.80 held across two tasks: %+v", refusal)
			}
			ledger.Release(hold)
			if _, refusal := ledger.Allow(t.Context(), "first", fortyCents); refusal != nil {
				t.Fatalf("refused once a hold was given back: %+v", refusal)
			}
		})
	}
}

// What calls on the operator's keys hold counts against the credit, and a call on the organization's own key holds none
// of it.
func TestAHoldOnTheOperatorsKeysCountsAgainstTheCredit(t *testing.T) {
	ledger := fixedLedger(september)
	if err := ledger.UseCredit(creditOf(0.3), filepath.Join(t.TempDir(), "credit-used.json")); err != nil {
		t.Fatal(err)
	}
	ledger.Begin("a-job", Terms{})
	own := fortyCents
	own.Own = true
	for range 3 {
		if _, refusal := ledger.Allow(t.Context(), "a-job", own); refusal != nil {
			t.Fatalf("a call on the organization's own key was held to the credit: %+v", refusal)
		}
	}
	if _, refusal := ledger.Allow(t.Context(), "a-job", fortyCents); refusal != nil {
		t.Fatalf("the first call on the operator's keys was refused: %+v", refusal)
	}
	_, refusal := ledger.Allow(asked(t), "a-job", fortyCents)
	wants := []string{"has $0.00 of $0.30 used", "calls still running may spend $0.4000 more", "own model key"}
	if refusal == nil || refusal.Cap != "credit" || refusal.SpentUSD != 0 || !near(refusal.InFlightUSD, 0.4) {
		t.Fatalf("a second call with $0.40 of the credit held: %+v", refusal)
	}
	for _, want := range wants {
		if !strings.Contains(refusal.Reason, want) {
			t.Errorf("want %q in %q", want, refusal.Reason)
		}
	}
}

// A picture is held at what its model counts for one, or the default where the price does not say.
func TestAPictureIsHeldAtWhatItsModelCountsForOne(t *testing.T) {
	counted := int64(48_000)
	pictures := Ask{Pictures: 2}
	if most := (Price{InputPerMillion: 1}).most(pictures, september); !near(most, 2*DefaultPictureTokens/1e6) {
		t.Errorf("with no figure: $%v", most)
	}
	if most := (Price{InputPerMillion: 1, PictureTokens: &counted}).most(pictures, september); !near(most, 2*48_000/1e6) {
		t.Errorf("with the model's figure: $%v", most)
	}
}

// The most a call can cost reads no input from a cache, takes the dearest input rate, and is charged at the peak.
func TestTheMostACallCanCostIsItsDearestReading(t *testing.T) {
	cached, written := 0.5, 3.0
	price := Price{InputPerMillion: 2, CachedInputPerMillion: &cached, CacheWritePerMillion: &written, OutputPerMillion: 10,
		Peak: &Peak{Multiplier: 2, Weekdays: []time.Weekday{time.Saturday}, HoursUTC: [][2]int{{0, 24}}}}
	most := price.most(Ask{Most: Usage{Input: 1_000_000, Output: 100_000}}, september)
	if !near(most, (3+1)*2) {
		t.Errorf("the most is $%v", most)
	}
}

// A call that only calls in flight keep out waits for one of them to be counted, then goes if there is room; once what
// was spent reaches the cap it is refused without waiting.
func TestACallKeptOutByCallsInFlightWaitsForThemToBeCounted(t *testing.T) {
	ledger := fixedLedger(september)
	ledger.Begin("a-job", Terms{CapUSD: dollars(0.5)})
	first, _ := ledger.Allow(t.Context(), "a-job", fortyCents)
	second, _ := ledger.Allow(t.Context(), "a-job", fortyCents)
	decided := make(chan *Refusal)
	go func() {
		_, refusal := ledger.Allow(t.Context(), "a-job", fortyCents)
		decided <- refusal
	}()
	select {
	case refusal := <-decided:
		t.Fatalf("a call with $0.80 held of $0.50 did not wait: %+v", refusal)
	case <-time.After(50 * time.Millisecond):
	}
	ledger.Count("a-job", answered(0.1, september))
	ledger.Release(first)
	select {
	case <-decided:
		t.Fatal("a call went with $0.10 spent and $0.40 still held of $0.50")
	case <-time.After(50 * time.Millisecond):
	}
	ledger.Count("a-job", answered(0.1, september))
	ledger.Release(second)
	select {
	case refusal := <-decided:
		if refusal != nil {
			t.Fatalf("refused with $0.20 spent and nothing held: %+v", refusal)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the waiting call was never let go")
	}
	ledger.Count("a-job", answered(0.4, september))
	_, refusal := ledger.Allow(t.Context(), "a-job", fortyCents)
	if refusal == nil || refusal.InFlightUSD == 0 || !Reached(refusal.SpentUSD, 0.5) {
		t.Fatalf("a call with the cap spent: %+v", refusal)
	}
}

// A request that names no model costs nothing, so it does not wait for calls in flight, and it is still refused once
// the cap is spent.
func TestARequestForNoModelDoesNotWaitForCallsInFlight(t *testing.T) {
	ledger := fixedLedger(september)
	ledger.Begin("a-job", Terms{CapUSD: dollars(0.5)})
	for range 2 {
		ledger.Allow(t.Context(), "a-job", fortyCents)
	}
	if _, refusal := ledger.Allow(t.Context(), "a-job", Ask{}); refusal != nil {
		t.Fatalf("a request for no model was held to calls in flight: %+v", refusal)
	}
	ledger.Count("a-job", answered(0.5, september))
	if _, refusal := ledger.Allow(t.Context(), "a-job", Ask{}); refusal == nil {
		t.Fatal("a request for no model went with the cap spent")
	}
}

// A cap already spent stops a call at once, and is the one named, though a cap checked before it is only held.
func TestASpentCapIsNamedBeforeOneThatIsOnlyHeld(t *testing.T) {
	ledger := organizationLedger(september, 0.5)
	ledger.Begin("a", Terms{CapUSD: dollars(1)})
	ledger.Begin("b", Terms{})
	own := fortyCents
	own.Own = true
	for range 3 {
		if _, refusal := ledger.Allow(t.Context(), "a", own); refusal != nil {
			t.Fatalf("refused before anything was spent: %+v", refusal)
		}
	}
	ledger.Count("b", answered(0.6, september))
	waited := time.Now()
	_, refusal := ledger.Allow(t.Context(), "a", fortyCents)
	if refusal == nil || refusal.Cap != "organisation" || time.Since(waited) > time.Second {
		t.Fatalf("after %v: %+v", time.Since(waited), refusal)
	}
}

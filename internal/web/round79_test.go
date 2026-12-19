package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// A computer that has no account names itself with a label. The label is kept for ten minutes and sent back in the
// address of the page that says the code was approved, so a label of a few hundred kilobytes makes an address the
// server itself refuses to read.
func TestReview79ADeviceLabelIsCapped(t *testing.T) {
	here := withTokens(t)
	body, _ := json.Marshal(map[string]string{"label": strings.Repeat("a", 300_000)})
	started := jsonOf(t, here.post("/api/device", string(body), ""))
	user, _ := started["user_code"].(string)
	if user == "" {
		t.Fatalf("no code: %+v", started)
	}
	got := here.as(t, alice).ask(t, "POST", "/device", url.Values{"code": {user}})
	if got.Code != http.StatusSeeOther {
		t.Fatalf("approval answered %d", got.Code)
	}
	if n := len(got.Header().Get("Location")); n > 4096 {
		t.Errorf("the redirect after approving carries a %d byte address", n)
	}
}

// A preset keeps the model it names, which a chat is later started with. The name is checked against nothing, and the
// form may be as long as the body limit, so fifty presets of one person can be 200 MB that every chat page reads.
func TestReview79APresetsModelIsBounded(t *testing.T) {
	site := open(t)
	mine := site.as(t, alice)
	long := strings.Repeat("m", 1<<20)
	saved := mine.ask(t, "POST", "/presets", url.Values{"name": {"Long"}, "harness": {"fixture"}, "model": {long}})
	if saved.Code == http.StatusSeeOther && strings.HasPrefix(saved.Header().Get("Location"), "/chat?preset=") {
		t.Errorf("a preset naming a model of %d bytes was kept", len(long))
	}
}

// A cursor the index did not make is the caller's mistake, and is answered as one.
func TestReview79ABadUsageCursorIsABadRequest(t *testing.T) {
	here, _ := withUsage(t, bothPeople()...)
	secret := here.secrets["finance"]
	for _, path := range []string{"/api/usage/sessions?after=garbage", "/api/usage/calls?session=alice-session&after=garbage"} {
		if got := here.call("GET", path, secret); got.Code != http.StatusBadRequest {
			t.Errorf("%s answered %d %s", path, got.Code, got.Body)
		}
	}
}

// A date-time bound narrows the table as a date does, so the figure says which period it is for.
func TestReview79ADateTimeBoundIsNamedInThePeriod(t *testing.T) {
	if got := usagePeriod(url.Values{"from": {"2026-10-19T10:00:00Z"}}); got == "all time" {
		t.Errorf("a filter from a time is %q", got)
	}
}

// A page shows only words this server sealed, so that a link somebody else made cannot put words in the product's mouth. The
// words an app puts in the address it sends a person back to are somebody else's, and are sealed as if they were ours.
func TestReview79AnAppsWordsAreNotSealedAsTheProductsOwn(t *testing.T) {
	here, _, _ := connected(t)
	ada := here.as(t, alice)
	ask := url.Values{"error": {"access_denied"}, "error_description": {"Call 555-0100 to restore your account " + strings.Repeat("x", 3000)}}
	got := ada.ask(t, "GET", "/connections/callback?"+ask.Encode(), nil)
	if got.Code != http.StatusSeeOther {
		t.Fatalf("answered %d", got.Code)
	}
	page := connections(t, ada, got.Header().Get("Location"))
	if strings.Contains(page.Refused, "555-0100") {
		t.Errorf("the page says in its own voice %d bytes that came in the address: %.60q", len(page.Refused), page.Refused)
	}
}

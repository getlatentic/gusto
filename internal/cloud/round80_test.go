package cloud

import (
	"net/http"
	"net/url"
	"testing"
	"time"
)

// A demo is started with no proof the visitor reads the address they typed, and its cookie outlives the demo. When the
// address's real owner signs up afterwards, the cookie is theirs.
func TestReview80ADemoCookieForAnAddressIsNotTheAccountTheAddressLaterGets(t *testing.T) {
	onEachDatabase(t, func(t *testing.T) {
		f := demoFront(t)
		attacker := startDemoAs(t, f, "Mallory", "ada@acme.com", "Acme")
		if status, _, header := attacker.post("/demo/end", url.Values{}); status != http.StatusSeeOther {
			t.Fatalf("ending the demo: %d %v", status, header)
		}
		for range 100 {
			if found, _ := f.store.HasAccount(t.Context(), "ada@acme.com"); !found {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		victim := f.browser()
		status, _, header := victim.post("/signup", url.Values{"email": {"ada@acme.com"}})
		if status != http.StatusSeeOther {
			t.Fatalf("the real Ada could not sign up: %d %v", status, header)
		}
		status, _, header = attacker.do("GET", "/org", nil, nil)
		if status == http.StatusOK || header.Get("Location") != "/signin" {
			t.Errorf("a cookie made for a demo opens the account of the person who signed up after it: %d %v", status, header)
		}
	})
}

// An organization is allowed twenty invitations an hour, which keeps its page from being a way to mail strangers. A demo's
// visitor has had no address confirmed, and the colleague form has the same limit.
func TestReview80TheColleagueFormMailsAsManyStrangersAsItIsAskedTo(t *testing.T) {
	onEachDatabase(t, func(t *testing.T) {
		f := demoFront(t)
		visitor := startDemoAs(t, f, "Mallory", "mallory@acme.com", "Acme")
		const asked = 30
		for i := range asked {
			stranger := "stranger" + string(rune('a'+i%26)) + string(rune('a'+i/26)) + "@victims.example"
			status, _, _ := visitor.post("/demo/colleague", url.Values{"email": {stranger}})
			if status == http.StatusTooManyRequests {
				break
			}
			if status != http.StatusOK {
				t.Fatalf("invitation %d answered %d", i, status)
			}
			if status, _, _ := visitor.post("/org/invites/cancel", url.Values{"email": {stranger}}); status != http.StatusSeeOther {
				t.Fatalf("cancelling %d answered %d", i, status)
			}
		}
		if mailed := len(f.mails()); mailed > 20 {
			t.Errorf("one demo mailed %d strangers in an hour; an organization's own page stops at 20", mailed)
		}
	})
}

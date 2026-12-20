package cloud

import (
	"net/http"
	"net/url"
	"testing"
)

// An address is mailed at most three times an hour. An invitation made past that is refused to be mailed, but it has already
// replaced the earlier one and taken its link away, so the link the person was last sent no longer works and nothing else
// reaches them.
func TestReview79AnInvitationNotMailedDoesNotKillTheLinkThatWas(t *testing.T) {
	onEachDatabase(t, func(t *testing.T) {
		f := newFront(t, Settings{}, nil)
		admin := f.verifiedAdmin("ada@acme.com", "Acme")
		var last string
		for i := 0; i < 3; i++ {
			if status, _, _ := admin.post("/org/invite", url.Values{"email": {"bob@acme.com"}}); status != http.StatusSeeOther {
				t.Fatalf("invitation %d: %d", i+1, status)
			}
			last = tokenOf(f.linkTo("bob@acme.com", "/invite?t="))
		}
		if status, _, _ := admin.post("/org/invite", url.Values{"email": {"bob@acme.com"}}); status != http.StatusTooManyRequests {
			t.Fatalf("the fourth mail in an hour answered %d", status)
		}
		bob := f.browser()
		if status, _, _ := bob.post("/invite", url.Values{"t": {last}}); status != http.StatusSeeOther {
			t.Errorf("the link mailed to bob last answered %d after a refused re-invitation", status)
		}
	})
}

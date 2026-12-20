package cloud

import (
	"testing"
)

// A demo's sign-in is for a demo, yet the token that says whose a request is, which an organization at a path trusts,
// is made for any organization for a demo's cookie too.
func TestReview81ADemoCookieIsVouchedForAnotherOrganizationsServer(t *testing.T) {
	onEachDatabase(t, func(t *testing.T) {
		f := newFront(t, demoSet, func(c *Config) {
			c.Controller = controlled(t, c.Store)
			c.OrgPaths = true
		})
		mallory := startDemoAs(t, f, "Mallory", "ada@acme.com", "Acme")
		globex := f.verifiedAdmin("bob@globex.com", "Globex")
		f.server.Wait()
		f.invitedAndJoined(globex, "ada@acme.com")
		_, seen := whoamiAt(t, mallory, "/workspace/globex-com/whoami", nil)
		if seen["person"] == "ada@acme.com" {
			t.Errorf("a demo cookie typed with Ada's address is vouched as Ada to Globex's server: %v", seen)
		}
	})
}

// An address may hold a "|", which NormalEmail accepts, and a cookie reads its expiry after the first one.
func TestReview81AnAddressWithABarStaysSignedIn(t *testing.T) {
	onEachDatabase(t, func(t *testing.T) {
		f := newFront(t, Settings{}, nil)
		b := f.signedUp("a|b@acme.com")
		if status, _ := b.get("/org"); status != 200 {
			t.Errorf("a person who has just signed up with an address holding a bar is signed out at once: %d", status)
		}
	})
}

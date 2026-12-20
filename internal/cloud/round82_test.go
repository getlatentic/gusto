package cloud

import (
	"strings"
	"testing"
)

// A demo's sign-in holds only while the address belongs to a demo, yet the list of organizations the switcher draws is read by address.
func TestReview82ADemoCookieIsToldTheOrganizationsOfTheAddressItTyped(t *testing.T) {
	onEachDatabase(t, func(t *testing.T) {
		f := newFront(t, demoSet, func(c *Config) {
			c.Controller = controlled(t, c.Store)
			c.OrgPaths = true
		})
		mallory := startDemoAs(t, f, "Mallory", "ada@acme.com", "Acme")
		globex := f.verifiedAdmin("bob@globex.com", "Globex")
		f.server.Wait()
		f.invitedAndJoined(globex, "ada@acme.com")
		_, body, _ := mallory.do("GET", "/orgs.json", nil, nil)
		if strings.Contains(body, "globex") {
			t.Errorf("a demo cookie typed with Ada's address is told Ada's real organizations: %s", body)
		}
	})
}

package cloud

import (
	"strings"
	"testing"
)

// A demo's address is one nobody has proved, so a demo's sign-in may not make gusto mail that address: it would mail whoever's
// address a visitor typed, for a demo that address did not ask for.
func TestReview83ADemoVisitorMakesGustoMailTheAddressTheyTyped(t *testing.T) {
	onEachDatabase(t, func(t *testing.T) {
		f := demoFront(t)
		b := startDemoAs(t, f, "Mallory", "victim@acme.com", "Acme")
		before := len(f.mails())
		status, _, _ := b.post("/org/verify", nil)
		for _, mail := range f.mails()[before:] {
			if strings.Contains(mail, "victim@acme.com") {
				t.Errorf("POST /org/verify (%d) from a demo's cookie mailed the address typed in the demo form:\n%.300s", status, mail)
			}
		}
	})
}

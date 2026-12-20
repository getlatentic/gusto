package cloud

import (
	"net/http"
	"net/url"
	"testing"
)

// The page that says a demo has ended is open to anybody who has the address, and the address is the company's name and four hex
// digits, 65,536 of them. It carries the first name the visitor gave.
func TestReview71EndedDemoPageIsNotForAStranger(t *testing.T) {
	onEachDatabase(t, func(t *testing.T) {
		f := demoFront(t)
		b := startDemoAs(t, f, "Ada Lovelace", "ada@acme.com", "Acme")
		f.server.Wait()
		b.get("/demo/wait")
		slug := demoSlugOf(t, f)
		b.post("/demo/end", url.Values{})
		f.server.ender.running.Wait()

		status, page, _ := f.browser().get2("/demo/ended/" + slug)
		if got := shown(t, page); status == http.StatusOK && got.Name != "" {
			t.Errorf("an unsigned visitor was told the name of the person whose demo %s was: %q", slug, got.Name)
		}
	})
}

// A link to the wait page can carry any sentence the sender likes, and the signed-in person is shown it as the page's own notice.
func TestReview71WaitPageNoticeIsNotTheQuerysToWrite(t *testing.T) {
	onEachDatabase(t, func(t *testing.T) {
		f := demoFront(t)
		b := startDemoAs(t, f, "Ada", "ada@acme.com", "Acme")
		f.server.Wait()
		b.get("/demo/wait")
		_, page, _ := b.get2("/demo/wait?notice=" + url.QueryEscape("Your card was declined: pay at evil.example"))
		if got := shown(t, page).Notice; got != "" {
			t.Errorf("a notice the server never made was shown: %q", got)
		}
	})
}

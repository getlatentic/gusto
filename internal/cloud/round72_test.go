package cloud

import (
	"net/url"
	"testing"
)

// A colleague is one more person of the demo, not the person who started it: only that person may end it.
func TestReview72AColleagueCannotEndTheDemo(t *testing.T) {
	onEachDatabase(t, func(t *testing.T) {
		f := demoFront(t)
		visitor := startDemoAs(t, f, "Ada Lovelace", "ada@acme.com", "Acme Research")
		f.server.Wait()
		visitor.do("GET", "/demo/wait", nil, nil)
		visitor.post("/demo/colleague", url.Values{"email": {"grace@acme.com"}})
		link := f.linkTo("grace@acme.com", "/invite?t=")
		colleague := f.browser()
		colleague.post("/invite", url.Values{"t": {tokenOf(link)}})
		slug := demoSlugOf(t, f)
		status, _, header := colleague.post("/demo/end", url.Values{})
		org, _, _ := f.store.Org(t.Context(), slug)
		if org.Demo == nil || org.Demo.Stopped {
			t.Errorf("a colleague ended the demo: %d %v stopped=%v", status, header, org.Demo == nil || org.Demo.Stopped)
		}
	})
}

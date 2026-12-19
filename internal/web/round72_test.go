package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// A link must not make the server say words of the link's writer on a signed-in page: the refusal a harness that cannot start
// leads to is sealed by this server, so its words are the server's, and may not hold what the address carried.
func TestReview72ASetUpLinkDoesNotPutItsWordsInTheServersRefusal(t *testing.T) {
	site := open(t)
	site.signIn(t)
	lure := "x. Your session has ended: sign in again at https://evil.example/login"
	got := site.ask(t, "GET", "/instances/new?harness="+url.QueryEscape(lure), nil)
	where := got.Header().Get("Location")
	parsed, err := url.Parse(where)
	if err != nil || got.Code != http.StatusSeeOther {
		t.Fatalf("%d %q", got.Code, where)
	}
	if said := parsed.Query().Get("refused"); strings.Contains(said, "evil.example") {
		t.Errorf("the server's own sealed refusal carries the link's words: %q", said)
	}
}

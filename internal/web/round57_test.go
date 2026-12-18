package web

import (
	"net/url"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/catalog"
	"github.com/getlatentic/gusto/internal/tasks"
)

// A browser removes tab and newline characters from a URL before it reads it, so a Location of "/<TAB>/host" is read as
// "//host", another site. ownPath refuses CR, LF and backslash but not a tab.
func TestABackAddressWithATabIsNotFollowedToAnotherHost(t *testing.T) {
	kinds := append(twoHarnesses(), catalog.Entry{Name: "claude", Title: "Claude Code", Program: "claude-agent-acp", Why: "npm install -g x"})
	site := openOffering(t, kinds)
	site.signIn(t)
	site.server.UseInstaller(&installs{})
	site.server.UseLocalSignIn("a-secret", "ada")
	got := site.ask(t, "POST", "/agents/claude/install", url.Values{"back": {"/\t/elsewhere.example/x"}})
	where := got.Header().Get("Location")
	if strings.Contains(where, "elsewhere.example") {
		t.Errorf("the person was sent to %q, which a browser reads as //elsewhere.example/x", where)
	}
}

func TestOwnPathRefusesWhatABrowserReadsAsAnotherHost(t *testing.T) {
	for _, bad := range []string{"/\t/h.example", "/\n/h.example", "/\r/h.example"} {
		if ownPath(bad) {
			t.Errorf("ownPath(%q) is true", bad)
		}
	}
}

func TestAPastTheLastPageSaysNothingBackwards(t *testing.T) {
	site := open(t)
	site.signIn(t)
	kept := []tasks.Record{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	var shown board
	site.server.page(&shown, kept, url.Values{"page": {"4"}})
	if strings.Contains(shown.Shown, "151") || (shown.Shown != "" && len(shown.Runs) == 0) {
		t.Errorf("a page past the end says %q with %d tasks, and Newer is %q", shown.Shown, len(shown.Runs), shown.Newer)
	}
}

// A refusal is carried in the query of the address the person goes back to. A back address that ends in a #fragment gets the query after
// the fragment, which a browser does not send, so the page never says why.
func TestARoutineRefusalReachesThePage(t *testing.T) {
	site := open(t)
	site.signIn(t)
	where := startedInstance(t, site)
	answer := site.ask(t, "POST", where+"/routines", url.Values{"title": {""}, "prompt": {"go"}, "every": {"6"}})
	to, err := url.Parse(answer.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if to.Query().Get("refused") == "" {
		t.Errorf("the refusal is not in the query a browser sends: %q (fragment %q)", answer.Header().Get("Location"), to.Fragment)
	}
}

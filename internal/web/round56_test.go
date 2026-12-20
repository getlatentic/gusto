package web

import (
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/catalog"
)

// A browser reads a Location of "/\host" as "//host", which is another site. ownPath refuses it; the install's back address, which
// only refuses "//", does not.
func TestAnInstallsBackAddressWithABackslashIsNotFollowedToAnotherHost(t *testing.T) {
	kinds := append(twoHarnesses(), catalog.Entry{Name: "claude", Title: "Claude Code", Program: "claude-agent-acp", Why: "npm install -g x"})
	site := openOffering(t, kinds)
	site.signIn(t)
	site.server.UseInstaller(&installs{})
	site.server.UseLocalSignIn("a-secret", "ada")
	got := site.ask(t, "POST", "/agents/claude/install", url.Values{"back": {`/\elsewhere.example/x`}})
	if where := got.Header().Get("Location"); strings.HasPrefix(where, `/\`) {
		t.Errorf("the person was sent to %q, which a browser reads as another host", where)
	}
}

// Choosing a team is a change of what the person's pages show, made by a link. The cross-origin protection lets a GET through, so a
// page of another site that sends the person to /team/business changes their team with their own cookie.
func TestAnotherSitesLinkDoesNotChangeThePersonsTeam(t *testing.T) {
	here, _ := twoTeams(t)
	admin := here.as(t, alice)
	request := httptest.NewRequest("GET", "/team/business", nil)
	request.Header.Set("Sec-Fetch-Site", "cross-site")
	request.Header.Set("Sec-Fetch-Mode", "navigate")
	request.AddCookie(admin.cookie)
	recorder := httptest.NewRecorder()
	admin.handler.ServeHTTP(recorder, request)
	for _, cookie := range recorder.Result().Cookies() {
		if cookie.Name == teamCookie {
			t.Fatalf("a request from another site changed the team to %q", cookie.Value)
		}
	}
}

// The record's page number is multiplied by the page size before it is bounded, so a number near the largest int wraps to a
// negative offset and the slice of tasks is cut from below zero.
func TestAHugePageNumberOfTheRecordIsNotAPanic(t *testing.T) {
	site := open(t)
	site.signIn(t)
	for _, path := range []string{"/app/api/jobs?page=9223372036854775807", "/jobs?page=9223372036854775807"} {
		func() {
			defer func() {
				if lost := recover(); lost != nil {
					t.Errorf("%s panicked: %v", path, lost)
				}
			}()
			if got := site.ask(t, "GET", path, nil); got.Code >= 500 {
				t.Errorf("%s answered %d", path, got.Code)
			}
		}()
	}
}

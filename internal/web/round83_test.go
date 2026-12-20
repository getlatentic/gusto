package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// A routine an admin put on a colleague's agent asks as the admin. Once they are no longer an admin they have no say in the agent,
// and its routine must not go on asking as them.
func TestReview83ARoutineOfAnAdminWhoIsNoLongerOneStillRunsOnAColleaguesAgent(t *testing.T) {
	site := open(t)
	site.server.UseAdmins([]string{"admin@example.com"})
	first := site.as(t, alice).ask(t, "POST", "/chat", url.Values{"said": {"hello"}, "harness": {"fixture"}})
	where := first.Header().Get("Location")
	if first.Code != http.StatusSeeOther || !strings.Contains(where, "/threads/") {
		t.Fatalf("alice's chat gave %d %s", first.Code, where)
	}
	id := strings.TrimPrefix(where[:strings.Index(where, "/threads/")], "/instances/")
	admin := site.as(t, "admin@example.com")
	added := admin.ask(t, "POST", "/instances/"+id+"/routines", url.Values{"title": {"Nightly"}, "prompt": {"report"}, "every": {"1"}})
	if added.Code != http.StatusSeeOther || strings.Contains(added.Header().Get("Location"), "refused=") {
		t.Skipf("an admin may not add a routine to a colleague's agent: %d %s", added.Code, added.Header().Get("Location"))
	}
	site.server.UseAdmins(nil)
	site.server.StartDueRoutines(time.Now().Add(time.Hour))
	routines, _ := site.server.instances.Routines(id)
	if len(routines) != 1 {
		t.Fatalf("routines: %d", len(routines))
	}
	if last := routines[0].Last; last != nil && last.Task != "" {
		t.Errorf("a routine of %s, who is no longer an admin, started turn %s on %s's agent", routines[0].Who, last.Task, alice)
	}
}

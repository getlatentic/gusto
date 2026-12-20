package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// The form that opens a conversation limits its title to 120 characters; the JSON API that opens one does not.
func TestReview63TheAPIBoundsAThreadTitle(t *testing.T) {
	here := withTokens(t)
	where, _ := started(t, here.as(t, alice))
	id := strings.TrimPrefix(where, "/instances/")
	secret := signInADevice(t, here, alice)
	body, _ := json.Marshal(map[string]string{"title": strings.Repeat("t", 60000)})
	r := httptest.NewRequest("POST", "/api/instances/"+id+"/threads", strings.NewReader(string(body)))
	r.Header.Set("Authorization", "Bearer "+secret)
	w := httptest.NewRecorder()
	here.handler.ServeHTTP(w, r)
	longest := 0
	for _, th := range here.server.instances.Threads(id) {
		longest = max(longest, len(th.Title))
	}
	if w.Code == http.StatusCreated || longest > 200 {
		t.Fatalf("a 60000-character title was kept by the API: %d, longest kept %d bytes", w.Code, longest)
	}
}

// At the cap of conversations the API says the agent is full, which is the caller's refusal and not a server fault.
func TestReview63TheAPIAtTheThreadCapIsNotAServerError(t *testing.T) {
	here := withTokens(t)
	where, _ := started(t, here.as(t, alice))
	id := strings.TrimPrefix(where, "/instances/")
	secret := signInADevice(t, here, alice)
	code := 0
	for i := 0; i < 520 && code < 400; i++ {
		code = here.postAs(secret, "/api/instances/"+id+"/threads", `{"title":"t"}`).Code
	}
	if code >= 500 {
		t.Fatalf("the 501st conversation was answered %d, a server fault", code)
	}
}

// A person's rooms are capped at 200 and their agents at 200; the agents they start from the catalog (each a folder and a
// first conversation) are not.
func TestReview63InstancesStartedByOnePersonAreCounted(t *testing.T) {
	site := open(t)
	site.signIn(t)
	refused := false
	started := 0
	for i := 0; i < 260 && !refused; i++ {
		answer := site.ask(t, "POST", "/instances", url.Values{"harness": {"fixture"}})
		refused = !strings.Contains(answer.Header().Get("Location"), "/threads/")
		if !refused {
			started++
		}
	}
	if !refused {
		t.Fatalf("%d agents were started by one person with no refusal", started)
	}
}

package web

import (
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/getlatentic/gusto/internal/apitoken"
	"github.com/getlatentic/gusto/internal/changelog"
	"github.com/getlatentic/gusto/internal/signing"
)

func tokenedOf(t *testing.T, here *site) *tokened {
	t.Helper()
	store, err := apitoken.Open(filepath.Join(t.TempDir(), "tokens.json"))
	if err != nil {
		t.Fatal(err)
	}
	here.server.UseTokens(store)
	ring := t.TempDir()
	key, err := signing.Generate(ring, "acme")
	if err != nil {
		t.Fatal(err)
	}
	keyring, err := signing.OpenKeyring(ring)
	if err != nil {
		t.Fatal(err)
	}
	log, err := changelog.Open(filepath.Join(t.TempDir(), "changes.jsonl"), key, keyring)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { log.Close() })
	here.server.UseKeyring(keyring)
	here.server.UseChanges(log)
	return &tokened{site: here, log: log, secrets: map[string]string{}}
}

// A room's messages are made by speak: it names the agent that answers and notes the people. The JSON API's say route
// finds a room under its owner's name and runs the one-agent path of a personal conversation on it.
func TestReview64TheAPISayInARoomIsNotARoomMessage(t *testing.T) {
	work := &roomWork{replies: map[string]string{}}
	here, id, thread := aRoom(t, work, [2]string{"Scout", "fixture"})
	secret := signInADevice(t, tokenedOf(t, here), alice)
	th := thread[strings.LastIndex(thread, "/")+1:]
	got := here.postAs(secret, "/api/instances/"+id+"/threads/"+th+"/say", `{"said":"hello"}`)
	if got.Code < 400 {
		t.Fatalf("the API took a message into a room: %d %s", got.Code, got.Body)
	}
	_ = http.StatusOK
}

// A person's agents are capped at 200 whichever page starts them; starting from an industry template skips that count.
func TestReview64TemplatesStartAtMostTheCapOfAgents(t *testing.T) {
	site := open(t)
	site.signIn(t)
	refused := false
	started := 0
	for i := 0; i < 205 && !refused; i++ {
		answer := site.ask(t, "POST", "/templates/health", url.Values{"harness": {"fixture"}})
		refused = !strings.Contains(answer.Header().Get("Location"), "/threads/")
		if !refused {
			started++
		}
	}
	if !refused {
		t.Fatalf("%d agents were started from a template by one person with no refusal", started)
	}
}

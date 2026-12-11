package proxy

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getlatentic/gusto/pkg/spend"
)

// slowModel bills each call as a provider would: a quarter of the request's bytes and 1,500 tokens for each picture as
// input, and every output token each choice was allowed, by the field a chat completion reads. It pauses long enough
// that calls sent together are answered together, and says how many it answered at once.
type slowModel struct {
	guard sync.Mutex
	now   int
	most  int
}

func (m *slowModel) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var asked struct {
		MaxTokens int `json:"max_tokens"`
		Choices   int `json:"n"`
	}
	_ = json.Unmarshal(body, &asked)
	images := strings.Count(string(body), `"type":"image_url"`)
	m.guard.Lock()
	m.now++
	m.most = max(m.most, m.now)
	m.guard.Unlock()
	time.Sleep(30 * time.Millisecond)
	m.guard.Lock()
	m.now--
	m.guard.Unlock()
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"choices":[],"usage":{"prompt_tokens":%d,"completion_tokens":%d}}`,
		len(body)/4+images*1_500, asked.MaxTokens*max(asked.Choices, 1))
}

// A cap that fits fewer calls than are sent at once is passed by at most one call's cost, however many leave together
// and whatever the call asks for: each call holds the most it can cost until it is counted. A call refused said the cap
// was spent, not merely held.
func TestCallsSentAtOnceDoNotPassACapByMoreThanOneCall(t *testing.T) {
	pictures := strings.Repeat(`{"type":"image_url","image_url":{"url":"https://example.com/a.png"}},`, 40)
	for _, each := range []struct {
		name, path, body string
		wires            []string
	}{
		{"text", "/v1/chat/completions", fmt.Sprintf(`{"model":"fixture-model","max_tokens":10000,"messages":[{"role":"user","content":%q}]}`,
			strings.Repeat("a", 40_000)), nil},
		{"many choices", "/v1/chat/completions", `{"model":"fixture-model","max_tokens":2000,"n":8,"messages":[{"role":"user","content":"hi"}]}`, nil},
		{"pictures", "/v1/chat/completions", `{"model":"fixture-model","max_tokens":10,"messages":[{"role":"user","content":[` +
			strings.TrimSuffix(pictures, ",") + `]}]}`, nil},
		{"a field the provider does not read", "/v1/responses",
			`{"model":"fixture-model","max_tokens":1,"max_output_tokens":20000,"input":"hi"}`, []string{"chat"}},
	} {
		t.Run(each.name, func(t *testing.T) {
			sendAtOnce(t, each.path, each.body, each.wires)
		})
	}
}

func sendAtOnce(t *testing.T, path, body string, wires []string) {
	const together = 8
	answering := &slowModel{}
	server := httptest.NewServer(http.HandlerFunc(answering.serve))
	t.Cleanup(server.Close)
	limit := 0.5
	ledger := spend.NewLedger(fixturePrices)
	ledger.Begin("a-job", spend.Terms{CapUSD: &limit})
	kept, tokens := t.TempDir(), NewTokens()
	proxy := New(tokens, Credentials{"": {Address: server.URL, Name: "the-platform-key", Wires: wires}},
		func(task string) (string, bool) { return filepath.Join(kept, task+".jsonl"), true }, ledger, Allowlist{})
	token, _ := tokens.Mint("a-job", "")

	start := make(chan struct{})
	var sending sync.WaitGroup
	for range together {
		sending.Add(1)
		go func() {
			defer sending.Done()
			<-start
			ask(t, proxy, "/model/"+token+path, body)
		}()
	}
	close(start)
	sending.Wait()

	spent, dearest, refused := 0.0, 0.0, 0
	for _, call := range calls(t, filepath.Join(kept, "a-job.jsonl")) {
		if call.Refused != nil {
			refused++
			if !spend.Reached(call.Refused.SpentUSD, limit) {
				t.Errorf("a call was refused with the cap not yet spent: %+v", call.Refused)
			}
			continue
		}
		if call.USD == nil {
			t.Fatalf("a call went uncounted: %+v", call)
		}
		spent += *call.USD
		dearest = max(dearest, *call.USD)
	}
	if spent > limit+dearest {
		t.Fatalf("%d calls sent at once spent $%.4f against a $%.2f cap; one call cost $%.4f", together, spent, limit, dearest)
	}
	if refused == 0 {
		t.Fatalf("no call of %d was refused, and the model answered %d at once", together, answering.most)
	}
}

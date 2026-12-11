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

// slowModel bills each call honestly, a quarter of the request's bytes as input tokens and every output token it was
// allowed, after a pause long enough that calls sent together are answered together, and says how many it answered at once.
type slowModel struct {
	guard sync.Mutex
	now   int
	most  int
}

func (m *slowModel) serve(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var asked struct {
		MaxTokens int `json:"max_tokens"`
	}
	_ = json.Unmarshal(body, &asked)
	m.guard.Lock()
	m.now++
	m.most = max(m.most, m.now)
	m.guard.Unlock()
	time.Sleep(30 * time.Millisecond)
	m.guard.Lock()
	m.now--
	m.guard.Unlock()
	w.Header().Set("Content-Type", "application/json")
	fmt.Fprintf(w, `{"choices":[],"usage":{"prompt_tokens":%d,"completion_tokens":%d}}`, len(body)/4, asked.MaxTokens)
}

// A cap that fits fewer calls than are sent at once is passed by at most one call's most, however many leave together:
// each call holds what it can cost until it is counted. A call refused said the cap was spent, not merely held.
func TestCallsSentAtOnceDoNotPassACapByMoreThanOneCall(t *testing.T) {
	const together = 8
	answering := &slowModel{}
	server := httptest.NewServer(http.HandlerFunc(answering.serve))
	t.Cleanup(server.Close)
	limit := 0.5
	ledger := spend.NewLedger(fixturePrices)
	ledger.Begin("a-job", spend.Terms{CapUSD: &limit})
	kept, tokens := t.TempDir(), NewTokens()
	proxy := New(tokens, Credentials{"": {Address: server.URL, Name: "the-platform-key"}},
		func(task string) (string, bool) { return filepath.Join(kept, task+".jsonl"), true }, ledger, Allowlist{})
	token, _ := tokens.Mint("a-job", "")
	// 40 kB of input and 10,000 output tokens: at most $0.08 + $0.10 at the fixture's prices, and $0.12 as the model bills it.
	body := fmt.Sprintf(`{"model":"fixture-model","max_tokens":10000,"messages":[{"role":"user","content":%q}]}`,
		strings.Repeat("a", 40_000))
	worstCase := float64(len(body))*2/1e6 + 10_000*10/1e6

	start := make(chan struct{})
	var sending sync.WaitGroup
	for range together {
		sending.Add(1)
		go func() {
			defer sending.Done()
			<-start
			ask(t, proxy, "/model/"+token+"/v1/chat/completions", body)
		}()
	}
	close(start)
	sending.Wait()

	spent, refused := 0.0, 0
	for _, call := range calls(t, filepath.Join(kept, "a-job.jsonl")) {
		if call.Refused != nil {
			refused++
			if !spend.Reached(call.Refused.SpentUSD, limit) {
				t.Errorf("a call was refused with the cap not yet spent: %+v", call.Refused)
			}
		}
		if call.USD != nil {
			spent += *call.USD
		}
	}
	if spent > limit+worstCase {
		t.Fatalf("%d calls sent at once spent $%.4f against a $%.2f cap; one call costs at most $%.4f", together, spent, limit, worstCase)
	}
	if answering.most < 2 || refused == 0 {
		t.Fatalf("the model answered at most %d calls at once, and %d were refused", answering.most, refused)
	}
}

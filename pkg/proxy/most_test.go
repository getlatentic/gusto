package proxy

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// The parts that cost more than their bytes are found in every wire's shape, with their types written plainly or
// escaped, and text or a source that only names them is not counted.
func TestPartsThatCostMoreThanTheirBytesAreFoundInEveryWire(t *testing.T) {
	for _, each := range []struct {
		name   string
		body   string
		tokens int64
	}{
		{"chat", `{"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"data:image/png;base64,AA"}},{"type":"file","file":{"file_id":"f"}}]}]}`,
			imageTokens + referencedTokens},
		{"responses", `{"input":[{"role":"user","content":[{"type":"input_image","image_url":"https://x/a.png"},{"type":"input_file","file_id":"f"}]}]}`,
			imageTokens + referencedTokens},
		{"messages", `{"messages":[{"role":"user","content":[{"type":"image","source":{"type":"url","url":"https://x"}},{"type":"document","source":{"type":"file","file_id":"f"}},{"type":"tool_result","content":[{"type":"image","source":{"type":"base64","data":"AA"}}]}]}]}`,
			2*imageTokens + referencedTokens},
		{"escaped", `{"messages":[{"role":"user","content":[{"type" : "image","source":{"type":"url","url":"x"}}]}]}`, imageTokens},
		{"tools the provider runs", `{"tools":[{"type":"web_search_20250305","name":"web_search"},{"type":"computer_20250124","name":"computer"},{"name":"mine","input_schema":{"type":"object"}}]}`,
			referencedTokens + builtInToolTokens},
		{"text about them", `{"messages":[{"role":"user","content":"an \"image\" of a \"type\": \"file\""}],"kind":"document"}`, 0},
	} {
		if tokens := partsIn([]byte(each.body)); tokens != each.tokens {
			t.Errorf("%s: %d tokens, want %d", each.name, tokens, each.tokens)
		}
	}
}

// A call is held to what it can be billed for: the largest output limit or thinking budget it names, for each choice it
// is billed for, under the proxy's and the provider's limits, and input its bytes do not show.
func TestACallIsHeldToWhatItCanBeBilledFor(t *testing.T) {
	for _, each := range []struct {
		body          string
		limits        []int
		input, output int64
	}{
		{`{"max_tokens":1,"max_output_tokens":20000}`, nil, 0, 20_000},
		{`{"max_tokens":1,"max_output_tokens":20000}`, []int{4096, 0}, 0, 4_096},
		{`{"max_completion_tokens":500,"n":3}`, []int{0, 8192}, 0, 1_500},
		{`{"max_tokens":1000,"n":2,"best_of":20}`, nil, 0, 20_000},
		{`{"max_tokens":1e5}`, nil, 0, 100_000},
		{`{"max_tokens":4000,"thinking":{"type":"enabled","budget_tokens":16000}}`, nil, 0, 16_000},
		{`{}`, nil, 0, unboundedOutput},
		{`{}`, []int{0, 8192}, 0, 8_192},
		{`{"previous_response_id":"resp_1","max_output_tokens":10}`, nil, referencedTokens, 10},
		{`{"tools":[{"name":"t","input_schema":{}}],"max_tokens":10}`, nil, toolPromptTokens, 10},
	} {
		asked, err := readQuestion(httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(each.body)))
		if err != nil {
			t.Fatal(err)
		}
		most := asked.most(each.limits...)
		if most.Output != each.output || most.Input != int64(len(asked.body))+each.input {
			t.Errorf("%s under %v: %+v", each.body, each.limits, most)
		}
	}
}

// Finding the parts reads a large request once, holding nothing of it.
func BenchmarkPartsInALargeRequest(b *testing.B) {
	body := []byte(`{"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"x"}}]}],"pad":[` +
		strings.Repeat(`1,`, 16<<20) + `1]}`)
	b.SetBytes(int64(len(body)))
	b.ReportAllocs()
	for b.Loop() {
		partsIn(body)
	}
}

package proxy

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// The parts that cost more than their bytes are found in every wire's shape, with their types written plainly or
// escaped, and text, a source, or a key whose value is not a string does not change what is counted after it.
func TestPartsThatCostMoreThanTheirBytesAreFoundInEveryWire(t *testing.T) {
	escapedSearch := `"` + strings.Repeat(`w`, 1) + `eb_search_preview_2025_03_11"`
	for _, each := range []struct {
		name  string
		body  string
		found parts
	}{
		{"chat", `{"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"data:image/png;base64,AA"}},{"type":"file","file":{"file_id":"f"}}]}]}`,
			parts{pictures: 1, tokens: referencedTokens}},
		{"responses", `{"input":[{"role":"user","content":[{"type":"input_image","image_url":"https://x/a.png"},{"type":"input_file","file_id":"f"}]},{"type":"item_reference","id":"msg_1"}]}`,
			parts{pictures: 1, tokens: 2 * referencedTokens}},
		{"messages", `{"messages":[{"role":"user","content":[{"type":"image","source":{"type":"url","url":"https://x"}},{"type":"document","source":{"type":"file","file_id":"f"}},{"type":"tool_result","content":[{"type":"image","source":{"type":"base64","data":"AA"}}]}]}]}`,
			parts{pictures: 2, tokens: referencedTokens}},
		{"escaped", `{"messages":[{"role":"user","content":[{"type" : "image","source":{"type":"url","url":"x"}}]}]}`, parts{pictures: 1}},
		{"a long type escaped", `{"tools":[{"type":` + strings.ReplaceAll(escapedSearch, "_", `_`) + `}]}`, parts{tokens: referencedTokens}},
		{"a source that is not an object", `{"messages":[{"role":"assistant","content":[{"type":"tool_use","input":{"source":null,"n":{"type":"x"}}}]},` +
			`{"role":"user","content":[{"type":"document","source":{"type":"file","file_id":"f"}},{"type":"image","source":{"type":"url","url":"x"}}]}]}`,
			parts{pictures: 1, tokens: referencedTokens}},
		{"a type that is not a string", `{"a":{"type":1,"b":{"type":"image"}}}`, parts{pictures: 1}},
		{"tools the provider runs", `{"tools":[{"type":"web_search_20250305","name":"web_search"},{"type":"computer_20250124","name":"computer"},{"type":"mcp","server_url":"x"},{"name":"mine","input_schema":{"type":"object"}}]}`,
			parts{tokens: 2*referencedTokens + builtInToolTokens}},
		{"text about them", `{"messages":[{"role":"user","content":"an \"image\" of a \"type\": \"file\""}],"kind":"document"}`, parts{}},
	} {
		if found := partsIn([]byte(each.body)); found != each.found {
			t.Errorf("%s: %+v, want %+v", each.name, found, each.found)
		}
	}
}

// A call is held to what it can be billed for: the largest output limit or thinking budget it names, for each choice it
// is billed for, under the proxy's limit, any prediction, and input its bytes do not show.
func TestACallIsHeldToWhatItCanBeBilledFor(t *testing.T) {
	for _, each := range []struct {
		body          string
		limit         int
		input, output int64
	}{
		{`{"max_tokens":1,"max_output_tokens":20000}`, 0, 0, 20_000},
		{`{"max_tokens":1,"max_output_tokens":20000}`, 4096, 0, 4_096},
		{`{"max_completion_tokens":500,"n":3}`, 0, 0, 1_500},
		{`{"max_tokens":1000,"n":"64"}`, 0, 0, 64_000},
		{`{"max_tokens":1000,"n":2,"best_of":20}`, 0, 0, 20_000},
		{`{"max_tokens":1e5}`, 0, 0, 100_000},
		{`{"max_tokens":4000,"thinking":{"type":"enabled","budget_tokens":16000}}`, 0, 0, 16_000},
		{`{"max_tokens":10,"prediction":{"type":"content","content":"0123456789"}}`, 0, 0, 10 + int64(len(`{"type":"content","content":"0123456789"}`))},
		{`{}`, 0, 0, unboundedOutput},
		{`{}`, 8192, 0, 8_192},
		{`{"previous_response_id":"resp_1","max_output_tokens":10}`, 0, referencedTokens, 10},
		{`{"prompt":{"id":"pmpt_1"},"max_output_tokens":10}`, 0, referencedTokens, 10},
		{`{"prompt":"say hi","max_tokens":10}`, 0, 0, 10},
		{`{"mcp_servers":[{"type":"url","url":"x"}],"max_tokens":10}`, 0, referencedTokens + 0, 10},
		{`{"tools":[{"name":"t","input_schema":{}}],"max_tokens":10}`, 0, toolPromptTokens, 10},
		{`{"functions":[{"name":"t"}],"max_tokens":10}`, 0, toolPromptTokens, 10},
	} {
		asked, err := readQuestion(httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(each.body)))
		if err != nil {
			t.Fatal(err)
		}
		most := asked.ask(Credential{MaxOutput: 1}, each.limit).Most
		if most.Output != each.output || most.Input != int64(len(asked.body))+each.input {
			t.Errorf("%s under %d: %+v", each.body, each.limit, most)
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

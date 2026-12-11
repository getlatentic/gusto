package proxy

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// Pictures and files are counted in every wire's shape, and text that only mentions them is not.
func TestPicturesAndFilesAreCountedInEveryWire(t *testing.T) {
	for _, each := range []struct {
		name          string
		body          string
		images, files int
	}{
		{"chat", `{"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"data:image/png;base64,AA"}},{"type":"file","file":{"file_id":"f"}}]}]}`, 1, 1},
		{"responses", `{"input":[{"role":"user","content":[{"type":"input_image","image_url":"https://x/a.png"},{"type":"input_file","file_id":"f"}]}]}`, 1, 1},
		{"messages", `{"messages":[{"role":"user","content":[{"type":"image","source":{"type":"url","url":"https://x"}},{"type":"document","source":{"type":"file","file_id":"f"}},{"type":"tool_result","content":[{"type":"image","source":{"type":"base64","data":"AA"}}]}]}]}`, 2, 1},
		{"text about them", `{"messages":[{"role":"user","content":"an image of a file in a document"}]}`, 0, 0},
	} {
		images, files := mediaIn([]byte(each.body))
		if images != each.images || files != each.files {
			t.Errorf("%s: %d pictures and %d files", each.name, images, files)
		}
	}
}

// The output a call is held to is the largest limit it names in any field, under the proxy's and the provider's, for
// each choice it asks for.
func TestTheOutputHeldIsTheLargestFieldForEachChoice(t *testing.T) {
	for _, each := range []struct {
		body   string
		limits []int
		output int64
	}{
		{`{"max_tokens":1,"max_output_tokens":20000}`, nil, 20_000},
		{`{"max_tokens":1,"max_output_tokens":20000}`, []int{4096, 0}, 4_096},
		{`{"max_completion_tokens":500,"n":3}`, []int{0, 8192}, 1_500},
		{`{}`, nil, unboundedOutput},
		{`{}`, []int{0, 8192}, 8_192},
	} {
		asked, err := readQuestion(httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(each.body)))
		if err != nil {
			t.Fatal(err)
		}
		if most := asked.most(each.limits...); most.Output != each.output {
			t.Errorf("%s under %v: %d", each.body, each.limits, most.Output)
		}
	}
}

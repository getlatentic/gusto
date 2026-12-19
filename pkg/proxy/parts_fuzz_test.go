package proxy

import (
	"encoding/json"
	"testing"
)

// partsByParsing counts parts the slow and plain way, by reading the whole request.
func partsByParsing(node any, found *parts) {
	switch value := node.(type) {
	case map[string]any:
		if kind, ok := value["type"].(string); ok && len(kind) <= 64 {
			found.add(kind)
		}
		for key, child := range value {
			if key != "source" {
				partsByParsing(child, found)
			}
		}
	case []any:
		for _, child := range value {
			partsByParsing(child, found)
		}
	}
}

// Whatever request a container sends, the scan finds at least the parts a full reading finds. It can find more: a key
// written twice is read once by a parser and twice by the scan, which holds more, never less.
func FuzzPartsInFindsWhatAFullReadingFinds(f *testing.F) {
	for _, seed := range []string{
		`{"messages":[{"content":[{"type":"image","source":{"type":"file"}},{"type":"document"}]}]}`,
		`{"input":{"source":null,"x":{"type":"image"}},"y":[{"type":"input_file"}]}`,
		`{"type":"image","source":[{"type":"file"}],"z":{"type":"file"}}`,
		`[{"type":"image_url"},{"type":["image"]},{"type":{"type":"image"}}]`,
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, body string) {
		var tree any
		if json.Unmarshal([]byte(body), &tree) != nil {
			return
		}
		var want parts
		partsByParsing(tree, &want)
		if got := partsIn([]byte(body)); got.pictures < want.pictures || got.tokens < want.tokens {
			t.Errorf("%s: scanned %+v, parsed %+v", body, got, want)
		}
	})
}

package audit

import (
	"strings"
	"testing"
)

// A pattern that hides a card number hides it wherever the file writes it, a JSON number included.
func TestReview84PatternReachesJSONNumbers(t *testing.T) {
	s := scrubberFor(Redact{Patterns: []Pattern{{Name: "card", Match: `\d{16}`}}})
	for _, name := range []string{"out/a.json", "out/a.jsonl"} {
		got, rules := s.file(name, []byte(`{"card": 4111111111111111, "note": "x"}`+"\n"))
		if strings.Contains(string(got), "4111111111111111") || len(rules) == 0 {
			t.Errorf("%s: the card number is still in the export: %s (rules %v)", name, got, rules)
		}
	}
}

package cloud

import (
	"strings"
	"testing"
)

// The demo form's name box allows 80 characters (maxLength counts characters); a 41-letter Cyrillic name is 82 bytes.
func TestReview60DemoNameLimitCountsCharactersNotBytes(t *testing.T) {
	onEachDatabase(t, func(t *testing.T) {
		s, _ := clocked(t, demoSet)
		name := strings.Repeat("Ж", 41)
		if _, _, err := s.StartDemo(t.Context(), name, "ada@acme.com", "Acme"); err != nil {
			t.Fatalf("a name of 41 characters, which the form accepts, was refused: %v", err)
		}
	})
}

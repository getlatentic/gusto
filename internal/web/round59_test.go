package web

import (
	"strings"
	"testing"
	"time"

	"github.com/getlatentic/gusto/pkg/spend"
)

// One of anything is said in the singular.
func TestReview59OneByteIsSaidInTheSingular(t *testing.T) {
	for name, got := range map[string]string{
		"measure(1)":  measure(1),
		"homeSize(1)": homeSize(1),
	} {
		if got != "1 byte" {
			t.Errorf("%s = %q, want \"1 byte\"", name, got)
		}
	}
}

func TestReview59OneCallIsSaidInTheSingular(t *testing.T) {
	cost := costOfRun(run{Metered: true, Spent: spend.Tally{Calls: 1, Unmeasured: 1, InputTokens: 5}})
	if cost == nil || cost.Title != "1 call, and no price for this model" {
		t.Errorf("run title = %+v", cost)
	}
	days := daysOf(spend.Report{Month: "2026-01", Days: []spend.Line{{Name: "2026-01-01", Tally: spend.Tally{Calls: 1}}}},
		"money", time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC))
	if len(days) != 1 || !strings.Contains(days[0].Says, ", 1 call, ") {
		t.Errorf("day says %+v", days)
	}
}

// The new-folder box allows 80 characters (maxLength={80}); the server counts bytes, so a 30-character Chinese name is refused
// with "one plain word or phrase".
func TestReview59FolderNameLimitIsInCharactersNotBytes(t *testing.T) {
	for _, name := range []string{strings.Repeat("文", 30), strings.Repeat("é", 60)} {
		if !plainFolderName(name) {
			t.Errorf("a folder named with %d characters (%d bytes) is refused", len([]rune(name)), len(name))
		}
	}
}

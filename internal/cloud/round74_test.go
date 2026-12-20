package cloud

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// A visitor's name may be 80 characters of any kind; the notice cuts it at 200 bytes, which can fall inside a character and leaves a
// subject that is not valid UTF-8.
func TestReview74DemoNoticeLineIsValidUTF8(t *testing.T) {
	name := strings.Repeat("\u20ac", 80)
	if line := oneLine(name); !utf8.ValidString(line) {
		t.Fatalf("the subject part is not valid UTF-8: %q", line[len(line)-6:])
	}
}

package web

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// A name holding U+FFFD matches a text whose byte cut falls inside a rune, because EqualFold reads a cut-off rune as U+FFFD.
func TestReview74MentionNeverEndsInsideARune(t *testing.T) {
	text := "hi @\u212a\u00e9 there" // KELVIN SIGN (3 bytes) then e-acute
	names := []string{"k\ufffd"}
	for _, found := range mentionSpans(text, names) {
		if !utf8.ValidString(text[found.start:found.end]) || !utf8.ValidString(text[found.end:]) {
			t.Fatalf("mention %q ends inside a rune: %q | %q", found.name, text[found.start:found.end], text[found.end:])
		}
	}
	if shown := mentionsIn(text, names); !utf8.ValidString(shown) {
		t.Fatalf("highlighted message is not valid UTF-8: %q", shown)
	}
}

// A demo visitor's name may be 80 characters (StartDemo), but only 136 bytes after an @ are kept to look for mentions of a person in an agent's reply.
func TestReview74LongVisitorNameIsStillMentionedInAReply(t *testing.T) {
	name := strings.Repeat("\u044f", 80)
	reply := "Thanks @" + name + " for waiting"
	if !mentionsPerson(reply, name) {
		t.Fatal("control: the full reply should mention the person")
	}
	if !mentionsPerson(mentionsOf(reply), name) {
		t.Fatalf("the kept text %q no longer mentions an 80-character name", mentionsOf(reply))
	}
}

// strings.EqualFold says "Kay" and "Kay" with a KELVIN SIGN are one name, and the page's own highlighting does too, but the text is cut
// at len(name) bytes, so a text whose letters take other room than the name's is never found: highlighted, and the agent is not told.
func TestReview74MentionFoldingToAnotherByteLengthIsFound(t *testing.T) {
	for _, tc := range []struct{ name, text string }{
		{"\u212aay", "@Kay hello"},
		{"Kay", "@\u212aay hello"},
		{"\u2126mega", "@\u03c9mega hello"},
		{"\u017fcout", "@Scout hello"},
	} {
		if strings.EqualFold(tc.name, tc.text[1:strings.IndexByte(tc.text, ' ')]) && len(mentionSpans(tc.text, []string{tc.name})) != 1 {
			t.Errorf("%q names %q (EqualFold agrees) but mentionSpans does not find it", tc.text, tc.name)
		}
	}
}

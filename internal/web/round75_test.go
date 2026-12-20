package web

import (
	"strings"
	"testing"
)

// A reply is read up to 40 KB. Each "@ " that starts a word keeps 324 bytes after it, so a reply of "@ a @ a ..." is kept ~80 times over,
// and replyNotes holds up to 20000 of them.
func TestReview75MentionsKeptIsBoundedByTheReply(t *testing.T) {
	reply := strings.Repeat("@ a ", 40*1024/4)
	kept := mentionsOf(reply)
	held := 0
	for range 40 { // forty turns of a conversation
		held += len(mentionsOf(reply))
	}
	t.Logf("reply %d bytes, kept %d bytes (%dx); 40 turns hold %d MB, 20000 turns would hold %d GB",
		len(reply), len(kept), len(kept)/len(reply), held>>20, (len(kept)*20000)>>30)
	if len(kept) > 4*len(reply) {
		t.Fatalf("a %d byte reply keeps %d bytes", len(reply), len(kept))
	}
}

// "@Ada Lovelace" is not also "@Ada": the longest name wins. Longest is read in bytes, so a short name written in wide letters (two
// KELVIN SIGNs, six bytes, two letters) outranks a longer one written in narrow ones ("kk b", four bytes, four letters).
func TestReview75LongestNameWinsInLettersNotBytes(t *testing.T) {
	names := []string{"\u212a\u212a", "kk b"}
	found := mentionSpans("hi @kk b", names)
	if len(found) != 1 || found[0].name != "kk b" {
		t.Fatalf("the longest name is %q, but the mention found is %+v", "kk b", found)
	}
}

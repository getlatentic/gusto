package web

import (
	"strings"
	"testing"
)

// A demo visitor's name may be 80 letters of four bytes (Deseret). Read in the reply, "@<name>" followed by another such letter is no
// mention, because the letter continues the word; in what mentionsOf keeps, the reach cuts that letter off and the mention appears.
func TestReview76KeptMentionAgreesWithTheWholeReply(t *testing.T) {
	name := strings.Repeat("\U00010400", 80)
	reply := "thanks @" + name + "\U00010400 bye"
	if mentionsPerson(reply, name) {
		t.Fatal("control: the whole reply does not mention the name")
	}
	if mentionsPerson(mentionsOf(reply), name) {
		t.Fatalf("the kept text mentions %d-letter name though the reply does not", 80)
	}
}

package web

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

// kelvinLine is a line the agent writes: two Kelvin signs (3 bytes each, lower-cased to the 1-byte "k") then " @ bob". The word
// joiner put after the @ keeps "@bob" out of the text, but mentionSpans compares names in strings.ToLower(text) at offsets taken
// from text, and the Kelvin signs shift the lower-cased text 4 bytes left, past the word joiner and the space, onto "bob".
const kelvinLine = "KK @ bob"

func TestAMentionIsFoundWhereCaseFoldingChangesLengths(t *testing.T) {
	shown := lineComment{file: "plan.md", quote: kelvinLine, words: "is this true?", line: 1}.shownMessage()
	if mentionsPerson(shown, "bob") {
		t.Errorf("the message as the room shows it mentions bob: %q", shown)
	}
}

// Through the room: Scout writes the line, alice comments on it with words that mention nobody, and bob is told the room has a
// message for him.
func TestAQuotedKelvinLineNotifiesNobody(t *testing.T) {
	work := &roomWork{patch: "diff --git a/plan.md b/plan.md\nnew file mode 100644\n--- /dev/null\n+++ b/plan.md\n@@ -0,0 +1 @@\n+" + kelvinLine + "\n"}
	site, id, thread := aRoomWithBob(t, work)
	mine, his := site.as(t, alice), site.as(t, bob)
	mine.ask(t, "POST", thread+"/say", url.Values{"said": {"write the plan"}})
	work.waitTurns(t, site, 1)
	turns := site.server.instances.Latest(id).Turns
	his.conversation(t, thread)
	time.Sleep(1100 * time.Millisecond)
	sent := mine.ask(t, "POST", thread+"/changes/"+turns[len(turns)-1]+"/comment", commentForm("plan.md", kelvinLine, "is this true?"))
	if where := sent.Header().Get("Location"); strings.Contains(where, "refused") {
		t.Fatalf("the comment was refused: %s", where)
	}
	work.waitTurns(t, site, 2)
	if rail := shellOf(t, his).Rail; rail.ForYou != 0 {
		t.Errorf("bob is told %d message is for him, though only the agent's line named him", rail.ForYou)
	}
}

// The same shift the other way: the person's own "@bob" in the comment's words is not seen when the agent's file name holds Kelvin
// signs, so bob, whom alice did mean to tell, is not told.
func TestAKelvinFileNameKeepsThePersonsOwnMention(t *testing.T) {
	shown := lineComment{file: "KK.md", quote: "x", words: "@bob please check", line: 1}.shownMessage()
	if !mentionsPerson(shown, "bob") {
		t.Errorf("alice's own @bob is not seen in %q", shown)
	}
}

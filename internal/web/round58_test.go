package web

import "testing"

// The room reads "@Scout" as a mention only when no word character or @ follows the name, so an address is not one.
func TestReview58ServerDoesNotReadAnAddressAsAMention(t *testing.T) {
	if got := mentionSpans("write to @Scout@example.com", []string{"Scout"}); len(got) != 0 {
		t.Fatalf("an address was read as a mention: %v", got)
	}
}

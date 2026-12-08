package harness

import "testing"

func TestAToolCallsOutcomeIsReadFromWhatTheAgentSaid(t *testing.T) {
	for _, tc := range []struct {
		said          any
		ended, failed bool
	}{
		{"failed", true, true},
		{"completed", true, false},
		{"in_progress", false, false},
		{"pending", false, false},
		{true, true, true},
		{false, true, false},
		{nil, false, false},
	} {
		ended, failed := Outcome(tc.said)
		if ended != tc.ended || failed != tc.failed {
			t.Errorf("%v: ended %v failed %v, want %v %v", tc.said, ended, failed, tc.ended, tc.failed)
		}
	}
}

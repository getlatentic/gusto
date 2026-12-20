package web

import (
	"net/url"
	"strings"
	"testing"
)

// "NaN" parses as a float and fails neither of the range checks, so it is taken as an allowance. A room that keeps it cannot be
// written as JSON, and no spend is ever over it.
func TestAnAllowanceThatIsNotANumberIsRefused(t *testing.T) {
	for _, bad := range []string{"NaN", "nan", "$NaN"} {
		got, err := allowanceOf(bad)
		if err == nil {
			t.Errorf("%q was taken as an allowance: %v", bad, *got)
		}
	}
}

// An allowance typed as NaN gets past the allowance's own check and is refused only by the JSON encoder that writes the room, so the
// person is told "json: unsupported value: NaN" and not what an allowance is.
func TestANaNAllowanceIsRefusedInTheAllowancesWords(t *testing.T) {
	site, id, _ := aRoom(t, &roomWork{}, [2]string{"Scout", "fixture"})
	atlas := aCrewAgent(t, site, alice, "Atlas", "fixture")
	answer := site.as(t, alice).ask(t, "POST", "/rooms/"+id+"/members/add", url.Values{"agent": {atlas.ID}, "allowance": {"NaN"}})
	if why := refusedTo(t, answer.Header().Get("Location")); !strings.Contains(why, "an allowance is dollars a month") {
		t.Errorf("the person was told %q", why)
	}
}

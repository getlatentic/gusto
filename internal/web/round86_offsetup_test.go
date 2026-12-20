package web

import (
	"net/url"
	"testing"

	"github.com/getlatentic/gusto/internal/setup"
)

// A skill set an administrator has not turned on is "not offered, and no task starts with it". A person making an agent must not be
// able to give the agent one by naming it.
func TestAnAgentIsNotGivenASkillSetThatIsOff(t *testing.T) {
	site := openOffering(t, twoHarnesses())
	if err := site.server.setups.Save(setup.Setup{Name: "draft-legal", Off: true}, nil); err != nil {
		t.Fatal(err)
	}
	mine := site.as(t, alice)
	mine.ask(t, "POST", "/members/agents", url.Values{"name": {"Atlas"}, "harness": {"other"}, "model": {"platform/test-model"}, "setup": {"draft-legal"}})
	for _, each := range site.server.crew.List() {
		if each.Setup == "draft-legal" {
			t.Fatalf("agent %s was given the skill set %q, which is off: every turn it takes would fail to start", each.Name, each.Setup)
		}
	}
}

// What an administrator wrote in a skill set that is not on is for administrators to read: a person who names the set must not be
// shown its skills on the agent's page.
func TestAnAgentPageDoesNotShowTheSkillsOfASetThatIsOff(t *testing.T) {
	site := openOffering(t, twoHarnesses())
	if err := site.server.setups.Save(setup.Setup{Name: "draft-legal", Off: true}, nil); err != nil {
		t.Fatal(err)
	}
	if err := site.server.setups.Write("draft-legal", setup.Skill{Name: "secret-playbook", Description: "unreleased playbook", Body: "text"}); err != nil {
		t.Fatal(err)
	}
	mine := site.as(t, alice)
	member := aCrewAgent(t, site, alice, "Atlas", "other")
	mine.ask(t, "POST", "/members/agents/"+member.ID, url.Values{"setup": {"draft-legal"}})
	page := site.as(t, bob).members(t, "/members/agents/"+member.ID)
	if page.Skills != nil && len(page.Skills.Skills) > 0 {
		t.Fatalf("a person was shown the skills of a set that is off: %+v", page.Skills.Skills)
	}
}

package web

import (
	"net/http"
	"testing"

	"github.com/getlatentic/gusto/pkg/task"
)

// A task sent to POST /api/jobs is not a turn of anybody's conversation: the server alone says which instance's folder a turn
// mounts and which room's folder a room turn writes back to. The sender's session, agent and person fields are not kept.
func TestASentTaskDoesNotNameAnInstanceToMount(t *testing.T) {
	site := onlyBuiltIn(t)
	site.signIn(t)
	instance := startedInstance(t, site)
	id := instance[len("/instances/"):]
	spec := aSpec()
	spec.Session, spec.Thread, spec.Agent, spec.Person = id, "1", "a1", "somebody@example.com"
	code, answer := site.send(t, password, Submission{Spec: spec})
	if code != http.StatusCreated {
		t.Fatalf("code %d: %+v", code, answer)
	}
	record, _ := site.index.Get(answer.ID)
	stored, err := task.Read(record.Dir(site.index.Root()))
	if err != nil {
		t.Fatal(err)
	}
	if stored.Session != "" || stored.Agent != "" || stored.Person != "" {
		t.Fatalf("a sent task keeps session %q, agent %q, person %q of the sender's choosing", stored.Session, stored.Agent, stored.Person)
	}
}

// A sent task whose time or turn budget is a number nothing can run under is refused at the door, as a negative money cap is:
// a negative number of seconds ends the run before it starts, and one past what a duration holds wraps to a negative one.
func TestASentTaskWithABudgetNothingCanRunUnderIsRefused(t *testing.T) {
	for name, budget := range map[string]task.Budget{
		"negative seconds":        {Seconds: -1},
		"seconds past a duration": {Seconds: 1 << 40},
		"negative turns":          {Turns: -5},
	} {
		site := onlyBuiltIn(t)
		spec := aSpec()
		spec.Budget = budget
		if code, answer := site.send(t, password, Submission{Spec: spec}); code != http.StatusBadRequest {
			t.Errorf("%s: the task was answered %d (%+v), not refused", name, code, answer)
		}
	}
}

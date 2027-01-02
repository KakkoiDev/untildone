package worker

import (
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// The yes of the person (--accept) takes the mark "a guess of the model" from a repaired case: it is no example of theirs for that.
func TestTheExampleBesideTheRulesIsNoCaseOfTheModelAlsoWhenItWasAccepted(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Write show.py"}, {Text: RulesBroken + "\n- each once (rule-1.sh)"}}, nil)
	first, repair := w.state.Steps[0], w.state.Steps[1]
	first.Check, first.CheckFrom, first.Status = sameAs("bash example.sh", "example.out"), "user", "done"
	repair.Check, repair.CheckFrom, repair.Added, repair.Suspected = sameAs("bash rule-1.sh", "rule-1.out"), "model", true, true
	for _, accepted := range []bool{false, true} {
		if accepted {
			TakeUp(repair, "", repair.Check)
		}
		repair.Status = "done"
		if step, command := w.provenRun(); step != first || command != "bash example.sh" {
			t.Errorf("accepted %v: %s", accepted, command)
		}
	}
}

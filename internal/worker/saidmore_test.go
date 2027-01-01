package worker

import (
	"slices"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// Words of the person forget what was tried, and not what was never tried.
func TestRulesThatWereLeftStayWhenThePersonSaysMore(t *testing.T) {
	left := turnNotCome + " (the time for it was over): 1 of the 4 rules in the task: four"
	state := &task.State{RulesTried: true, RulesLeft: []string{"four"}, Unsure: "1 rule of the task was not tried to the end", Looked: []string{"3 of the 4 rules in the task", left}}
	RulesOfBefore(state)
	if !state.RulesTried || !slices.Equal(state.RulesLeft, []string{"four"}) || state.Unsure != "" || !slices.Equal(state.Looked, []string{left}) {
		t.Errorf("%+v", state)
	}
	state = &task.State{RulesTried: true, Looked: []string{notTried + "the run was interrupted there twice"}}
	if RulesOfBefore(state); state.RulesTried || len(state.Looked) != 0 {
		t.Errorf("%+v", state)
	}
	state = &task.State{RulesTried: true, Looked: []string{"4 of the 4 rules in the task"}}
	if RulesOfBefore(state); !state.RulesTried || len(state.Looked) != 0 {
		t.Errorf("%+v", state)
	}
}

func TestACaseKnowsWhatThePersonSaidSince(t *testing.T) {
	w := &Worker{state: &task.State{Goal: "Print it.", Steps: []*task.Step{{Text: "one"}, {Text: "a case", Added: true, Suspected: true}}}}
	if got := w.goalNow(); got != "Print it." {
		t.Errorf("%q", got)
	}
	w.state.Steps = append(w.state.Steps, &task.Step{Text: "no decimals", Added: true}, &task.Step{Text: "two", Said: "the newest first"})
	if got := w.goalNow(); !strings.HasPrefix(got, "Print it.\n") || !strings.HasSuffix(got, "- no decimals\n- the newest first") {
		t.Errorf("%q", got)
	}
}

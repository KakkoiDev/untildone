package cli

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// reportOf is the report of a run that has ended in this state.
func reportOf(t *testing.T, change func(*task.State)) string {
	store, err := task.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store.Create("g", nil, nil, task.Config{})
	change(store.State)
	return report(store, false)
}

func says(t *testing.T, text string, want, never []string) {
	t.Helper()
	for _, one := range want {
		if !strings.Contains(text, one) {
			t.Errorf("missing %q in\n%s", one, text)
		}
	}
	for _, one := range never {
		if strings.Contains(text, one) {
			t.Errorf("%q is not true in\n%s", one, text)
		}
	}
}

func TestAStepWithoutACheckHasNoCheckThatDoesNotPass(t *testing.T) {
	alone := reportOf(t, func(s *task.State) {
		s.Status, s.Steps = "finished", []*task.Step{{ID: 1, Text: "tidy", CheckFrom: "none", Status: "settled", Turns: 3, Attempts: 1}}
	})
	says(t, alone, []string{"FAILED: step 1 has no check and was not finished.", "[~] = worked on, but never said to be done"},
		[]string{"does not pass", "the check does not pass"})
	both := reportOf(t, func(s *task.State) {
		s.Status, s.Steps = "finished", []*task.Step{{ID: 1, Text: "tidy", CheckFrom: "none", Status: "settled", Turns: 3},
			{ID: 2, Text: "make", Check: "false", CheckFrom: "user", Status: "settled", Turns: 3}}
	})
	says(t, both, []string{"FAILED: step 2 does not pass its check, and step 1 has no check and was not finished.",
		"[~] = worked on, but never said to be done", "[~] = worked on and finished, but the check does not pass"}, nil)
}

func TestAllStepsDoneAndTheLastRoundLeftOut(t *testing.T) {
	text := reportOf(t, func(s *task.State) {
		s.Status, s.Why = "finished", "the worker crashed on the last round of checks again and again, so that round was left out"
		s.Steps = []*task.Step{{ID: 1, Text: "make", Check: "true", CheckFrom: "user", Status: "done", Turns: 1, Attempts: 1}}
	})
	says(t, text, []string{"FAILED: every step is done, but the last round, in which every check is run once more, did not come to its end.",
		"WHAT WENT WRONG\n  No step is open."}, []string{"does not pass"})
}

func TestAStepThatWasCheckedIsNotCalledTickedAndUnchecked(t *testing.T) {
	text := reportOf(t, func(s *task.State) {
		s.Status, s.Steps = "done", []*task.Step{{ID: 1, Text: "mine", Check: "true", CheckFrom: "user", Status: "done", Ticked: true, Turns: 1, Attempts: 1}}
	})
	says(t, text, []string{"SUCCESS:"}, []string{"ticked by you, not checked"})
}

func TestAServerThatAnsweredIsNotSaidNotToHaveAnswered(t *testing.T) {
	for _, trouble := range []string{"the model server answers, but fails every request: HTTP 500", "the model server refuses every prompt as too long: x",
		"no model server answers at http://127.0.0.1:9/v1"} {
		text := reportOf(t, func(s *task.State) {
			s.Status, s.Trouble, s.Steps = "incomplete", trouble, []*task.Step{{ID: 1, Text: "make", Check: "true", CheckFrom: "user", Status: "todo"}}
		})
		answered := !strings.HasPrefix(trouble, "no model server")
		says(t, text, []string{"--url ADDRESS"}, nil)
		if strings.Contains(text, "did not answer") == answered {
			t.Errorf("%s:\n%s", trouble, text)
		}
	}
}

// Real: a SUCCESS that still said "but the program replaces sequentially", which was so until the repair.
func TestACaseThatWasRepairedIsSaidToBeRepaired(t *testing.T) {
	saw := "2 of the 2 rules in the task, each with a case that the model thought up: each once (rule-1.sh): but the program prints it twice; sorted (rule-2.sh): but it is not"
	for status, want := range map[string]string{"done": "but it is not. Repaired since, and right now: rule-1.sh", "settled": "but it is not\n"} {
		text := reportOf(t, func(s *task.State) {
			s.Status, s.Looked = "finished", []string{saw}
			s.Steps = []*task.Step{{ID: 1, Text: "make", Check: "bash try.sh | grep a", CheckFrom: "user", Status: "done", Turns: 1, Attempts: 1},
				{ID: 2, Text: "repair", Check: "bash rule-1.sh | diff - rule-1.out", CheckFrom: "model", Status: status, Suspected: true, Turns: 1, Attempts: 1},
				{ID: 3, Text: "repair", Check: "bash rule-2.sh | diff - rule-2.out", CheckFrom: "model", Status: "settled", Suspected: true, Turns: 1, Attempts: 1}}
		})
		says(t, text, []string{want}, nil)
	}
}

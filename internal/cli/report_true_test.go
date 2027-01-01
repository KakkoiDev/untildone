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

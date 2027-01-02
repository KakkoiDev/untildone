package cli

import (
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// Found with a task of 110,000 characters: the worker broke off on it each time it was started, the step was given up after 0 turns, and the
// report said "[~] = worked on and finished, but the check does not pass: the model's best version was kept". Nobody had worked on it.
func TestAStepThatNobodyWorkedOnIsNotSaidToBeWorkedOn(t *testing.T) {
	text := reportOf(t, func(s *task.State) {
		s.Status, s.Steps = "finished", []*task.Step{{ID: 1, Text: "make", Check: "grep -q ok out.txt", CheckFrom: "user", Status: "settled"}}
	})
	says(t, text, []string{"FAILED: step 1 does not pass its check.", "[~] = the check does not pass; nothing was changed for it, because the work on it never began", "Its check does not pass."},
		[]string{"worked on and finished", "best version was kept"})
	// One that was worked on is said as before, and so is one without a check.
	text = reportOf(t, func(s *task.State) {
		s.Status, s.Steps = "finished", []*task.Step{{ID: 1, Text: "make", Check: "grep -q ok out.txt", CheckFrom: "user", Status: "settled", Turns: 3, Attempts: 1},
			{ID: 2, Text: "tidy", CheckFrom: "none", Status: "settled"}}
	})
	says(t, text, []string{"[~] = worked on and finished, but the check does not pass: the model's best version was kept", "[~] = worked on, but never said to be done"},
		[]string{"nothing was changed for it"})
}

package worker

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// TestWhatTheStepHasToChangeIsNotToBeLeftAsItIs: a finished step made the file that this one names, or has to repair.
func TestWhatTheStepHasToChangeIsNotToBeLeftAsItIs(t *testing.T) {
	for _, c := range []struct {
		text      string
		suspected bool
		leave     bool
	}{
		{"Add the command late to library.py", false, false},
		{"These rules do not hold yet. Repair the program", true, false},
		{"Write rules.py", false, true},
	} {
		w := loop(t, task.Item{Text: "Write library.py", Check: "true"}, task.Item{Text: c.text, Check: "false"})
		putFiles(t, w, map[string]string{"library.py": "a = 1\n"})
		step := w.state.Steps[1]
		w.state.Steps[0].Status, w.state.Steps[0].Creates = "done", []string{"library.py"}
		if step.Creates = []string{"rules.py"}; c.suspected {
			step.Suspected, step.Creates = true, []string{"library.py"}
		}
		said := w.brief(step, "named")(nil, 9000)
		if leave := strings.Contains(said, "ALREADY FINISHED (leave it as it is)"); leave != c.leave || !strings.Contains(said, "ALREADY FINISHED (") {
			t.Errorf("%s: %s", c.text, said)
		}
		t.Setenv("UNTILDONE_WITHOUT", "not-as-it-is")
		if said := w.brief(step, "named")(nil, 9000); !strings.Contains(said, "ALREADY FINISHED (leave it as it is)") {
			t.Errorf("the rule is off, and it changes the brief: %s", said)
		}
		t.Setenv("UNTILDONE_WITHOUT", "")
	}
}

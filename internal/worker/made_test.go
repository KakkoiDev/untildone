package worker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func TestTheLastStepOfAPlanWantsTheProgramThatTheTaskStarts(t *testing.T) {
	const goal = "`python3 sum.py FILE` prints the sum. `python3 sum.py ghost.py` says that it is not there."
	for _, c := range []struct {
		goal, first, last, without, want string
	}{
		{goal, "Write notes", "Check the numbers", "", "sum.py"},
		{goal, "Write notes", "Check the numbers", "last-starts", ""},
		{"`python sum.py FILE` prints the sum.", "Write notes", "Check the numbers", "", "sum.py"},
		{"Sum.", "Make `python3 sum.py FILE` work", "Document it", "", "sum.py"}, // the step shows it, the goal does not
		{goal, "Delete sum.py", "Check the numbers", "", ""},
		{"Run `python3 FILE.py`.", "Write notes", "Check", "", ""},
		{"`python3 -m unittest` and `pytest test_x.py` pass.", "Write notes", "Check", "", ""},
	} {
		t.Setenv("UNTILDONE_WITHOUT", c.without)
		w, _ := idle(t, []task.Item{{Text: c.first, Check: "true"}, {Text: c.last, Check: "true"}}, nil)
		w.state.Goal = c.goal
		if !w.check(w.state.Steps[0]) {
			t.Errorf("%+v: the first step is asked: %s", c, w.state.Steps[0].LastCheck)
		}
		passed := w.check(w.state.Steps[1])
		if passed != (c.want == "") || c.want != "" && !strings.HasSuffix(strings.SplitN(w.state.Steps[1].LastCheck+"\n\n", "\n", 3)[1], ": "+c.want) {
			t.Errorf("%+v: %v %q", c, passed, w.state.Steps[1].LastCheck)
		}
	}
}

func TestAProgramThatAFinishedStepMadeMayNotBeDeleted(t *testing.T) {
	for _, c := range []struct {
		later, check, without string
		gone                  bool
	}{
		{"Write notes.txt", "true", "", true},
		{"Write notes.txt", "", "", true}, // a step without a check is not looked at again
		{"Add the command `delete` to main.py", "true", "", true},
		{"Remove the debug line from main.py", "true", "", true},
		{"Delete store.py", "true", "", false},
		{"Merge the modules into one and remove the others", "true", "", false},
		{"Write notes.txt", "true", "made-stays", false},
	} {
		t.Setenv("UNTILDONE_WITHOUT", c.without)
		w, _ := idle(t, []task.Item{{Text: "Keep the records", Check: c.check}, {Text: c.later, Check: "true"}}, nil)
		step := w.state.Steps[0]
		step.Creates = []string{"store.py"}
		putFiles(t, w, map[string]string{"store.py": "x = 1\n"})
		w.finish(step, "check")
		must(os.Remove(filepath.Join(w.space.Root, "store.py")))
		passes := step.Check == "" && w.stillThere(step) || step.Check != "" && w.check(step)
		if passes == c.gone || c.gone && !strings.Contains(step.LastCheck, "Required file missing: store.py") {
			t.Errorf("%+v: %v %q", c, passes, step.LastCheck)
		}
	}
}

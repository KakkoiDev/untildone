package worker

import (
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

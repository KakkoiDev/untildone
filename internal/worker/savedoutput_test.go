package worker

import (
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func TestWhatAProgramPrintsIsComparedWithTheSavedFile(t *testing.T) {
	const shown = "`python3 count.py access.log` prints how many. "
	for _, c := range []struct{ goal, step, want string }{
		{shown, "Then save what it prints for access.log in stats.txt.", "python3 count.py access.log > /dev/null && python3 count.py access.log | diff - stats.txt"},
		{shown, "Write the output to out/stats.txt.", "python3 count.py access.log > /dev/null && python3 count.py access.log | diff - out/stats.txt"},
		{shown, "Then save what it prints for other.log in stats.txt.", ""},
		{"`python3 count.py FILE` prints how many.", "Then save what it prints for access.log in stats.txt.", ""}, // a guess how it is started
		{shown + "`python3 count.py other.log` too.", "Save its output in stats.txt.", ""},                        // which of them?
		{shown, "Save the settings in stats.txt.", ""},
		{"`python3 count.py access.log | sort` prints.", "Save its output in stats.txt.", ""},
	} {
		w, _ := idle(t, []task.Item{{Text: c.step}}, func(int, *asked) answer { return answer{} })
		w.state.Goal = c.goal
		fill(t, w, map[string]string{"access.log": "x\n", "other.log": "y\n"})
		if got := w.savedCheck(w.state.Steps[0]); got != c.want {
			t.Errorf("%s %s\n got %q\nwant %q", c.goal, c.step, got, c.want)
		}
	}
}

func TestTheTestsOfAStepAreNoIdeaOfTheModel(t *testing.T) {
	step := &task.Step{Text: "Write tests in roman_tests.blood, as test blocks.", CheckFrom: "model", Check: runsTests("roman_tests.blood")}
	if !ownTests(step) {
		t.Error("the harness made this check")
	}
	if step.Check = "blood run -- 1 | grep -q I && blood test"; ownTests(step) {
		t.Error("the model thought this up")
	}
}

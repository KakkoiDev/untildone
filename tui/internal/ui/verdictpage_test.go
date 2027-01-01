package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

// nine is a task of nine steps. Ended: every step is done, and one case that the model thought up is doubted.
func nine(ended bool) *engine.Fake {
	return with(func(f *engine.Fake) {
		p := f.Projects[engine.FakeWorking]
		p.Steps = nil
		for i := 1; i <= 9; i++ {
			s := engine.Step{ID: i, Text: fmt.Sprintf("Write part%d.py", i), Check: "python3 check.py", CheckFrom: "user", Status: "todo"}
			switch {
			case i < 6 || ended:
				s.Status, s.Attempts, s.Turns = "done", 1, 4
			case i == 6:
				s.Status, s.Attempts, s.Turns = "active", 2, 9
			}
			p.Steps = append(p.Steps, s)
		}
		if ended {
			p.Steps = append(p.Steps, engine.Step{ID: 10, Text: "Repair the program for cases that the model thought up: rule-1.sh", Check: "bash rule-1.sh | diff - rule-1.out",
				CheckFrom: "model", Status: "settled", Suspected: true})
			p.Status, p.Alive, p.Now, p.Ended, p.Verdict = "finished", false, "", noon, "UNPROVEN"
			p.Why = "your example comes out right, but the model thought up cases for the rules of the task, and they do not come out right: rule-1.sh. Look at them yourself"
			f.TaskList[2].Status = engine.Finished
			f.Reports[engine.FakeWorking] = "UNPROVEN: " + p.Why + ".\nfinished: 9/10 steps, 40 turns\n"
		}
		f.Projects[engine.FakeWorking] = p
	})()
}

// The step that is worked on is off the screen in a long task, so the line on top says which it is.
func TestTheStepAtWorkIsNamed(t *testing.T) {
	t.Parallel()
	x := start(t, nine(false), 80, 24)
	open("counts")(x)
	x.see("step 6 of 9")
}

// Nobody changed the program for a doubted case: the page does not say that a best version was kept, and says what the person can do.
func TestADoubtedCaseSaysWhatToDo(t *testing.T) {
	t.Parallel()
	x := start(t, nine(true), 80, 24)
	open("counts")(x)
	x.see("press r and leave the box empty", "If it is wrong, do nothing")
	x.press("end")
	s := x.see("10. Repair the program", "the program was not changed for it")
	if strings.Contains(s, "best version") {
		t.Errorf("nothing was made for it:\n%s", s)
	}
}

// The verdict stood three times on the page of the result: above, below the tabs, and again at the head of the report.
func TestTheVerdictStandsOnceBelowTheTabs(t *testing.T) {
	t.Parallel()
	x := start(t, nine(true), 100, 40)
	open("counts", "4")(x)
	s := x.see("finished: 9/10 steps")
	if n := strings.Count(s, "UNPROVEN:"); n != 2 {
		t.Errorf("the verdict stands %d times:\n%s", n, s)
	}
}

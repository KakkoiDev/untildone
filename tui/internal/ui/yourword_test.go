package ui

import (
	"testing"

	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

// Found by using it: the first task of a newcomer ended with the mark ?, and the list said below it "All work is over. Press enter to
// see how a task went". That the task waits for their word stood only on its own page.
func TestTheListSaysThatATaskWaitsForTheWordOfThePerson(t *testing.T) {
	unproven := func(n int) *engine.Fake {
		f := emptyFake()
		f.Projects = map[string]engine.Project{}
		for id := 1; id <= 3; id++ {
			dir := "/home/ada/task-" + string(rune('0'+id))
			p := engine.Project{Exists: true, Status: "done", Verdict: "SUCCESS", Why: "every check passes.", Steps: []engine.Step{{ID: 1, Text: "Write it", Check: "test -s it.txt", CheckFrom: "user", Status: "done"}}}
			if id <= n {
				p.Verdict, p.Why, p.Drafted = "UNPROVEN", "every check passes, but "+draftedForCLI+". Look at the result yourself.", true
			}
			f.TaskList = append(f.TaskList, engine.Task{ID: id, Goal: "Write it", Dir: dir, Status: engine.Finished})
			f.Projects[dir] = p
		}
		return f
	}
	s := newSim(t, unproven(0), 100, 30)
	s.see("All work is over. Press enter to see how a task went, or n for a new one.")
	s = newSim(t, unproven(1), 100, 30)
	s.see("All work is over. One task (?) is finished but not proven: only you can say whether it is right. Press enter to look at it.")
	s = newSim(t, unproven(2), 100, 30)
	s.see("All work is over. 2 tasks (?) are finished but not proven: only you can say whether they are right.")
	fits(t, s.a, nil)
}

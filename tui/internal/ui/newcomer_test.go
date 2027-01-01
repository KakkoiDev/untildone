package ui

import "testing"

// A person asks for "docs/README.md to be written" in their own words. The screen took the sentence for the path of a task file, said
// that there is no such file, and they could not hand the task in.
func TestASentenceThatEndsInAFileNameIsAGoal(t *testing.T) {
	for _, goal := range []string{"Write docs/README.md", "Fix the typos in notes/todo.md"} {
		f := fakeAt()
		s := newSim(t, f, 80, 24)
		s.see("Server up")
		s.press("n")
		s.write(goal)
		s.press("enter")
		s.focus("dir")
		s.press("enter")
		s.focus("how")
		s.press("down", "enter") // "I write them myself"
		s.see("# "+goal, example)
	}
}


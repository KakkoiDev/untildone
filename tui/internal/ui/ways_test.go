package ui

import (
	"strings"
	"testing"
)

// "I write them myself" stood second of the three ways and led to a page with a command to fill in. Somebody who is no programmer gets on
// with the two other ways, so they come first; and the page for writing says in plain words what a step and a check are, and that the
// check can be left out.
func TestTheWaysThatNeedNoCommandComeFirst(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 100, 30)
	s.see("Server up")
	s.press("n")
	s.write("A greeting")
	s.press("enter")
	s.focus("dir")
	s.press("enter")
	s.focus("how")
	text := s.text()
	model, talk, hand := strings.Index(text, "The model writes them"), strings.Index(text, "We talk it through first"), strings.Index(text, "I write them myself")
	if model < 0 || !(model < talk && talk < hand) {
		t.Fatalf("the order of the ways is not model, talk, hand:\n%s", text)
	}
	s.press("down", "down", "enter")
	s.see("# A greeting", "Notes for you", "the model does not see them", "- [ ]", "You know no command?", "## Steps", example)

	s.press("ctrl+s") // nothing of one's own is written yet
	s.see("Replace “" + example + "”")
	c := s.a.create
	c.steps.SetValue(strings.Replace(c.steps.Value(), example, "Write hello.txt with a greeting in it", 1))
	s.press("ctrl+s") // the command is still the one that stands for any command
	s.see("Replace “" + exampleCheck + "” with your own command, or delete that line")
	if f.Count("Check") != 0 {
		t.Fatalf("a check that is no command was tried: %v", f.Calls())
	}
	c.steps.SetValue(strings.Replace(c.steps.Value(), exampleCheck, "grep -q Hello hello.txt", 1))
	s.press("ctrl+s")
	s.see("Put it in line")
	s.press("up", "up", "enter")
	s.see("Your task is in line.")
	saved := f.Saved["/home/ada/projects/garden/TASK.md"]
	if !strings.Contains(saved, "- [ ] Write hello.txt with a greeting in it\n  check: `grep -q Hello hello.txt`") {
		t.Errorf("the step is not in the task:\n%s", saved)
	}
	if strings.Contains(saved, "Notes for you") || strings.Contains(saved, "<!--") || strings.Contains(saved, "sum.py") {
		t.Errorf("the notes for the person were handed to the model:\n%s", saved)
	}
}

// The notes go only when they are the ones of the screen: a comment of the person stays where it is.
func TestOnlyTheNotesOfTheScreenAreTakenOut(t *testing.T) {
	own := "# T\n\n<!-- my own note\nover two lines -->\n\n## Steps\n- [ ] a\n"
	if got := withoutNotes(own); got != own {
		t.Errorf("%q", got)
	}
	if got := withoutNotes("# T\n\n" + notes + "## Steps\n- [ ] a\n"); got != "# T\n\n## Steps\n- [ ] a\n" {
		t.Errorf("%q", got)
	}
}

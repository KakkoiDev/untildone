package ui

import (
	"fmt"
	"strings"
	"testing"
)

// Help while one types was f1 alone, and on the keyboard of a Mac laptop that is the key for the brightness of the display. ctrl+g is a key
// that every terminal hands on, and no letter of a text; the line of keys names it, and f1 goes on working.
func TestHelpWhileTypingHasAKeyOfEveryKeyboard(t *testing.T) {
	for _, k := range []string{"ctrl+g", "f1"} {
		s := newSim(t, fakeAt(), 100, 30)
		s.see("Server up")
		s.press("n")
		s.see("What do you want?", "ctrl+g help")
		s.write("Count")
		s.press(k)
		s.see("Help", "A new task", "First steps")
		s.press(k)
		s.see("What do you want?", "Count")
		s.press("enter")
		s.focus("dir")
		s.press("enter")
		s.focus("how")
		s.press("enter")
		s.see("## Steps", "ctrl+g help")
		s.press(k)
		s.see("Help", "Good checks")
		s.press(k)
		s.see("## Steps")
		s.press("esc", "esc")

		s.openTask("recipe")
		s.press("r")
		s.see("What is wrong", "ctrl+g help")
		s.press(k)
		s.see("Help", "When something is wrong")
		s.press(k, "esc", "esc")

		s.see("Tasks")
		s.press("o")
		s.see("Address of the model server", "ctrl+g help")
		s.press(k)
		s.see("Help", "Model and server")
	}
}

// In a list of choices a letter is no text, so the key that is help everywhere else is help there too.
func TestTheQuestionMarkIsHelpInAListOfChoices(t *testing.T) {
	s := newSim(t, fakeAt(), 100, 30)
	s.see("Server up")
	s.press("n")
	s.write("Count words?") // here it is a letter
	s.see("Count words?")
	s.press("enter")
	s.focus("dir")
	s.press("enter")
	s.focus("how")
	s.press("?")
	s.see("Help", "A new task")
	s.press("?")
	s.see("Who writes the steps?", "Count words?")
}

// Between 40 and 60 columns the line of keys ended before the help, or never had it: "enter next  esc leave  ctrl+o folders" was all of it.
// The help names every other key, so it is the one that stays in sight when the line is too short for all of them, on every page where it
// can be opened. (Where one only types a word to look for, enter and esc come first, and the help is named when there is room.)
func TestTheLineOfKeysNamesTheHelpAtEveryWidth(t *testing.T) {
	for _, w := range []int{40, 44, 50, 56, 60, 70, 80, 100} {
		at := func(s *sim, where string) {
			t.Helper()
			s.settle(0)
			line := s.keysLine()
			if !strings.Contains(line, " help") {
				t.Errorf("%d columns, %s: no help in %q", w, where, line)
			}
			if lines := strings.Split(s.a.compose(), "\n"); width(lines[len(lines)-1]) > w {
				t.Errorf("%d columns, %s: the line of keys is too long: %q", w, where, line)
			}
		}
		s := newSim(t, fakeAt(), w, 24)
		s.see("Server up")
		for i := range s.a.home.list.Items() { // a task of every kind has other keys
			s.a.home.list.Select(i)
			at(s, fmt.Sprint("the list, task ", i))
		}
		for _, goal := range []string{"counts", "recipe", "three lang", "diary", "Port the"} {
			s.openTask(goal)
			for _, tab := range []string{"1", "2", "3", "4"} {
				s.press(tab)
				at(s, goal+", tab "+tab)
			}
			s.press("f")
			s.until("the files", func() bool { return !s.a.current.working() })
			at(s, goal+", the files")
			s.press("esc", "esc")
		}
		s.press("n")
		s.see("What do you want?")
		at(s, "what is wanted")
		s.press("ctrl+o")
		s.see("Pick a folder") // its list is not waited for: /home is a folder of its own kind on a Mac, and slow
		at(s, "the folders")
		s.press("esc")
		s.write("Count words")
		s.press("enter")
		s.focus("dir")
		at(s, "the folder")
		s.press("enter")
		s.focus("how")
		at(s, "who writes the steps")
		s.press("enter")
		s.see("## Steps")
		at(s, "the steps")
		s.press("ctrl+s")
		s.see("Do these checks prove")
		at(s, "the checks")
		s.press("esc", "esc", "esc")

		s.openTask("recipe")
		s.press("r")
		s.see("What is wrong")
		at(s, "what is wrong")
		s.write("The logo is missing")
		s.press("enter")
		s.until("the step", func() bool { return s.a.current.(*rework).form.GetFocusedField().GetKey() == "step" })
		at(s, "which step")
		s.press("enter")
		s.until("the command", func() bool { return s.a.current.(*rework).form.GetFocusedField().GetKey() == "check" })
		at(s, "the command of a repair")
		s.press("esc", "y", "esc")

		s.see("Tasks")
		s.press("o")
		s.see("Address of the model server")
		for _, field := range []string{"url", "model", "search", "hours", "command"} {
			s.until("the field "+field, func() bool { return s.a.current.(*setup).form.GetFocusedField().GetKey() == field })
			at(s, "settings, "+field)
			s.press("enter")
		}
	}
}

// The settings try the address as soon as they are opened, and for up to four seconds when nothing answers there. The key of the help did
// nothing in that time, and the person without a server is the one who asks.
func TestHelpOpensWhileAnAddressIsTried(t *testing.T) {
	f := fakeAt()
	f.SetDelay("Probe", day)
	s := newSim(t, f, 80, 24)
	s.see("Queue running")
	s.press("o")
	s.see("Address of the model server", "Trying", "ctrl+g help")
	s.press("ctrl+g")
	s.see("Help", "Model and server")
}

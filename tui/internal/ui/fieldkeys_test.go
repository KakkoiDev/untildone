package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// keysLine is the last line of the screen.
func (s *sim) keysLine() string {
	lines := strings.Split(strings.TrimRight(ansi.Strip(s.a.compose()), "\n"), "\n")
	return strings.Join(strings.Fields(lines[len(lines)-1]), " ")
}

// Found by using it: the line of keys of a form was the same in every field. Under a list of three choices it said "ctrl+j new line" and not
// that the arrows choose; and on the last field of a repair it said "enter next", where enter sends it all.
func TestAFormNamesTheKeysOfTheFieldOneIsIn(t *testing.T) {
	has := func(s *sim, where string, want []string, not ...string) {
		t.Helper()
		line := s.keysLine()
		for _, w := range want {
			if !strings.Contains(line, w) {
				t.Errorf("%s: %q is missing in %q", where, w, line)
			}
		}
		for _, w := range not {
			if strings.Contains(line, w) {
				t.Errorf("%s: %q is in %q", where, w, line)
			}
		}
	}
	s := newSim(t, fakeAt(), 100, 30)
	s.see("Server up")
	s.press("n")
	s.see("What do you want?")
	has(s, "goal", []string{"enter next", "esc leave", "ctrl+o folders", "ctrl+j new line", "ctrl+g help"}, "shift+tab", "choose")
	s.write("Count words")
	s.press("enter")
	s.focus("dir")
	has(s, "folder", []string{"enter next", "esc leave", "ctrl+o folders", "shift+tab back", "ctrl+g help"}, "new line", "choose")
	s.press("enter")
	s.focus("how")
	has(s, "who writes the steps", []string{"↑↓ choose", "enter go on", "esc leave", "shift+tab back", "? help"}, "new line", "enter next")
	s.press("esc")

	s.openTask("recipe")
	s.press("r")
	s.see("What is wrong")
	has(s, "what is wrong", []string{"enter next", "esc leave", "ctrl+j new line", "ctrl+g help"}, "shift+tab", "choose")
	s.write("The logo is missing")
	s.press("enter")
	s.until("the step", func() bool { return s.a.current.(*rework).form.GetFocusedField().GetKey() == "step" })
	has(s, "which step", []string{"↑↓ choose", "enter next", "shift+tab back"}, "new line")
	s.press("enter")
	s.until("the command", func() bool { return s.a.current.(*rework).form.GetFocusedField().GetKey() == "check" })
	has(s, "the command", []string{"enter put it back in line", "esc leave", "shift+tab back"}, "enter next", "new line")
	s.press("enter")
	s.see("It is in line again")

	s.press("esc")
	s.see("Tasks")
	s.press("o")
	s.see("Address of the model server")
	has(s, "address", []string{"enter next", "ctrl+s save", "esc leave", "ctrl+t test"}, "shift+tab")
	s.press("enter")
	s.until("the model", func() bool { return s.a.current.(*setup).form.GetFocusedField().GetKey() == "model" })
	has(s, "model", []string{"↑↓ choose", "enter next", "shift+tab back"})
	s.press("enter", "enter", "enter")
	s.until("the command", func() bool { return s.a.current.(*setup).form.GetFocusedField().GetKey() == "command" })
	has(s, "command of the server", []string{"enter save", "esc leave", "shift+tab back"}, "enter next")
}

// Found by using it in a window of 60 by 15: of the three ways to get steps only the first was in sight, and nothing said that there are
// others. The question says how many there are, and which keys show them.
func TestALowWindowSaysThatThereAreMoreChoices(t *testing.T) {
	s := newSim(t, fakeAt(), 60, 15)
	s.see("Server up")
	s.press("n")
	s.see("Who writes the steps? (3 ways: ↑↓)")
	s.write("Count words")
	s.press("enter")
	s.focus("dir")
	s.press("enter")
	s.focus("how")
	s.see("The model writes them")
	s.press("down", "down")
	s.see("We talk it through first")
	fits(t, s.a, nil)

	s = newSim(t, fakeAt(), 80, 24) // all three are in sight
	s.see("Server up")
	s.press("n")
	s.see("Who writes the steps?", "The model writes them", "I write them myself", "We talk it through first")
	s.not("ways: ↑↓")
}

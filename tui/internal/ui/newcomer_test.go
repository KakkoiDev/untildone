package ui

import (
	"errors"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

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
		s.press("down", "down", "enter") // "I write them myself", the third way since 3 January 2027
		s.see("# "+goal, example)
	}
}

// o opens the settings only on the list of tasks. In a box that is typed into it is a letter, and on the page of a task it does nothing.
func TestTheWayToTheSettingsWorksFromWhereItIsSaid(t *testing.T) {
	down := func(f *engine.Fake) { stopped(f); f.Servers = nil }
	t.Run("new task", func(t *testing.T) {
		f := fakeAt()
		f.Update(down)
		f.SetError("Draft", errors.New("it does not answer"))
		s := newSim(t, f, 80, 24)
		s.see("No server")
		s.press("n")
		s.write("Sort it")
		s.press("enter")
		s.focus("dir")
		s.press("enter")
		s.focus("how")
		s.press("enter")
		s.see("No steps came.", "(press esc, then o)")
		s.press("esc", "o")
		s.see("Address of the model server")
	})
	t.Run("a task", func(t *testing.T) {
		f := fakeAt()
		f.Update(down)
		s := newSim(t, f, 80, 24)
		s.see("No server")
		s.press("enter")
		s.see("next tab")
		s.press("s")
		s.see("(press esc, then o)")
		s.press("esc", "o")
		s.see("Address of the model server")
	})
}

// The folder that is proposed can be one with the files of the person in it; the model works there. It is not a new one then.
func TestNoNewFolderIsPromised(t *testing.T) {
	s := newSim(t, fakeAt(), 100, 30)
	s.see("Server up")
	s.press("n")
	s.see("In which folder?")
	if strings.Contains(s.text(), "A new folder is made") {
		t.Fatal("a new folder is promised for " + options.Dir)
	}
}

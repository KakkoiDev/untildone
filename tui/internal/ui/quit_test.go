package ui

import (
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

// Quitting asks first wherever something is written that is not kept, also from the help in front of it. q in the help closed the whole
// screen, and what a person had written about a repair was gone; ctrl+c did the same without the help.
func TestQuittingAsksBeforeWordsAreLost(t *testing.T) {
	pages := []struct {
		name string
		open []string
		see  string
		risk string
	}{
		{"repair", []string{"j", "j", "j", "r"}, "What is wrong", "What you wrote about the repair is not sent yet."},
		{"settings", []string{"o"}, "The server answers", "Your changed settings are not saved yet."},
		{"new task", []string{"n"}, "What do you want?", "Your new task is not in line yet."},
	}
	for _, p := range pages {
		for _, how := range [][]string{{"f1", "q"}, {"f1", "ctrl+c"}, {"ctrl+c"}} {
			s := newSim(t, fakeAt(), 80, 24)
			s.see("Server up")
			s.press(p.open...)
			s.see(p.see)
			s.press(how...) // nothing is written yet
			s.until("the end", func() bool { return s.quit })

			s.quit = false
			s = newSim(t, fakeAt(), 80, 24)
			s.see("Server up")
			s.press(p.open...)
			s.see(p.see)
			s.write("xyz")
			s.press(how...)
			s.settle(30 * time.Millisecond)
			if s.quit {
				t.Errorf("%s: %v lost what was written", p.name, how)
				continue
			}
			s.see(p.risk)
			s.press("n") // stay
			if how[0] == "f1" {
				s.press("f1")
			}
			s.see("xyz")
		}
	}
}

// The question whether to quit goes away with its reason: it said of a task in line that it is not in line.
func TestTheQuestionEndsWithItsReason(t *testing.T) {
	f := emptyFake()
	f.SetDelay("Add", 100*time.Millisecond)
	s := newSim(t, f, 80, 24)
	s.see("No tasks yet")
	s.press("n")
	s.write("count the words")
	s.press("enter", "enter", "enter")
	s.see("## Steps")
	s.press("ctrl+s")
	s.see("Do these checks prove")
	s.press("enter", "q")
	s.see("Your new task is not in line yet.")
	s.until("the task in the list", func() bool { return len(s.a.tasks) == 1 })
	s.not("is not in line yet")
	s.see("Your task is in line.")
}

// Found by using it: somebody writes their first task, leaves the page with esc, and the list says "No tasks yet" and nothing else, or
// only that no server answers. What they wrote was kept, and nothing said so.
func TestAFirstTaskThatWasLeftIsNotForgotten(t *testing.T) {
	for name, f := range map[string]*engine.Fake{"server up": emptyFake(), "no server": with(func(f *engine.Fake) { f.TaskList, f.Running, f.Servers = nil, false, nil })()} {
		s := newSim(t, f, 80, 24)
		s.see("No tasks yet")
		s.press("n")
		s.see("What do you want?")
		s.write("Sum sales.csv by month")
		s.press("esc")
		s.see("No tasks yet", "Your new task is not in line yet. Press n to go on with it.")
		s.press("n")
		if s.see("Sum sales.csv by month"); t.Failed() {
			t.Fatal(name)
		}
	}
}

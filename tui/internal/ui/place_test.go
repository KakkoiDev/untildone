package ui

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/tui/internal/engine"
	"github.com/charmbracelet/x/ansi"
)

// Every waiting task said "waiting" and nothing else: which one comes next was to be guessed from the order of the rows. The list and the
// page of a task say the place, in the order in which the queue will take them.
func TestAWaitingTaskSaysItsPlaceInLine(t *testing.T) {
	f := fakeAt()
	f.Update(func(f *engine.Fake) {
		f.TaskList = append(f.TaskList,
			engine.Task{ID: 6, Goal: "Draw a map", Dir: "/home/ada/projects/map", Status: engine.Waiting},
			engine.Task{ID: 7, Goal: "Write a poem", Dir: "/home/ada/projects/poem", Status: engine.Waiting})
	})
	s := newSim(t, f, 80, 30)
	s.see("Server up")
	screen := func() string { return ansi.Strip(s.a.compose()) }
	below := func(goal, want string) {
		t.Helper()
		lines := strings.Split(screen(), "\n")
		for i, l := range lines {
			if strings.Contains(l, goal) {
				if i+1 < len(lines) && strings.Contains(lines[i+1], want) {
					return
				}
				t.Errorf("under %q there is no %q:\n%s", goal, want, screen())
				return
			}
		}
		t.Errorf("no %q:\n%s", goal, screen())
	}
	below("Sort the diary", "waiting, next in line") // it was handed in as the first
	below("Draw a map", "waiting, 2nd in line")
	below("Write a poem", "waiting, 3rd in line")
	below("counts words", "working")

	s.openTask("poem")
	s.see("Task 7", "waiting, 3rd in line")
	s.press("esc", "F")
	s.see("Moved to the front")
	s.tick()
	s.until("the new order", func() bool { return s.a.home.place[7] == 1 })
	below("Write a poem", "waiting, next in line")
	below("Sort the diary", "waiting, 2nd in line")
	below("Draw a map", "waiting, 3rd in line")
}

func TestPlacesAreSaidAsAPersonSaysThem(t *testing.T) {
	for n, want := range map[int]string{1: "next", 2: "2nd", 3: "3rd", 4: "4th", 11: "11th", 12: "12th", 13: "13th", 21: "21st", 22: "22nd", 23: "23rd", 101: "101st", 111: "111th"} {
		if got := nth(n); got != want {
			t.Errorf("%d: %q, not %q", n, got, want)
		}
	}
}

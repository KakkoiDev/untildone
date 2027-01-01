package ui

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

// manyTasks are more than one page of a window of 80x24 shows.
func manyTasks() *engine.Fake {
	f := emptyFake()
	for i := 1; i <= 30; i++ {
		f.TaskList = append(f.TaskList, engine.Task{ID: i, Goal: fmt.Sprintf("count words %02d", i), Dir: fmt.Sprintf("/home/ada/d%d", i), Status: engine.Waiting})
	}
	return f
}

// The queue is read every few seconds. A filtered list stayed on its first page from then on.
func TestAFilteredListCanBeWalkedAfterTheQueueIsReadAgain(t *testing.T) {
	s := newSim(t, manyTasks(), 80, 24)
	s.see("count words 01")
	s.press("/")
	s.write("count")
	s.press("enter")
	s.press("down", "down")
	s.tick()
	s.settle(100 * time.Millisecond)
	if at := s.a.home.selected(); at == nil || at.ID != 3 {
		t.Fatalf("the cursor left its task: %+v\n%s", at, s.a.compose())
	}
	s.see("Tasks 3 of 30")
	for range 27 {
		s.press("down")
	}
	s.see("Tasks 30 of 30", "count words 30")
}

// A look at the filter that filters nothing leaves the cursor where it was. It went to the first task, and the next key was about that one.
func TestAFilterThatIsGivenUpKeepsTheCursor(t *testing.T) {
	s := newSim(t, manyTasks(), 80, 24)
	s.see("count words 01")
	s.press("down", "down", "down")
	for _, keys := range [][]string{{"/", "esc"}, {"/", "c", "backspace", "esc"}, {"/", "c", "backspace", "esc", "/", "esc"}} {
		s.press(keys...)
		if at := s.a.home.selected(); at == nil || at.ID != 4 {
			t.Fatalf("after %v the cursor is at %+v\n%s", keys, at, s.a.compose())
		}
	}
}

// Where nothing of the screen can be seen, no key does anything to the tasks.
func TestNoKeyActsInAWindowThatShowsNothing(t *testing.T) {
	f := manyTasks()
	s := newSim(t, f, 80, 24)
	s.see("count words 01")
	s.send(tea.WindowSizeMsg{Width: 20, Height: 6})
	s.press("x", "y", "s", "n")
	s.settle(100 * time.Millisecond)
	s.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	s.see("count words 01")
	if n := len(f.TaskList); n != 30 || f.Running {
		t.Fatalf("%d tasks are left, queue running: %v", n, f.Running)
	}
	s.not("New task", "Remove “")
	s.send(tea.WindowSizeMsg{Width: 20, Height: 6})
	s.press("q")
	s.until("the end", func() bool { return s.quit })
}

// Somebody who empties the proposed folder and asks for the folders gets the one the program was started in, by its name.
func TestFoldersWithoutAFolderStartWhereTheProgramDid(t *testing.T) {
	s := newSim(t, fakeAt(), 80, 24)
	s.see("Server up")
	s.press("n")
	s.a.create.dir = ""
	s.press("ctrl+o")
	s.settle(100 * time.Millisecond)
	s.see("Pick a folder")
	s.not("Make “.”")
	if f, ok := s.a.current.(*folders); !ok || f.path == "." {
		t.Fatalf("the folders start nowhere\n%s", s.a.compose())
	}
}

// "/" on a list that is filtered already goes on with the same words, and the cursor stays. It went to the first task, and J moved that one.
func TestAFilterThatIsOpenedAgainKeepsTheCursor(t *testing.T) {
	for _, accept := range []string{"enter", "down", "esc"} {
		s := newSim(t, manyTasks(), 80, 24)
		s.see("count words 01")
		s.press("/")
		s.write("count")
		s.press("enter", "down", "down", "down", "/")
		s.tick()
		s.settle(50 * time.Millisecond)
		s.press(accept)
		if at := s.a.home.selected(); at == nil || at.ID != 4 {
			t.Errorf("after / and %s the cursor is at %+v", accept, at)
		}
	}
}

// A new task is seen and has the cursor, also when the list shows only those with other words.
func TestANewTaskIsNotHiddenByAFilter(t *testing.T) {
	s := newSim(t, manyTasks(), 80, 24)
	s.see("count words 01")
	s.press("/")
	s.write("words 2")
	s.press("enter", "n")
	s.write("make a page")
	s.press("enter", "enter", "enter")
	s.see("## Steps")
	s.press("ctrl+s")
	s.see("Do these checks prove")
	s.press("enter")
	s.see("Your task is in line", "make a page")
	if at := s.a.home.selected(); at == nil || at.Goal != "make a page" {
		t.Errorf("the cursor is at %+v", at)
	}
}

// Numbers are used again: a page that was left after its task was removed elsewhere drew the cursor to the next task with that number.
func TestTheCursorDoesNotWaitForATaskThatIsGone(t *testing.T) {
	f := manyTasks()
	s := newSim(t, f, 80, 24)
	s.see("count words 01")
	s.press("end", "enter")
	s.see("Task 30")
	f.Update(func(f *engine.Fake) { f.TaskList = f.TaskList[:29:29] })
	s.tick()
	s.see("no longer in the list")
	s.press("esc", "home")
	f.Update(func(f *engine.Fake) {
		f.TaskList = append(f.TaskList, engine.Task{ID: 30, Goal: "another one", Dir: "/q", Status: engine.Waiting})
	})
	s.tick()
	s.until("the other task", func() bool { return len(s.a.tasks) == 30 })
	if at := s.a.home.selected(); at == nil || at.ID != 1 {
		t.Errorf("the cursor went to %+v", at)
	}
}

// Each press of J is one place, also when the next one comes before the move is done: three quick ones moved the task by one.
func TestEveryQuickMoveCounts(t *testing.T) {
	f := manyTasks()
	f.SetDelay("Move", 30*time.Millisecond)
	s := newSim(t, f, 80, 24)
	s.see("count words 01")
	place := func(id int) int {
		return slices.IndexFunc(engine.Line(s.a.tasks), func(t engine.Task) bool { return t.ID == id })
	}
	s.press("J", "J", "J", "down", "J") // the last one is about the task below, as the screen shows it then
	s.see("Moved.")
	s.settle(100 * time.Millisecond)
	if at := place(1); at != 3 || s.a.doing != "" {
		t.Errorf("the task is number %d, doing %q; %v", at+1, s.a.doing, f.Calls())
	}
	if n := f.Count("Move"); n != 4 {
		t.Errorf("%d moves", n)
	}
	f.SetError("Move", errors.New("it cannot go there"))
	s.press("K", "K", "K") // a refusal ends it
	s.see("It cannot go there.")
	s.settle(100 * time.Millisecond)
	if n := f.Count("Move"); n != 5 || s.a.doing != "" {
		t.Errorf("%d moves, doing %q", n, s.a.doing)
	}
}

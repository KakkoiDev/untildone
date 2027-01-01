package ui

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

// Enter pressed twice, as fast as fingers do, puts a new task in line once.
func TestEnterTwiceAddsOneTask(t *testing.T) {
	f := emptyFake()
	s := newSim(t, f, 80, 24)
	s.see("No tasks yet")
	s.press("n")
	s.write("count the words")
	s.press("enter", "enter", "enter")
	s.see("## Steps")
	s.press("ctrl+s")
	s.see("Do these checks prove")
	s.press("enter", "enter", "enter")
	s.see("Your task is in line.")
	s.settle(100 * 1e6)
	if n := f.Count("Add"); n != 1 || len(f.TaskList) != 1 {
		t.Fatal(n, "times added:", f.Calls())
	}
}

// s pressed twice starts the queue once; it does not start it and stop it again.
func TestStartPressedTwiceStartsOnce(t *testing.T) {
	f := fakeAt()
	f.Update(stopped)
	f.SetDelay("StartQueue", 200*1e6)
	s := newSim(t, f, 80, 24)
	s.see("Queue stopped", "Server up")
	s.press("s", "s", "s")
	s.see("The queue is running. You may close this screen")
	s.settle(400 * 1e6)
	if f.Count("StartQueue") != 1 || f.Count("StopQueue") != 0 || !f.Running {
		t.Fatal(f.Calls())
	}
}

// The list changes by itself while a question is open: "yes" still removes the task that the question names, and no other.
func TestRemoveTakesTheTaskThatTheQuestionNames(t *testing.T) {
	f := emptyFake()
	f.TaskList = []engine.Task{{ID: 1, Goal: "Keep me", Dir: "/a", Status: engine.Waiting}, {ID: 2, Goal: "Remove me", Dir: "/b", Status: engine.Waiting}}
	s := newSim(t, f, 80, 24)
	s.see("Keep me", "Remove me")
	s.press("down", "x")
	s.see("Remove “Remove me”")
	f.Update(func(f *engine.Fake) { // another terminal puts a task first, and the first one is done
		f.TaskList = []engine.Task{{ID: 3, Goal: "Newcomer", Dir: "/c", Status: engine.Running}, {ID: 2, Goal: "Remove me", Dir: "/b", Status: engine.Waiting},
			{ID: 1, Goal: "Keep me", Dir: "/a", Status: engine.Finished}}
	})
	s.tick()
	s.see("Newcomer")
	s.press("y")
	s.see("Removed.")
	if f.Count("Remove") != 1 || !called(f, "Remove(2)") {
		t.Fatal(f.Calls())
	}
}

// Help is read and left: the person is on the same task and the same tab as before.
func TestHelpLeadsBackToWhereOneWas(t *testing.T) {
	s := newSim(t, fakeAt(), 60, 15)
	s.see("Server up")
	s.press("enter", "3", "?")
	s.see("Help")
	s.press("down", "down", "esc")
	s.see("[Conversation]")
}

// With 200 tasks in a small window the last one can be reached and opened, and the way back leads to it.
func TestTwoHundredTasksInASmallWindow(t *testing.T) {
	f := emptyFake()
	for i := 1; i <= 200; i++ {
		f.TaskList = append(f.TaskList, engine.Task{ID: i, Goal: fmt.Sprintf("Task number %03d 日本語の長い説明を持つ仕事です", i), Dir: fmt.Sprintf("/home/ada/p%03d", i), Status: engine.Waiting})
	}
	s := newSim(t, f, 60, 15)
	s.see("Tasks 1 of 200")
	s.press("end")
	s.see("Tasks 200 of 200", "number 200")
	fits(t, s.a, nil)
	s.press("enter")
	s.see("Task 200")
	fits(t, s.a, nil)
	s.press("esc")
	s.see("Tasks 200 of 200")
	s.send(tea.WindowSizeMsg{Width: 200, Height: 60}) // the window grows while the last page is shown
	s.see("number 200", "number 199")
	fits(t, s.a, nil)
}

// esc on changed settings asks first, and "no" keeps what was typed.
func TestLeavingChangedSettingsIsAsked(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 80, 24)
	s.see("Server up")
	s.press("o", "ctrl+u")
	s.write("http://127.0.0.1:9/mine")
	s.press("esc")
	s.see("Leave without saving your changes?")
	s.press("n")
	s.see("Settings", "127.0.0.1:9/mine")
	if called(f, "Save(") {
		t.Fatal(f.Calls())
	}
}

package ui

import (
	"testing"

	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

// A model server can answer the question which models it has and fail every request to work (out of memory, a broken model). The head
// said "Server up" in green then, right above a task that said "the model server keeps failing". The head says that it has a problem, and
// the line below says what that means and what to do.
func TestAServerThatAnswersAndFailsIsNotCalledUp(t *testing.T) {
	failing := with(func(f *engine.Fake) {
		p := f.Projects[engine.FakeWorking]
		p.Now = "the model server keeps failing; trying again"
		f.Projects[engine.FakeWorking] = p
	})
	s := newSim(t, failing(), 100, 30)
	s.see("Queue running", "! Server has a problem", "the model server keeps failing")
	s.not("✓ Server up")
	s.see("The model server answers, but it fails when it is asked to work.", "untildone waits and tries again by itself")
	s.press("enter") // the task at work is the first of the list
	s.see("Task 3", "The model server answers, but it fails when it is asked to work.")

	s = newSim(t, fakeAt(), 100, 30) // a task that works says nothing of the kind
	s.see("✓ Server up")
	s.not("Server has a problem", "fails when it is asked")
}

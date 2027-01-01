package ui

import (
	"testing"

	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

// The queue was stopped in the middle of a step, and the page went on to say that the step is being worked on.
func TestNoStepIsBeingWorkedOnWhenNothingRuns(t *testing.T) {
	f := fakeAt()
	f.Update(stopped)
	f.Update(func(f *engine.Fake) {
		p := f.Projects[engine.FakeWorking]
		p.Alive, p.Now, p.Status = false, "", "interrupted"
		f.Projects[engine.FakeWorking] = p
	})
	s := newSim(t, f, 80, 30)
	s.openTask("counts")
	s.see("waiting, goes on where it was", "not finished: the work stopped here")
	s.not("being worked on")
}

// A run that ends before it has a plan left the page saying that the model plans the steps first.
func TestAnEndedTaskWithoutStepsDoesNotPromiseAPlan(t *testing.T) {
	f := fakeAt()
	f.Update(func(f *engine.Fake) {
		p := f.Projects[engine.FakeDone]
		p.Steps, p.Status, p.Verdict, p.Why = nil, "incomplete", "FAILED", "the time was up"
		f.Projects[engine.FakeDone] = p
	})
	s := newSim(t, f, 80, 24)
	s.openTask("hello")
	s.see("FAILED: the time was up", "No steps are written down")
	s.not("plans them first")
}

// In line again after a repair was asked for, it said "waiting, …, for 7 min": that was the time of the run before, not of the wait.
func TestAWaitingTaskDoesNotSayHowLongItHasWaited(t *testing.T) {
	f := fakeAt()
	f.Update(func(f *engine.Fake) { f.TaskList[0].Status = engine.Waiting })
	s := newSim(t, f, 80, 24)
	s.openTask("hello")
	s.see("waiting, goes on where it was")
	s.not("for 7 min", "took 7 min")
}

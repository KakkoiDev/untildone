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

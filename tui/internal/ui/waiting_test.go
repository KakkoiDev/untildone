package ui

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

// A task that waits for the model server does not work, and the screen says so and what to do.
func TestWaitingForTheServerIsSaid(t *testing.T) {
	t.Parallel()
	down := func() *engine.Fake {
		return with(func(f *engine.Fake) {
			f.Servers = nil
			p := f.Projects[engine.FakeWorking]
			p.Now, p.Steps, p.Turns = "waiting for the model server", nil, 0
			f.Projects[engine.FakeWorking] = p
			f.Talk = nil
		})()
	}
	x := start(t, down(), 80, 24)
	open("counts")(x)
	x.see("does not answer at", "Start it")
	if s := x.still(); strings.Contains(s, "working: waiting") {
		t.Errorf("it says that it works while it waits:\n%s", s)
	}
	x.press("3")
	x.see("[Conversation]", "has not answered yet")
	if s := x.still(); strings.Contains(s, "is being asked") {
		t.Errorf("nobody can ask a server that is not there:\n%s", s)
	}
}

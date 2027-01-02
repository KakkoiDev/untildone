package ui

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/tui/internal/engine"
	"github.com/charmbracelet/x/ansi"
)

// Somebody who has never run a model server read "No model server answers. Start it", and nothing on the screen said what that is or
// where to get one. Now the line names the help, the help opens at that topic, and the topic says it in three steps.
func TestSomebodyWithoutAServerIsToldHowToGetOne(t *testing.T) {
	f := emptyFake()
	f.Update(func(f *engine.Fake) { f.Servers = nil })
	s := newSim(t, f, 80, 24)
	s.see("No tasks yet", "! No server", "No server yet? Press ? for how to get one.")
	s.press("?")
	s.see("▌ 7 Model and server")
	s.press("enter")
	s.see("You have no server yet?", "ollama.com", "ollama pull qwen3:1.7b", "“Server up”")
	fits(t, s.a, nil)
	// It is what the person came for, so it stands before the settings and is whole in a window of 24 lines.
	if page := s.text(); strings.Index(page, "You have no server yet?") > strings.Index(page, "Press o for the settings") || !strings.Contains(page, "press o and look at the address") {
		t.Errorf("how to get a server is not whole on the first page, before the settings:\n%s", ansi.Strip(s.a.compose()))
	}

	// Who has tasks in the list has had a server before: the line stays short.
	f = fakeAt()
	f.Update(func(f *engine.Fake) { f.Servers = nil })
	s = newSim(t, f, 80, 24)
	s.see("! No server", "Start it, or change the address in Settings (press o).")
	s.not("No server yet?")

	// With a server that answers, the help begins at its beginning as before.
	s = newSim(t, emptyFake(), 80, 24)
	s.see("No tasks yet", "Server up")
	s.not("No server yet?")
	s.press("?")
	s.see("▌ 1 First steps")
}

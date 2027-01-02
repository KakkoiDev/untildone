package e2e

import "testing"

// Two quick presses of esc arrive in one read on a slow machine or over a slow line, and a terminal says alt+esc with the same bytes. Nothing
// happened then, and the person was still on the page that they wanted to leave. Seen on a Mac of GitHub, in TestGarbageOnStdin.
func TestTwoPressesOfEscThatArriveAtOnce(t *testing.T) {
	t.Parallel()
	w := NewWorld(t)
	w.Fill(2, 0)
	p := w.Screen()
	p.See("Tasks", "page")
	p.Send("\x1bOP") // f1
	p.See("First steps")
	p.Send("\x1b\x1b")
	p.See("Tasks", "page")
	p.QuitClean()
}

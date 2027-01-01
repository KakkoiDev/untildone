package ui

import (
	"testing"
	"time"
)

// Only one thing is done at a time. While the queue is being stopped no question about removing is asked, because its "yes"
// would be dropped without a word; afterwards it is asked, and "yes" removes.
func TestNoQuestionWhoseYesWouldBeDropped(t *testing.T) {
	f := fakeAt()
	f.SetDelay("StopQueue", 500*time.Millisecond)
	s := newSim(t, f, 80, 24)
	s.see("Server up")
	s.press("down", "s")
	s.see("Stopping the queue")
	s.press("x")
	s.not("Its folder and all files stay")
	s.see("The queue is stopped. Nothing is lost")
	s.press("x")
	s.see("Its folder and all files stay")
	s.press("y")
	s.see("Removed.")
	if f.Count("Remove") != 1 {
		t.Fatal(f.Calls())
	}
}

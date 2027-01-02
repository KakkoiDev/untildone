package ui

import (
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

// unproven is the fake with a stopped queue and a finished task that waits for the yes of the person.
func unproven() *engine.Fake {
	f := fakeAt()
	stopped(f)
	p := f.Projects[engine.FakeDone]
	p.Verdict, p.Why = "UNPROVEN", "only a test of the model"
	f.Projects[engine.FakeDone] = p
	return f
}

// After "it is right" the task is in line again for its checks, and with a stopped queue nothing went on: the person had to find the key s.
// The screen asks right there whether to start.
func TestAfterItIsRightTheScreenAsksWhetherToStart(t *testing.T) {
	f := unproven()
	s := newSim(t, f, 100, 30)
	s.openTask("three lang")
	s.press("a")
	s.see("Have you looked at the result")
	s.press("y")
	s.see("Thank you. The checks run once more.", "The queue is stopped. Start it now?", "y yes, start", "n no")
	wasCalled(t, f, "Accept(1)")
	if f.Count("StartQueue") != 0 {
		t.Fatal("it started before the answer")
	}
	s.press("y")
	s.see("Queue running", "The queue is running.")
	wasCalled(t, f, "StartQueue()")

	f = unproven() // no: nothing starts, and the page goes on saying how to
	s = newSim(t, f, 100, 30)
	s.openTask("three lang")
	s.press("a", "y")
	s.see("Start it now?")
	s.press("n")
	s.see("The queue is stopped. Press s to start.")
	s.not("Start it now?")
	if f.Count("StartQueue") != 0 {
		t.Fatal("it started after a no")
	}

	f = unproven() // the queue works: it is said, and nothing is asked
	f.Running = true
	s = newSim(t, f, 100, 30)
	s.openTask("three lang")
	s.press("a", "y")
	s.see("Thank you. The checks run once more.")
	s.not("Start it now?")
}

// The same after a new task and after a repair: "Press s to start" was one more key to find. s itself is a yes to that question.
func TestWhatIsPutInLineWithAStoppedQueueCanStartAtOnce(t *testing.T) {
	f := fakeAt()
	stopped(f)
	s := newSim(t, f, 80, 24)
	s.toEditor()
	s.press("ctrl+s")
	s.see("Do these checks prove")
	s.press("up", "up", "enter") // a check of the fake has a problem, so "No, I change them" is proposed
	s.see("Your task is in line.", "The queue is stopped. Start it now?", "y yes, start")
	s.press("s")
	s.see("Queue running")
	wasCalled(t, f, "StartQueue()")

	f = fakeAt()
	stopped(f)
	s = newSim(t, f, 80, 24)
	s.openTask("recipe")
	s.press("r")
	s.see("What is wrong")
	s.write("The logo is missing")
	s.press("enter", "enter", "enter")
	s.see("It is in line again.", "Start it now?")
	s.press("y")
	s.see("Queue running")
	wasCalled(t, f, "StartQueue()")

	f = fakeAt() // a task that could not run is put back without a page of its own
	stopped(f)
	s = newSim(t, f, 80, 24)
	s.openTask("Port the")
	s.press("r")
	s.see("It is in line again.", "Start it now?")
	s.press("esc")
	s.not("Start it now?")
	if f.Count("StartQueue") != 0 {
		t.Fatal("it started after esc")
	}
}

// The question is about a stopped queue. When the queue was started from somewhere else while it stood there, a yes does not stop it.
func TestAYesToStartNeverStops(t *testing.T) {
	f := unproven()
	s := newSim(t, f, 100, 30)
	s.openTask("three lang")
	s.press("a", "y")
	s.see("Start it now?")
	f.Update(func(f *engine.Fake) { f.Running = true })
	s.tick()
	s.see("Queue running")
	s.press("y")
	s.settle(50 * time.Millisecond)
	s.see("Queue running")
	if f.Count("StopQueue") != 0 {
		t.Fatal("a yes to “start it now” stopped the queue")
	}
}

// The answer of the engine can take a while (the checks of a big task run once more), and the person goes on meanwhile. A question that
// came up over a field took the keys that were meant for the field, and a "y" or an "s" in a sentence started the queue.
func TestTheQuestionToStartDoesNotComeOverWhatIsTyped(t *testing.T) {
	f := unproven()
	f.SetDelay("Accept", 300*time.Millisecond)
	s := newSim(t, f, 100, 30)
	s.openTask("three lang")
	s.press("a", "y")
	s.press("esc", "n")
	s.see("What do you want?")
	s.write("a page, ")
	s.until("the engine has answered", func() bool { return s.a.doing == "" })
	s.write("yes, in six colours")
	s.settle(50 * time.Millisecond)
	s.see("a page, yes, in six colours", "Thank you. The checks run once more.")
	s.not("Start it now?")
	if f.Count("StartQueue") != 0 {
		t.Fatal("a letter of a sentence started the queue")
	}
	s.press("esc")
	s.see("Tasks", "Queue stopped", "s start") // where nothing is typed, s starts as ever
}

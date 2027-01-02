package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

// toTheTalk fills in a new task and puts the cursor on "We talk it through first". The folder is a real one.
func toTheTalk(t *testing.T, f *engine.Fake) (*sim, string) {
	t.Helper()
	home := t.TempDir()
	s := newSim(t, f, 100, 30)
	s.see("Queue")
	s.a.opt.Home, s.a.opt.Dir = home, filepath.Join(home, "guests")
	s.press("n")
	s.write("A page for my guests")
	s.press("enter")
	s.focus("dir")
	s.press("enter")
	s.focus("how")
	s.press("down")
	return s, filepath.Join(home, "guests")
}

// back is what the screen gets when the talk has ended, with the exit code of `untildone plan`.
func (s *sim) back(code string) {
	var err error
	if code != "0" {
		err = exec.Command("/bin/sh", "-c", "exit "+code).Run()
	}
	s.send(pageMsg{s.a.create, talkedMsg{err}})
}

// The talk about a plan happens outside the screen, in plain lines. Nothing said so before the screen was gone.
func TestTheWayThatLeavesTheScreenSaysSo(t *testing.T) {
	s, _ := toTheTalk(t, fakeAt())
	s.see("For the talk this screen steps aside", "comes back")
	s.press("up")
	s.not("steps aside")
}

// Back from the talk, the list said "Your plan is written. If it is not in the list, press n and give its file". The screen looks itself:
// the plan that the talk put in line has the cursor, and the person is told that they are back.
func TestBackFromTheTalkThePlanInLineIsShown(t *testing.T) {
	f := fakeAt()
	s, dir := toTheTalk(t, f)
	f.Update(func(f *engine.Fake) { // what the talk did
		f.TaskList = append(f.TaskList, engine.Task{ID: 6, Goal: "A page for my guests", Dir: dir, Status: engine.Waiting})
	})
	s.back("0")
	s.see("Tasks", "You are back from the talk. Your plan is in line as task 6.")
	s.until("the cursor on the plan", func() bool { at := s.a.home.selected(); return at != nil && at.ID == 6 })
	s.not("Start it now?") // the queue of the fake runs
	if s.a.create != nil {
		t.Error("the page of the new task is kept, as if something were not handed in")
	}

	f = fakeAt()
	stopped(f)
	s, dir = toTheTalk(t, f)
	f.Update(func(f *engine.Fake) {
		f.TaskList = append(f.TaskList, engine.Task{ID: 6, Goal: "A page for my guests", Dir: dir, Status: engine.Waiting})
	})
	s.back("0")
	s.see("Your plan is in line as task 6. The queue is stopped. Start it now?")
	s.press("y")
	s.see("Queue running")
}

// A plan that was written and not put in line is one question away from the line.
func TestBackFromTheTalkAPlanThatIsNotInLineCanBePutThere(t *testing.T) {
	f := fakeAt()
	s, dir := toTheTalk(t, f)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "TASK.md")
	if err := os.WriteFile(file, []byte("# A page for my guests\n\n## Steps\n- [ ] Write index.html\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.back("0")
	s.see("Tasks", "You are back from the talk. Your plan is written, and it is not in line yet. Put it in line now?", "y yes, put it in line")
	if f.Count("Add") != 0 {
		t.Fatal("it was put in line before the answer")
	}
	s.press("y")
	s.see("Your task is in line.")
	wasCalled(t, f, "Add("+file+", "+dir+", false)")

	f = fakeAt() // no: it says where the plan is and how to hand it in later
	s, dir = toTheTalk(t, f)
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "TASK.md"), []byte("# A page for my guests\n"), 0o644)
	s.back("0")
	s.see("Put it in line now?")
	s.press("n")
	s.see("Your plan is kept in ~/guests/TASK.md. To hand it in later, press n and give that path.")
	if f.Count("Add") != 0 {
		t.Fatal("it was put in line after a no")
	}
}

// A talk that was left with quit, or that failed, ends on the page it began on, and the page says what that means.
func TestBackFromATalkWithoutAPlan(t *testing.T) {
	s, _ := toTheTalk(t, fakeAt())
	s.back("130")
	s.see("New task", "You are back from the talk. The plan is not finished, and your answers are kept: the same choice goes on with it.")
	s.see("A page for my guests")

	s, _ = toTheTalk(t, fakeAt())
	s.back("3")
	s.see("New task", "You are back from the talk. The plan was not made. Choose another way, or try it again.")

	s, _ = toTheTalk(t, fakeAt()) // it ended well and left nothing: said, and not "your plan is written"
	s.back("0")
	s.see("New task", "You are back from the talk. It ended without a plan")
}

// The line names a folder as it is, and the home folder of a person can be a link to it (on a Mac, every temporary folder is one). The
// plan in line was not found then, and the screen offered to put it in line a second time.
func TestThePlanInLineIsFoundThroughALink(t *testing.T) {
	f := fakeAt()
	s, dir := toTheTalk(t, f)
	real := filepath.Join(t.TempDir(), "guests")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, dir); err != nil {
		t.Skip(err)
	}
	os.WriteFile(filepath.Join(real, "TASK.md"), []byte("# A page for my guests\n"), 0o644)
	if full, err := filepath.EvalSymlinks(real); err == nil {
		real = full
	}
	f.Update(func(f *engine.Fake) {
		f.TaskList = append(f.TaskList, engine.Task{ID: 6, Goal: "A page for my guests", Dir: real, Status: engine.Waiting})
	})
	s.back("0")
	s.see("Your plan is in line as task 6.")
	s.not("Put it in line now?")
}

// Back from a talk that was left, the choice was still "We talk it through first", and the cursor stood two fields above it, in the wish:
// "the same choice goes on with it" was three keys away. The person comes back to the field they left.
func TestALeftTalkGoesOnWithOneKey(t *testing.T) {
	f := fakeAt()
	s, _ := toTheTalk(t, f)
	s.press("enter")
	s.until("the talk begins", func() bool { return f.Count("Plan") == 1 })
	s.back("130")
	s.see("You are back from the talk. The plan is not finished", "› We talk it through first", "enter go on")
	s.press("enter")
	s.until("the talk goes on", func() bool { return f.Count("Plan") == 2 })
}

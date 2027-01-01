package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

// What two audits of the screen found on 1 January 2027, by using it.

func TestTheFilterShowsOnlyWhatContainsTheWord(t *testing.T) {
	x := start(t, fakeAt(), 100, 34)
	x.see("Say hello in three")
	x.press("/")
	x.write("DIARY")
	x.press("enter")
	x.see("Only tasks with “DIARY”: 1 of 5")
	if got := holds("sdr", []string{"Sort the diary entries"}); got != nil {
		t.Error("letters that are strewn over the text were found")
	}
}

func TestNothingIsWorkedOnInATaskThatIsOver(t *testing.T) {
	p := &taskPage{app: New(fakeAt(), options), task: engine.Task{Status: engine.Failed, Project: engine.Project{Exists: true, Steps: []engine.Step{{ID: 1, Status: "active"}}}}}
	text := ""
	for _, l := range p.stepLines(80) {
		text += l.text + "\n"
	}
	if strings.Contains(text, "being worked on") || !strings.Contains(text, "the work stopped here") {
		t.Error(text)
	}
}

func TestACommandForTheServerThatIsNotThereIsNotSaved(t *testing.T) {
	for text, good := range map[string]bool{"": true, "no-such-program --x": false, "sh -c true": true, "A=1 sh": true} {
		if err := goodCommand(text); (err == nil) != good {
			t.Errorf("%q: %v", text, err)
		}
	}
}

func TestWhatNothingCheckedHasTheMarkOfTheUnproven(t *testing.T) {
	for _, from := range []string{"none", "file"} {
		if got := stepState(engine.Step{Status: "done", CheckFrom: from}).mark; got != "?" {
			t.Errorf("%s: %s", from, got)
		}
	}
}

// A task that was repaired the next morning had "worked" the whole night.
func TestAPauseIsNoWork(t *testing.T) {
	day := 24 * time.Hour
	task := engine.Task{Status: engine.Running, Project: engine.Project{Exists: true, Created: noon.Add(-day), Began: noon.Add(-2 * time.Minute), Worked: 3 * time.Minute}}
	if got := howLong(&task, noon); got != "5 min" {
		t.Error(got)
	}
	task.Status, task.Project.Ended = engine.Finished, noon.Add(time.Minute)
	if got := howLong(&task, noon.Add(day)); got != "6 min" {
		t.Error(got)
	}
	task.Project.Began, task.Project.Worked = time.Time{}, 0 // an older record
	if got := howLong(&task, noon); got != "24 h 1 min" {
		t.Error(got)
	}
}

// The picture of the line is older than the line: the key did nothing.
func TestStartLooksAtTheLineAndNotAtItsPicture(t *testing.T) {
	f := fakeAt()
	f.Update(func(f *engine.Fake) {
		f.Running = false
		for i := range f.TaskList {
			f.TaskList[i].Status = engine.Finished
		}
	})
	s := newSim(t, f, 100, 30)
	s.see("Queue stopped")
	s.press("s")
	s.see("Nothing waits in line")
	for i := range s.a.tasks {
		s.a.tasks[i].Status = engine.Finished
	}
	f.Update(func(f *engine.Fake) { f.TaskList[0].Status = engine.Waiting })
	s.press("s")
	s.see("Queue running")
	wasCalled(t, f, "StartQueue()")
}

func TestTheHomeFolderIsNotOfferedAndWhatWasTypedIsKept(t *testing.T) {
	home := t.TempDir()
	for n := range 40 {
		if err := os.Mkdir(filepath.Join(home, fmt.Sprintf("d%02d", n)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s := newSim(t, fakeAt(), 80, 24)
	s.see("Server up")
	s.a.opt.Home, s.a.opt.Dir = home, filepath.Join(home, "picked")
	s.press("n", "ctrl+o")
	s.see("Make “picked” in here", "d00/", "1 of 41")
	s.not("Take this folder")
	s.press("down", "enter")
	s.see("Take this folder")
	s.press("enter")
	s.see("What do you want?")
	if got, want := s.a.create.path(), filepath.Join(home, "d00", "picked"); got != want {
		t.Errorf("%q, not %q", got, want)
	}
}

func TestSeveralLinesInAFieldWithOne(t *testing.T) {
	s := newSim(t, fakeAt(), 80, 24)
	s.see("Server up")
	s.press("n")
	s.write("x")
	s.press("enter", "ctrl+u")
	s.send(tea.PasteMsg{Content: "\n ~/one \n~/two\n"})
	s.see("Only the first line was pasted")
	if got := s.a.create.dir; got != "~/one" {
		t.Errorf("%q", got)
	}
	s.press("shift+tab")
	s.send(tea.PasteMsg{Content: "a\nb"}) // there is room for more here
	if got := s.a.create.goal; !strings.Contains(got, "a\nb") {
		t.Errorf("%q", got)
	}
}

func TestTheCursorStaysOnItsTaskWhenTheFilterEnds(t *testing.T) {
	s := newSim(t, fakeAt(), 100, 30)
	s.see("Server up")
	s.press("j", "j")
	id, word := s.a.home.selected().ID, strings.ToLower(s.a.home.selected().Goal[:9])
	s.press("/")
	s.write(word)
	s.press("enter")
	s.press("esc")
	if got := s.a.home.selected(); got == nil || got.ID != id {
		t.Errorf("%d, not %d", got.ID, id)
	}
}

func TestAFolderFieldShowsItsBeginningAgain(t *testing.T) {
	s := newSim(t, fakeAt(), 40, 20)
	s.see("Server up")
	s.a.opt.Dir = "/srv/a/rather/long/way/down/to/the/garden"
	s.press("n")
	s.see("garden")
	s.send(tea.WindowSizeMsg{Width: 90, Height: 24})
	s.see("/srv/a/rather/long/way/down/to/the/garden")
}

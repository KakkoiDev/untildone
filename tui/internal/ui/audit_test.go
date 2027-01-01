package ui

import (
	"strings"
	"testing"
	"time"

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

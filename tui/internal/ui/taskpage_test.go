package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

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
	s.see("waiting, 2nd in line, goes on where it was", "not finished: the work stopped here") // the place is said since 3 January 2027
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
	s.see("waiting, 2nd in line, goes on where it was") // the place is said since 3 January 2027
	s.not("for 7 min", "took 7 min")
}

// The list of files was read once: what the run wrote while one looked never appeared, also not after its end.
func TestTheListOfFilesFollowsTheRun(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, ago time.Duration) {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(path, noon.Add(-ago), noon.Add(-ago))
	}
	f := fakeAt()
	f.Update(func(f *engine.Fake) { f.TaskList[2].Dir, f.Projects[dir] = dir, f.Projects[engine.FakeWorking] })
	s := newSim(t, f, 80, 24)
	s.openTask("counts", "f")
	s.see("There are no files yet")
	write("wc.py", time.Hour)
	s.tick()
	s.see("wc.py")
	write("zz.txt", 2*time.Hour)
	s.tick()
	s.see("zz.txt")
	s.press("down") // to zz.txt; a newer file then comes first, and the cursor stays on its file
	write("notes.txt", time.Minute)
	s.tick()
	s.see("notes.txt")
	if r, _ := s.a.current.(*files).list.SelectedItem().(fileRow); r.name != "zz.txt" {
		t.Fatalf("the cursor is on %q", r.name)
	}
	f.Update(func(f *engine.Fake) { // the run ends, and its last file comes with it
		f.TaskList[2].Status = engine.Finished
		p := f.Projects[dir]
		p.Alive, p.Status, p.Ended = false, "done", noon
		f.Projects[dir] = p
	})
	write("README.md", 0)
	s.tick()
	s.settle(200 * time.Millisecond)
	s.tick()
	s.see("README.md")
}

// With more files than are shown, those were left out that come late in the alphabet: the newest one could be missing.
func TestTheNewestFileIsAmongThoseShown(t *testing.T) {
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "data"), 0o755)
	for i := range mostFiles + 10 {
		path := filepath.Join(dir, "data", fmt.Sprintf("%04d.csv", i))
		os.WriteFile(path, []byte("1\n"), 0o644)
		os.Chtimes(path, noon.Add(-time.Hour), noon.Add(-time.Hour))
	}
	os.WriteFile(filepath.Join(dir, "main.py"), []byte("print(1)\n"), 0o644)
	got := filesIn(dir)
	if len(got.rows) != mostFiles || !got.more || got.rows[0].name != "main.py" {
		t.Fatalf("%d rows, more: %v, first: %s", len(got.rows), got.more, got.rows[0].name)
	}
}

// A repair from another terminal that no server took on left the old "done, every check passed" on the screen, in green, and the old report.
func TestARepairThatCouldNotStartIsNotShownAsDone(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 80, 40)
	s.openTask("hello", "4")
	s.see("done, every check passed", "done: 2/2 steps")
	f.Update(func(f *engine.Fake) {
		p := f.Projects[engine.FakeDone]
		p.Status, p.Why = "not started", "the key is missing or wrong"
		p.Steps = append(p.Steps[:2:2], engine.Step{ID: 3, Text: "Also print Hola", Status: "todo"})
		f.Projects[engine.FakeDone], f.Reports[engine.FakeDone] = p, ""
	})
	s.tick()
	s.see("could not start: the key is missing or wrong", "press r")
	s.not("every check passed", "done: 2/2 steps")
}

// late gives back what was read only when the test says so.
type late struct {
	engine.Engine
	asked, free chan struct{}
	once        atomic.Bool
}

func (l *late) Events(dir string, after int64) ([]engine.Event, int64, error) {
	if !l.once.Swap(true) { // the first one waits, also when the test is not listening yet: on a slow machine it never was, for 30 minutes
		l.asked <- struct{}{}
		<-l.free
	}
	return l.Engine.Events(dir, after)
}

// The next task began in the same folder just while the journal was read: that of the new one appeared, and stayed, on the page of the old.
func TestTheJournalOfTheNextTaskIsNotShownForTheOneBefore(t *testing.T) {
	f := fakeAt()
	e := &late{Engine: f, asked: make(chan struct{}), free: make(chan struct{})}
	s := newSim(t, e, 80, 24)
	s.openTask("hello")
	s.press("2")
	<-e.asked
	f.Update(func(f *engine.Fake) { // its record was moved away
		f.EventLog[engine.FakeDone] = []engine.Event{{Time: noon, Text: "The model wrote other.py."}}
		delete(f.Projects, engine.FakeDone)
	})
	s.run(s.a.read(true))
	s.see("There is no record of this task in its folder")
	e.free <- struct{}{}
	s.settle(200 * time.Millisecond)
	s.not("other.py")
	s.see("There is no record of this task in its folder")
}

// What is left out of a long conversation was shown as a question to which the model had answered nothing.
func TestANoteIsNoQuestionToTheModel(t *testing.T) {
	out := ""
	for _, l := range talkLines([]engine.Exchange{{New: []engine.Message{{Role: "note", Content: "A message of 9.0 MB is not shown."}}}}, nil, 80) {
		out += l.lead + l.text + "\n"
	}
	if out != " A message of 9.0 MB is not shown.\n" {
		t.Fatal(out)
	}
	if first := talkLines([]engine.Exchange{{Left: "Older messages are not shown."}}, nil, 80)[0].text; first != "Older messages are not shown." {
		t.Fatal(first)
	}
}

// A folder that was moved to another disk, with a link in its old place, was said to have no files.
func TestTheFilesOfALinkedFolderAreShown(t *testing.T) {
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "disk"), 0o755)
	os.WriteFile(filepath.Join(dir, "disk", "main.py"), []byte("print(1)\n"), 0o644)
	os.Symlink("disk", filepath.Join(dir, "app"))
	if got := filesIn(filepath.Join(dir, "app")); len(got.rows) != 1 || got.rows[0].name != "main.py" {
		t.Fatalf("%+v", got)
	}
}

// Found by using it: to have a file written, untildone begins the answer of the model itself, with "```text". The page showed that
// under "To the model", as if somebody had said it, and an earlier answer of the model in the same way.
func TestWhatTheModelSaidIsNotShownAsSaidToIt(t *testing.T) {
	said := func(list []engine.Message) (heads []string) {
		for _, l := range talkLines([]engine.Exchange{{New: list, Reply: "```\nhello\n```"}}, nil, 80) {
			if l.lead == " " && l.tone == bold {
				heads = append(heads, l.text)
			}
		}
		return heads
	}
	got := said([]engine.Message{{Role: "system", Content: "You write one file."}, {Role: "user", Content: "Write hello.txt."}, {Role: "assistant", Content: "```text\n"}})
	if want := []string{"The task and the rules", "To the model", "The answer was begun for the model with"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
	got = said([]engine.Message{{Role: "assistant", Content: "I wrote hello.txt."}, {Role: "user", Content: "Its check fails."}})
	if want := []string{"The model had answered before", "To the model"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

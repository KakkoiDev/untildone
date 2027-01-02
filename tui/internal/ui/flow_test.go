package ui

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
	"github.com/charmbracelet/x/ansi"
)

func called(f *engine.Fake, prefix string) bool {
	return slices.ContainsFunc(f.Calls(), func(c string) bool { return strings.HasPrefix(c, prefix) })
}

func stopped(f *engine.Fake) { f.Running = false; f.TaskList[2].Status = engine.Waiting }

// openTask goes to the page of a task by a word in its goal.
func (s *sim) openTask(word string, keys ...string) {
	s.t.Helper()
	s.see("Server up")
	for i, it := range s.a.home.list.Items() {
		if strings.Contains(it.(row).Goal, word) {
			s.a.home.list.Select(i)
		}
	}
	s.press("enter")
	s.press(keys...)
}

func (s *sim) focus(key string) {
	s.t.Helper()
	s.until("the field "+key, func() bool { return s.a.create.form.GetFocusedField().GetKey() == key })
}

func (s *sim) toEditor() {
	s.t.Helper()
	s.see("Server up")
	s.press("n")
	s.write("Count words")
	s.press("enter")
	s.focus("dir")
	s.press("enter")
	s.focus("how")
	s.press("enter")
	s.see("## Steps")
}

func TestCreatePutsTheTaskInLine(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 80, 24)
	s.toEditor()
	s.press("ctrl+s")
	s.see("Do these checks prove")
	s.press("up", "enter") // it begins at "No, I change them", because one of the checks has a problem
	s.see("Your task is in line.", "Count words")
	const file = "/home/ada/projects/garden/TASK.md"
	if !called(f, "Add("+file+", /home/ada/projects/garden, false)") {
		t.Fatal(f.Calls())
	}
	if got := s.a.home.selected().Goal; got != "Count words" {
		t.Fatalf("the cursor is on %q", got)
	}
	s.press("n")
	s.see("What do you want?", "A script that sums")
}

func TestCreateByHand(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 80, 24)
	s.see("Server up")
	s.press("n")
	s.write("Sort it")
	s.press("enter")
	s.focus("dir")
	s.press("enter")
	s.focus("how")
	s.press("down", "down", "enter") // "I write them myself" is the third way since 3 January 2027
	s.see("# Sort it", example)
	if called(f, "Draft") {
		t.Fatal("the model was asked")
	}
	s.press("ctrl+s")
	s.see("Replace") // the example is not a step
	if called(f, "Check") {
		t.Fatal("the example was checked")
	}
}

// The next keys are often there before anything a command sends back: fast typists, slow machines, ssh.
func TestTypingAheadInTheForm(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 80, 24)
	s.see("Server up")
	s.press("n")
	s.write("Greet in a hurry")
	s.press("enter", "ctrl+u")
	s.write("~/fast")
	s.press("enter", "down", "down", "enter") // "I write them myself" is the third way since 3 January 2027
	s.see("2 of 3", "# Greet in a hurry")
	if got := s.a.create.path(); got != "/home/ada/fast" {
		t.Fatal(got)
	}
	s.press("esc", "enter", "enter", "shift+tab", "ctrl+u")
	s.write("~/other")
	s.press("shift+tab", "shift+tab", "tab", "tab", "tab", "enter")
	s.see("2 of 3")
	if got := s.a.create.path(); got != "/home/ada/other" {
		t.Fatal(got)
	}
}

func TestTypingAheadInTheSettings(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 80, 24)
	s.see("Server up")
	s.press("o", "ctrl+u")
	s.write("localhost:7000/v1")
	s.press("enter", "enter", "down", "enter", "ctrl+u")
	s.write("3")
	s.press("enter")
	s.write("sh serve it")
	s.press("enter")
	s.see("Settings saved.")
	if got := f.Settings(); got.URL != "http://localhost:7000/v1" || got.Hours != 3 || got.ServerCmd != "sh serve it" || !got.NoSearch {
		t.Fatalf("%+v", got)
	}
}

func TestAFormAlwaysHasAFieldToTypeIn(t *testing.T) {
	s := newSim(t, fakeAt(), 80, 24)
	s.see("Server up")
	s.press("n")
	r := rand.New(rand.NewPCG(1, 2))
	keys := []string{"enter", "enter", "tab", "shift+tab", "ctrl+u", "down", "up", "a", "backspace"}
	presses := 3000
	if raceOn {
		presses = 300
	}
	for range presses {
		k := keys[r.IntN(len(keys))]
		s.press(k)
		if s.a.create.stage != asking {
			s.press("esc")
			s.a.create.steps.SetValue("")
		}
		if !strings.Contains(s.a.create.view(), "┃") {
			t.Fatalf("no field is active after %s\n%s", k, s.a.compose())
		}
	}
}

func TestDraftCanBeCancelled(t *testing.T) {
	f := fakeAt()
	f.SetDelay("Draft", 300*time.Millisecond)
	s := newSim(t, f, 80, 24)
	s.see("Server up")
	s.press("n")
	s.write("Count words")
	s.press("enter")
	s.focus("dir")
	s.press("enter")
	s.focus("how")
	s.press("enter")
	s.see("The model writes the steps")
	s.press("esc")
	s.see("What do you want?", "Count words")
	s.settle(400 * time.Millisecond)
	s.not("## Steps") // the late answer changes nothing
}

func TestDraftFailsAndNothingIsLost(t *testing.T) {
	f := fakeAt()
	f.SetError("Draft", errors.New("the model gave no usable steps"))
	s := newSim(t, f, 80, 24)
	s.see("Server up")
	s.press("n")
	s.write("Count words")
	s.press("enter")
	s.focus("dir")
	s.press("enter")
	s.focus("how")
	s.press("enter")
	s.see("No steps came. The model gave no usable steps.", "I write them myself", "Count words")
}

func TestChecksCanBeSkipped(t *testing.T) {
	f := fakeAt()
	f.SetDelay("Check", day)
	s := newSim(t, f, 80, 24)
	s.toEditor()
	s.press("ctrl+s")
	s.see("Trying every check")
	s.press("esc")
	s.see("The checks were not tried.", "Do these checks prove")
	s.press("enter")
	s.see("Your task is in line.")
}

func TestHalfWrittenTaskIsKept(t *testing.T) {
	s := newSim(t, fakeAt(), 80, 24)
	s.toEditor()
	s.write("MINE ")
	s.press("esc")
	s.see("Go on with the steps I have")
	s.press("esc")
	s.see("Tasks")
	s.press("n")
	s.see("Go on with the steps I have", "Count words")

	s.press("ctrl+c")
	s.see("Press ctrl+c again")
	if s.settle(20 * time.Millisecond); s.quit {
		t.Fatal("the text is lost")
	}
	s.press("q") // any other key goes on, and does nothing else
	s.not("Press ctrl+c again", "lose what you wrote?")
	s.press("esc", "q")
	s.see("lose what you wrote?")
	s.press("n")
	s.not("lose what you wrote?")
	s.press("ctrl+c", "ctrl+c")
	s.settle(50 * time.Millisecond)
	if !s.quit {
		t.Fatal("ctrl+c twice does not quit")
	}
}

func TestNotAddedKeepsTheText(t *testing.T) {
	f := fakeAt()
	f.SetError("Add", errors.New("no space left on device"))
	s := newSim(t, f, 80, 24)
	s.toEditor()
	s.press("ctrl+s")
	s.see("Do these checks prove")
	s.press("up", "up", "enter")
	s.see("It is not in line: No space left on device.")
	f.SetError("Add", nil)
	s.press("enter")
	s.see("Your task is in line.")
}

func TestFoldersThatAreRefused(t *testing.T) {
	for _, dir := range []string{"~", "/", " ", "~/"} {
		s := newSim(t, fakeAt(), 80, 24)
		s.see("Server up")
		s.press("n")
		s.write("Count words")
		s.press("enter")
		s.focus("dir")
		s.press("ctrl+u")
		s.write(dir)
		s.press("enter")
		s.settle(30 * time.Millisecond)
		if got := s.a.create.form.GetFocusedField().GetKey(); got != "dir" {
			t.Errorf("%q is taken for a folder", dir)
		}
	}
}

func TestFolderPicker(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"garden/beds", "garden/.hidden", "garden/tools"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s := newSim(t, fakeAt(), 80, 24)
	s.see("Server up")
	s.a.opt.Dir = filepath.Join(root, "garden", "not", "there") // opens at the nearest one that is there
	s.press("n")
	s.press("ctrl+o")
	s.see("Pick a folder", "Make “not/there” in here", "Take this folder", "beds/", "tools/")
	s.not(".hidden")
	s.press("down", "down", "enter")
	s.until("beds", func() bool { return strings.HasSuffix(s.a.current.(*folders).path, "/garden/beds") })
	s.press("left")
	s.see("tools/")
	s.press("left")
	s.see("garden/")
	s.press("down", "down", "enter")
	s.see("tools/")
	s.press("down", "enter")
	s.see("What do you want?")
	if got, want := s.a.create.path(), filepath.Join(root, "garden"); got != want {
		t.Fatalf("%q, not %q", got, want)
	}
}

func TestRemoveAsksFirst(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 80, 24)
	s.see("Server up")
	s.press("x")
	s.see("Stop the queue first")
	s.press("down", "x")
	s.see("Remove “Sort the diary entries by date”", "Its folder and all files stay")
	for _, k := range []string{"n", "esc", "enter", "q"} {
		s.press(k)
		s.not("Its folder and all files stay")
		s.press("x")
	}
	s.press("j", "a", "x") // no answer
	s.see("Its folder and all files stay")
	if called(f, "Remove") || s.quit {
		t.Fatal(f.Calls())
	}
	s.press("y")
	s.see("Removed.")
	s.until("the task gone", func() bool { return !strings.Contains(s.text(), "Sort the diary") })
	if !called(f, "Remove(4)") {
		t.Fatal(f.Calls())
	}
}

// onScreen are the tasks as the list has them.
func (s *sim) onScreen() string {
	out := []string{}
	for _, it := range s.a.home.list.Items() {
		out = append(out, fmt.Sprint(it.(row).ID))
	}
	return strings.Join(out, " ")
}

func TestMoveAWaitingTask(t *testing.T) {
	f := fakeAt()
	f.Add("make seven", "/seven", false) // 6
	f.Add("make eight", "/eight", false) // 7
	s := newSim(t, f, 80, 24)
	s.see("Server up")
	if got := s.onScreen(); got != "3 4 6 7 5 2 1" {
		t.Fatal(got)
	}
	s.press("K") // the one that runs
	s.see("being worked on and keeps its place")
	s.press("down")
	s.see("K J move")
	for _, c := range [][3]string{{"J", "one place down", "3 6 4 7 5 2 1"}, {"L", "to the end", "3 6 7 4 5 2 1"}, {"shift+up", "one place up", "3 6 4 7 5 2 1"},
		{"F", "to the front", "3 4 6 7 5 2 1"}, {"shift+down", "one place down", "3 6 4 7 5 2 1"}, {"K", "one place up", "3 4 6 7 5 2 1"}} {
		s.press(c[0])
		s.see(c[1])
		s.until("the new order "+c[2], func() bool { return s.onScreen() == c[2] })
		if s.a.home.selected().ID != 4 {
			t.Fatal("the cursor left the task")
		}
	}
	before := f.Count("Move")
	s.press("K")
	s.see("the first of those that wait already")
	s.press("F")
	s.press("down", "down", "J")
	s.see("the last one already")
	s.press("down", "F")
	s.see("This task is over")
	if n := f.Count("Move") - before; n != 0 || before != 6 {
		t.Fatal(before, n, f.Calls())
	}
	f.SetError("Move", errors.New("task 6 cannot go before task 4"))
	s.press("up", "up", "K")
	s.see("Task 6 cannot go before task 4")
}

func TestStartAndStop(t *testing.T) {
	f := fakeAt()
	f.Update(stopped)
	s := newSim(t, f, 80, 24)
	s.see("Queue stopped", "Press s to start")
	s.press("s")
	s.see("Queue running", "The queue is running.")
	f.SetDelay("StopQueue", 80*time.Millisecond)
	s.press("s", "s", "s") // once is enough
	s.see("Stopping the queue")
	s.see("Queue stopped", "Nothing is lost")
	if n := f.Count("StopQueue"); n != 1 {
		t.Fatal("stopped", n, "times")
	}
}

func TestAServerWithoutAModelOrWithAHalfAddress(t *testing.T) {
	for _, c := range []struct {
		server engine.Server
		says   string
	}{
		{engine.Server{Up: true}, "it has no model yet. With Ollama: ollama pull qwen3:1.7b"},
		{engine.Server{Error: "Something answers at http://127.0.0.1:11434, but it has no list of models. The address mostly ends in /v1."}, "The address mostly ends in /v1."},
	} {
		f := fakeAt()
		f.Update(func(f *engine.Fake) {
			stopped(f)
			f.TaskList = nil
			for at := range f.Servers {
				f.Servers[at] = c.server
			}
		})
		s := newSim(t, f, 80, 24)
		s.see("No tasks yet")
		s.see(c.says)
		s.press("o")
		s.see(c.says)
	}
}

func TestStartWithoutServerSaysWhatToDo(t *testing.T) {
	f := fakeAt()
	f.Update(func(f *engine.Fake) { stopped(f); f.Servers = nil })
	s := newSim(t, f, 80, 24)
	s.see("No server")
	s.press("s")
	s.see("Starting the queue")
	s.see("Ollama does not answer at http://127.0.0.1:11434/v1. Start it, or change the address in Settings (press o).")
	if f.Count("StartQueue") != 0 {
		t.Fatal("it was started without a server")
	}
	f.Update(func(f *engine.Fake) { f.Config.ServerCmd = "llama-server" })
	s.tick()
	s.until("the setting", func() bool { return s.a.settings.ServerCmd != "" })
	s.press("s") // untildone starts the server itself
	s.see("The queue is running.")
}

func TestStartWithoutEngine(t *testing.T) {
	f := fakeAt()
	f.Update(stopped)
	f.SetError("Version", errors.New("untildone is not installed. Install it with: go install github.com/KakkoiDev/untildone/cmd/untildone@latest"))
	s := newSim(t, f, 80, 24)
	s.see("untildone is not installed")
	s.press("s")
	s.see("untildone is not installed")
	if f.Count("StartQueue") != 0 {
		t.Fatal("started")
	}
	f.SetError("Version", nil) // it is installed meanwhile
	s.clock.add(31 * time.Second)
	s.tick()
	s.until("no complaint", func() bool { return s.a.missing == "" })
}

func TestFilter(t *testing.T) {
	s := newSim(t, fakeAt(), 80, 24)
	s.see("Server up")
	s.press("/")
	s.write("diary")
	s.settle(30 * time.Millisecond)
	s.press("enter")
	s.see("Only tasks with “diary”: 1 of 5.")
	s.not("three languages")
	s.press("esc")
	s.see("three languages")
}

func TestTypingAheadInTheFilter(t *testing.T) {
	for range 5 {
		s := newSim(t, fakeAt(), 80, 24)
		s.see("Server up")
		s.press("/")
		s.write("diary")
		if n := len(s.a.home.list.VisibleItems()); n != 1 {
			t.Fatal(n, "tasks match")
		}
		s.press("enter", "enter")
		if got := s.a.current.title(); got != "Task 4" {
			t.Fatal(got)
		}
	}
}

func TestSettings(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 80, 24)
	s.see("Server up")
	s.press("o")
	s.see("It has 3 models.")
	s.press("esc")
	s.see("Tasks") // nothing was changed, so nothing is asked

	s.press("o")
	s.see("It has 3 models.")
	s.press("ctrl+u")
	s.write("localhost:9999/v1")
	s.press("esc")
	s.see("Leave without saving")
	s.press("n")
	s.press("ctrl+t")
	s.see("No model server answers at http://localhost:9999/v1.")
	f.SetError("Save", errors.New("permission denied"))
	s.press("ctrl+s")
	s.see("Not saved: Permission denied.")
	f.SetError("Save", nil)
	s.press("ctrl+s")
	s.see("Settings saved.")
	if f.Settings().URL != "http://localhost:9999/v1" {
		t.Fatalf("%+v", f.Settings())
	}
	s.see("No server")
	s.clock.add(2 * time.Second)
	s.press("down")
	s.see("No model server answers at http://localhost:9999/v1") // the state of the old address is not shown for the new one
}

func TestModelsAppearWithTheAnswerOfTheServer(t *testing.T) {
	s := newSim(t, fakeAt(), 80, 24)
	s.see("Server up")
	s.press("o")
	page := s.a.current.(*setup)
	s.until("the answer", func() bool { return page.server.Up })
	if !strings.Contains(s.text(), "llama3.2:3b") {
		t.Fatalf("the models are not shown\n%s", s.a.compose())
	}
}

func TestSettingsRefusesBadHours(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 80, 24)
	s.see("Server up")
	s.press("o")
	s.see("It has 3 models.")
	s.a.current.(*setup).hours = "soon"
	s.press("ctrl+s")
	s.see("Give a number of hours above 0")
	if called(f, "Save") {
		t.Fatal(f.Calls())
	}
}

func TestSearchInTheConversation(t *testing.T) {
	s := newSim(t, fakeAt(), 80, 24)
	s.openTask("counts", "3")
	s.see("The model answers")
	s.press("/")
	s.write("zzz")
	s.press("enter")
	s.see("“zzz” is not in here.")
	s.press("/")
	s.write("model")
	s.press("enter")
	s.see("“model”: ")
	s.press("n", "N", "esc")
	s.not("“model”: ")
	if s.a.current.title() == "Tasks" {
		t.Fatal("esc left the page, not the search")
	}
}

// --- it never freezes

func TestKeysAnswerWhileTheEngineHangs(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 80, 24)
	s.see("Server up")
	for _, m := range []string{"Tasks", "Report", "Events", "Exchanges", "Draft", "Check", "SaveTask", "Add", "Remove", "Move", "StartQueue", "StopQueue", "Settings", "Save", "Probe", "Version"} {
		f.SetDelay(m, day)
	}
	s.tick()
	s.press("down", "enter")
	s.see("Task 4")
	s.press("1", "2", "3", "4", "esc", "o")
	s.see("Settings")
	s.press("esc", "s")
	s.see("Stopping the queue")
	s.press("?")
	s.see("Help")
	s.press("esc", "ctrl+c")
	s.settle(50 * time.Millisecond)
	if !s.quit {
		t.Fatal("no way out")
	}
}

func TestSlowReadsDoNotPileUp(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 80, 24)
	s.see("Server up")
	f.SetDelay("Tasks", 200*time.Millisecond)
	before := f.Count("Tasks")
	for range 50 {
		s.tick()
	}
	s.settle(250 * time.Millisecond)
	if n := f.Count("Tasks") - before; n != 1 {
		t.Fatalf("%d reads for 50 ticks during one read", n)
	}
	s.openTask("counts", "2")
	f.SetDelay("Events", 200*time.Millisecond)
	s.settle(250 * time.Millisecond)
	before = f.Count("Events")
	for range 50 {
		s.tick()
	}
	s.settle(250 * time.Millisecond)
	if n := f.Count("Events") - before; n != 1 {
		t.Fatalf("%d reads of the journal", n)
	}
}

// --- it never shows old state as if it were current

func TestOldStateIsCalledOld(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 80, 24)
	s.see("Server up")
	s.not("Read ")
	f.SetDelay("Tasks", day)
	s.tick()
	s.clock.add(12 * time.Second)
	s.tick()
	s.see("! Read 12 s ago")
}

func TestOldStateIsCalledOldWhenReadingFails(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 80, 24)
	s.see("Server up")
	f.SetError("Tasks", errors.New("permission denied"))
	s.tick()
	s.see("could not be read: Permission denied.", "Sort the diary")
	s.clock.add(12 * time.Second)
	s.tick()
	s.settle(30 * time.Millisecond)
	s.see("! Read 12 s ago")
	f.SetError("Tasks", nil)
	s.tick()
	s.until("fresh", func() bool {
		return !strings.Contains(s.text(), "ago") && !strings.Contains(s.text(), "could not be read")
	})
}

func TestAnswerFromBeforeAChangeIsNotShown(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 80, 24)
	s.see("Server up")
	s.a.read(false) // a read is on its way, it began before the removal
	old := snapshotMsg{tasks: s.a.tasks, running: true, settings: s.a.settings}
	f.Update(func(f *engine.Fake) {
		f.TaskList = slices.DeleteFunc(slices.Clone(f.TaskList), func(t engine.Task) bool { return t.ID == 4 })
	})
	s.send(doneMsg{say: "Removed."})
	s.a.tasks = slices.DeleteFunc(slices.Clone(s.a.tasks), func(t engine.Task) bool { return t.ID == 4 })
	s.send(old)
	if s.a.find(4) != nil {
		t.Fatal("the old answer brought the task back")
	}
	s.settle(30 * time.Millisecond)
	if s.a.find(4) != nil || s.a.reading.busy {
		t.Fatal("no new read")
	}
}

func TestRecordOfAnotherTaskIsNotShown(t *testing.T) {
	f := fakeAt()
	f.Update(func(f *engine.Fake) {
		f.EventLog[engine.FakePartly] = []engine.Event{{Time: noon, Text: "The first task speaks"}}
	})
	s := newSim(t, f, 80, 24)
	s.openTask("recipe", "2")
	s.see("The first task speaks")
	f.Update(func(f *engine.Fake) { delete(f.Projects, engine.FakePartly) }) // the engine says: this record belongs to a later task
	s.tick()
	s.see("There is no record of this task")
	s.not("The first task speaks")
	s.press("4")
	s.see("There is no record of this task")
}

func TestRecordThatIsNotReadYet(t *testing.T) {
	f := fakeAt()
	var record engine.Project
	f.Update(func(f *engine.Fake) {
		record = f.Projects[engine.FakePartly]
		delete(f.Projects, engine.FakePartly)
		f.TaskList[1].Unread = true
	})
	s := newSim(t, f, 80, 24)
	s.openTask("recipe")
	for _, k := range []string{"1", "2", "3", "4"} {
		s.press(k)
		s.see("Reading …")
		s.not("There is no record")
	}
	f.Update(func(f *engine.Fake) { f.Projects[engine.FakePartly] = record; f.TaskList[1].Unread = false })
	s.see("Report") // without waiting for the next look: the rest is fetched at once
}

func TestEmptyRecordsAreDescribedAsTheyAre(t *testing.T) {
	f := fakeAt()
	f.Update(func(f *engine.Fake) { delete(f.EventLog, engine.FakePartly); delete(f.Projects, engine.FakeWorking) })
	s := newSim(t, f, 80, 24)
	s.openTask("recipe", "2")
	s.see("Nothing was written down")
	s.not("yet")
	s.press("esc")
	s.openTask("counts", "1")
	s.see("The work is just beginning")
	s.not("waits for its turn")
	s.press("2")
	s.see("The work is just beginning")
}

func TestJournalThatWasReplaced(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 80, 24)
	s.openTask("counts", "2")
	s.until("lines", func() bool { return len(s.a.current.(*taskPage).events.pager.lines) > 0 })
	f.Update(func(f *engine.Fake) {
		f.EventLog[engine.FakeWorking] = []engine.Event{{Time: noon, Text: "A new beginning"}}
	})
	s.a.current.(*taskPage).events.next = 1 << 30
	s.tick()
	s.see("A new beginning")
	if n := len(s.a.current.(*taskPage).events.items); n != 1 {
		t.Fatal(n, "events")
	}
}

func TestTaskThatVanishes(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 80, 24)
	s.openTask("three lang")
	f.Update(func(f *engine.Fake) { f.TaskList = nil })
	s.tick()
	s.see("no longer in the list")
	s.press("esc")
	s.see("No tasks yet")
}

// --- what comes from the model

func TestNothingFromOutsideReachesTheTerminal(t *testing.T) {
	const evil = "\x1b]0;owned\x07\x1b[2J\x1b[31mred\u009b5m\u202e"
	f := fakeAt()
	f.Update(func(f *engine.Fake) {
		dir := engine.FakeWorking
		f.TaskList[2].Goal, f.TaskList[2].Result = evil, evil
		p := f.Projects[dir]
		p.Goal, p.Now, p.Model = evil+"\n"+evil, evil, evil
		p.Steps = []engine.Step{{ID: 1, Text: evil, Check: evil, LastCheck: evil, Status: "active"}}
		f.Projects[dir] = p
		f.EventLog[dir] = []engine.Event{{Time: noon, Text: evil}}
		f.Talk[dir] = []engine.Exchange{{Time: noon, New: []engine.Message{{Role: "user", Content: evil}}, Thinking: evil, Reply: evil, Cut: evil}}
		f.Servers[ollama] = engine.Server{Up: true, Models: []string{evil}}
		f.DraftText = evil
	})
	s := newSim(t, f, 80, 24)
	look := func() {
		t.Helper()
		s.settle(30 * time.Millisecond)
		out := s.a.compose()
		for _, bad := range []string{"\x1b]", "\x07", "\x1b[2J", "\x1b[31m", "\u009b", "\u202e"} {
			if strings.Contains(out, bad) {
				t.Fatalf("%q reaches the terminal from %q", bad, s.a.current.title())
			}
		}
	}
	s.see("Server up")
	look()
	s.press("enter")
	for _, k := range []string{"1", "2", "3", "4"} {
		s.press(k)
		look()
	}
	s.press("esc", "o")
	look()
	s.press("esc")
	s.toEditor2()
	look()
}

func (s *sim) toEditor2() {
	s.press("n")
	s.write("x")
	s.press("enter")
	s.focus("dir")
	s.press("enter")
	s.focus("how")
	s.press("enter")
	s.until("the editor", func() bool { return s.a.create.stage == editing })
}

// --- size and colours

func TestResizingAtAnyMoment(t *testing.T) {
	pages := map[string]func(s *sim){
		"tasks":        func(s *sim) {},
		"steps":        func(s *sim) { s.openTask("recipe") },
		"activity":     func(s *sim) { s.openTask("recipe", "2") },
		"conversation": func(s *sim) { s.openTask("counts", "3") },
		"result":       func(s *sim) { s.openTask("recipe", "4") },
		"form":         func(s *sim) { s.press("n") },
		"editor":       func(s *sim) { s.toEditor() },
		"placing":      func(s *sim) { s.toEditor(); s.press("ctrl+s"); s.see("Do these checks prove") },
		"settings":     func(s *sim) { s.press("o") },
		"help":         func(s *sim) { s.press("?") },
		"question":     func(s *sim) { s.press("down", "x") },
	}
	for name, go_ := range pages {
		t.Run(name, func(t *testing.T) {
			s := newSim(t, fakeAt(), 80, 24)
			s.see("Server up")
			go_(s)
			s.settle(30 * time.Millisecond)
			before := ansi.Strip(s.a.compose())
			step := 3
			if raceOn {
				step = 23
			}
			for w := 0; w <= 130; w += step {
				for _, h := range []int{0, 1, 5, 8, 9, 12, 16, 24, 50} {
					s.send(tea.WindowSizeMsg{Width: w, Height: h})
					fits(t, s.a, []string{name})
				}
			}
			s.send(tea.WindowSizeMsg{Width: 80, Height: 24})
			s.settle(30 * time.Millisecond)
			if after := ansi.Strip(s.a.compose()); after != before {
				t.Fatalf("the page is another one after resizing\n%s\n--- was\n%s", after, before)
			}
		})
	}
}

func TestEveryFieldCanBeReachedInASmallWindow(t *testing.T) {
	f := fakeAt()
	f.Update(func(f *engine.Fake) { f.Config.ServerCmd = "my-own-server" })
	for _, size := range [][2]int{{80, 24}, {40, 12}, {30, 8}} {
		s := newSim(t, f, size[0], size[1])
		s.until("the server", s.a.known)
		s.press("o")
		page := s.a.current.(*setup)
		s.until("the models", func() bool { return page.server.Up })
		for _, step := range [][2]string{{"url", "http://127"}, {"model", "qwen2.5-coder"}, {"search", "Yes, and show me"}, {"hours", "1"}, {"command", "my-own-server"}} {
			s.until("the field "+step[0], func() bool { return page.form.GetFocusedField().GetKey() == step[0] })
			s.settle(20 * time.Millisecond)
			if body := ansi.Strip(page.view()); !strings.Contains(body, step[1]) || !strings.Contains(body, "┃") {
				t.Errorf("%v: %s is not visible:\n%s", size, step[0], body)
			}
			if step[0] != "command" {
				s.press("enter")
			}
		}
	}
}

func TestTheFormFitsTheWindowAtOnce(t *testing.T) {
	s := newSim(t, fakeAt(), 40, 24)
	s.see("Server up")
	s.press("n")
	s.send(tea.WindowSizeMsg{Width: 120, Height: 40}) // nothing else happens after this
	if !strings.Contains(ansi.Strip(s.a.compose()), "A script that sums sales.csv by month, and a README") {
		t.Fatal(s.a.compose())
	}
}

func TestTheListStaysWhileItIsReadAgain(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 80, 24)
	s.see("Server up")
	f.SetDelay("Tasks", 5*time.Millisecond)
	for i := range 60 {
		if i == 30 {
			f.SetError("Tasks", errors.New("the file is being written"))
		}
		s.tick()
		for _, goal := range []string{"counts words", "Sort the diary", "Port the script", "recipe notes", "three languages"} {
			if !strings.Contains(s.text(), goal) {
				t.Fatalf("%q is gone for a moment\n%s", goal, s.a.compose())
			}
		}
		s.settle(time.Duration(i%10) * time.Millisecond)
	}
}

func TestLightBackground(t *testing.T) {
	s := newSim(t, fakeAt(), 80, 24)
	s.see("Server up")
	dark := s.a.compose()
	s.send(tea.BackgroundColorMsg{Color: white{}})
	if light := s.a.compose(); light == dark {
		t.Fatal("the same colours on white")
	}
}

type white struct{}

func (white) RGBA() (r, g, b, a uint32) { return 0xffff, 0xffff, 0xffff, 0xffff }

func TestFarewell(t *testing.T) {
	f := fakeAt()
	s := newSim(t, f, 80, 24)
	s.see("Queue running")
	if got := s.a.Farewell(); !strings.Contains(got, "goes on working") {
		t.Fatal(got)
	}
	f.Update(stopped)
	s.tick()
	s.see("Queue stopped")
	if got := s.a.Farewell(); !strings.Contains(got, "2 tasks in line") {
		t.Fatal(got)
	}
	if got := newSim(t, emptyFake(), 80, 24).a.Farewell(); got != "" {
		t.Fatal(got)
	}
}

// The list and the task say how a task ended in the words of the report, and not in those that the queue kept from an earlier run.
func TestTheVerdictIsOnTheScreen(t *testing.T) {
	f := emptyFake()
	f.TaskList = []engine.Task{{ID: 1, Goal: "Count the words", Dir: "/home/ada/words", Status: engine.Finished, Result: "finished, some checks do not pass"}}
	f.Projects = map[string]engine.Project{"/home/ada/words": {Exists: true, Status: "done", Verdict: "UNPROVEN", Why: "everything was made, but nothing tested what step 1 made. Look at it yourself.",
		Steps: []engine.Step{{ID: 1, Text: "Write count.py", Status: "done", CheckFrom: "none"}}}}
	x := start(t, f, 80, 24)
	if s := x.see("UNPROVEN: everything was made"); strings.Contains(s, "do not pass") {
		t.Error("what the queue kept is shown too:\n", s)
	}
	x.press("enter").see("[Steps]", "UNPROVEN: everything was made, but nothing tested what step 1 made. Look at it yourself.")
}

// A rework is started from the command line, while the queue has the task as finished.
func TestAFinishedTaskThatIsWorkedOnSaysSo(t *testing.T) {
	f := emptyFake()
	f.TaskList = []engine.Task{{ID: 1, Goal: "Count the words", Dir: "/home/ada/words", Status: engine.Finished, Result: "done, every check passed"}}
	p := engine.Project{Exists: true, Status: "running", Alive: true, Now: "running a command or a check", Steps: []engine.Step{{ID: 1, Text: "Write count.py", Status: "active"}}}
	f.Projects = map[string]engine.Project{"/home/ada/words": p}
	x := start(t, f, 80, 24)
	if s := x.see("working: running a command or a check"); strings.Contains(s, "All work is over") || strings.Contains(s, "every check passed") {
		t.Error("the screen calls it over:\n", s)
	}
}

func TestAFinishedTaskWhoseReworkWasStoppedSaysSo(t *testing.T) {
	f := emptyFake()
	f.TaskList = []engine.Task{{ID: 1, Goal: "Count the words", Dir: "/home/ada/words", Status: engine.Finished, Result: "done, every check passed"}}
	f.Projects = map[string]engine.Project{"/home/ada/words": {Exists: true, Status: "interrupted", Steps: []engine.Step{{ID: 1, Text: "Write count.py", Status: "active"}}}}
	start(t, f, 80, 24).see("stopped before it was done")
}

// throughAtOnce is a queue whose work is done before the screen looks again.
type throughAtOnce struct{ *engine.Fake }

func (throughAtOnce) StartQueue() error { return nil }

func TestTheHeadSaysThatTheQueueStarts(t *testing.T) {
	f := fakeAt()
	f.Update(stopped)
	f.SetDelay("StartQueue", 500*time.Millisecond)
	x := start(t, f, 80, 24)
	x.see("Queue stopped", "Press s to start")
	x.press("s")
	if s := x.see("Starting the queue"); strings.Contains(s, "Queue stopped") {
		t.Error("the head still says stopped:\n", s)
	}
	x.see("Queue running", "The queue is running.")
}

func TestAQueueThatIsThroughAtOnceIsNotCalledRunning(t *testing.T) {
	f := fakeAt()
	f.Update(stopped)
	x := start(t, throughAtOnce{f}, 80, 24)
	x.see("Queue stopped", "Press s to start")
	x.press("s")
	time.Sleep(300 * time.Millisecond)
	if s := x.still(); strings.Contains(s, "The queue is running") {
		t.Error("it is over:\n", s)
	}
}

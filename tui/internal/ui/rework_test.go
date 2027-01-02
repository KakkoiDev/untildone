package ui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

func wasCalled(t *testing.T, f *engine.Fake, want string) {
	t.Helper()
	if !slices.Contains(f.Calls(), want) {
		t.Errorf("no %s in %q", want, f.Calls())
	}
}

func TestAPersonSaysWhatIsWrongInTheScreen(t *testing.T) {
	f := fakeAt()
	x := start(t, f, 100, 34)
	x.see("Turn my recipe notes")
	x.press("j", "j", "j") // running, waiting, could not run, partly
	x.press("enter")
	x.see("Task 2", "r repair")
	x.press("r")
	x.see("Repair", "What is wrong", "All of it", "2. Write one page for each recipe")
	x.write("one recipe is missing")
	x.press("enter", "j", "j", "enter")
	x.write("test -s out")
	x.press("enter")
	x.see("It is in line again", "waiting")
	wasCalled(t, f, "Rework(2, one recipe is missing, 2, test -s out)")
}

func TestACommandForSeveralOpenStepsNeedsTheStep(t *testing.T) {
	f := fakeAt()
	x := start(t, f, 100, 34)
	x.see("Turn my recipe notes")
	x.press("j", "j", "j", "r")
	x.see("All of it")
	x.press("enter", "enter")
	x.write("true")
	x.press("enter")
	x.see("Say which step this command is for")
	if f.Count("Rework") != 0 {
		t.Error("it was sent")
	}
	// Until the keys of a form followed its field, "new" stood on this very page ("ctrl+j new line"), and the line below was true before esc
	// was read. The way back to the list goes through the question, because something was typed.
	x.press("esc")
	x.see("Leave and lose what you wrote here?")
	x.press("y")
	x.see("n new", "Tasks")
	if f.Count("Rework") != 0 {
		t.Error("it was sent")
	}
}

func TestWhatPassedNeedsWords(t *testing.T) {
	f := fakeAt()
	x := start(t, f, 100, 34)
	x.see("Say hello in three")
	x.press("j", "j", "j", "j", "r")
	x.see("All of it")
	x.press("enter", "enter", "enter")
	x.see("Every check passed, so say what is wrong")
}

func TestATaskThatCouldNotRunIsTriedAgainAtOnce(t *testing.T) {
	f := fakeAt()
	x := start(t, f, 100, 34)
	x.see("Port the script")
	x.press("j", "j", "r")
	x.see("It is in line again")
	wasCalled(t, f, "Rework(5, , 0,)")
}

func TestAPersonSaysThatTheResultIsRight(t *testing.T) {
	f := fakeAt()
	f.Update(func(f *engine.Fake) {
		p := f.Projects[engine.FakeDone]
		p.Verdict, p.Why = "UNPROVEN", "only a test of the model"
		f.Projects[engine.FakeDone] = p
	})
	x := start(t, f, 100, 34)
	x.see("UNPROVEN")
	x.press("j", "j", "j", "j")
	x.see("a it is right")
	x.press("enter")
	x.see("Only you can say whether it is right")
	x.press("a")
	x.see("Have you looked at the result")
	x.press("y")
	x.see("Thank you. The checks run once more.")
	wasCalled(t, f, "Accept(1)")
}

func TestWhatFailedCannotBeCalledRight(t *testing.T) {
	task := engine.Task{Status: engine.Finished, Project: engine.Project{Verdict: "UNPROVEN", Steps: []engine.Step{{Status: "done", Check: "x", CheckFrom: "user"}}}}
	if canAccept(&task) {
		t.Error("the check is the person's already")
	}
	task.Project.Drafted = true
	if !canAccept(&task) {
		t.Error("the check is from a draft")
	}
	task.Project.Steps = append(task.Project.Steps, engine.Step{Status: "settled", Check: "y", CheckFrom: "user"})
	if canAccept(&task) {
		t.Error("a step did not pass")
	}
}

// The rules of the task were not tried, because the window of the model is small. The screen offered "it is right", thanked for it, and the
// task was UNPROVEN again, with nothing left to press.
func TestAYesThatChangesNothingIsNotAskedFor(t *testing.T) {
	f := fakeAt()
	f.Update(func(f *engine.Fake) {
		p := f.Projects[engine.FakeDone]
		p.Verdict, p.Why, p.Beyond = "UNPROVEN", "every check passes, but the rules of the task were not tried", true
		f.Projects[engine.FakeDone] = p
	})
	x := newSim(t, f, 100, 34)
	x.see("UNPROVEN")
	x.press("j", "j", "j", "j")
	if strings.Contains(x.text(), "a it is right") {
		t.Error("the yes of a person is asked for, and changes nothing")
	}
	x.press("a")
	x.see("Your yes would not prove this one")
}

// "Looks good" is not a repair. The page answered with a command of the shell, and did not say which key a yes has.
func TestAYesOnTheRepairPageNamesItsKey(t *testing.T) {
	f := fakeAt()
	f.Update(func(f *engine.Fake) {
		p := f.Projects[engine.FakeDone]
		p.Verdict, p.Why = "UNPROVEN", "only a test of the model"
		f.Projects[engine.FakeDone] = p
	})
	f.SetError("Rework", errors.New("your words ask for no change, so nothing was changed. If something is wrong, say what: untildone queue rework 1 \"...\""))
	s := newSim(t, f, 100, 34)
	s.see("UNPROVEN")
	s.press("j", "j", "j", "j", "r")
	s.write("Looks good")
	s.press("enter", "enter", "enter")
	s.see("press a")
	if strings.Contains(s.text(), "untildone queue rework") {
		t.Error("a command of the shell stands on the screen")
	}
}

// Whoever only presses enter says nothing: the checks that the model thought up stay the model's.
func TestUnreadChecksAreNotTakenForRead(t *testing.T) {
	for _, c := range []struct {
		keys   []string
		typed  string
		unread bool
	}{{[]string{"enter"}, "", true}, {[]string{"down", "enter"}, "", false}, {[]string{"enter"}, "  check: `grep -q 3 out.txt`\n", false}} {
		f := fakeAt()
		f.Checks = nil
		s := newSim(t, f, 100, 30)
		s.toEditor()
		if c.typed != "" {
			s.a.create.steps.MoveToEnd()
			s.a.create.steps.InsertString("- [ ] Write out.txt\n" + c.typed)
		}
		s.press("ctrl+s")
		s.see("Do these checks prove")
		s.press(c.keys...)
		s.see("Your task is in line")
		for _, text := range f.Saved {
			if strings.Contains(text, "<!-- untildone draft:") != c.unread {
				t.Errorf("%v %q: %s", c.keys, c.typed, text)
			}
		}
	}
}

func TestHelpIsAMenuAndKnowsWhereOneComesFrom(t *testing.T) {
	s := newSim(t, fakeAt(), 100, 34)
	s.see("Server up")
	s.press("?")
	s.see("First steps", "What the results mean", "All keys")
	s.press("down", "enter")
	s.see("A new task", "Who writes the steps?")
	s.press("esc", "esc")
	s.see("Queue running")
	s.press("n")
	s.write("Sum?")
	s.press("f1", "enter")
	s.see("Who writes the steps?")
	s.press("esc", "esc")
	s.see("Sum?", "1 of 3")
}

func TestTheFilesOfATaskCanBeRead(t *testing.T) {
	dir := t.TempDir()
	for name, text := range map[string]string{"app.py": "print('hi')\n", "sub/data.csv": "a,b\n", ".untildone/state.json": "{}", "pic.bin": "a\x00b"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	rows := filesIn(dir)
	names := []string{}
	for _, r := range rows.rows {
		names = append(names, r.name)
	}
	slices.Sort(names)
	if got := strings.Join(names, " "); got != "app.py pic.bin sub/data.csv" {
		t.Error(got)
	}
	if got := textOf(dir, "pic.bin"); got.text != "This file is no text." {
		t.Error(got.text)
	}
	f := emptyFake()
	f.TaskList = []engine.Task{{ID: 1, Goal: "An app", Dir: filepath.Join(dir, "sub"), Status: engine.Waiting}}
	x := start(t, f, 100, 30)
	x.see("An app")
	x.press("f")
	x.see("Files", "data.csv")
	x.press("enter")
	x.see("a,b")
	x.press("esc", "esc")
	x.see("Tasks")
}

func TestATaskFileIsOpenedForANewTask(t *testing.T) {
	path := filepath.Join(t.TempDir(), "TASK.md")
	if err := os.WriteFile(path, []byte("# Ready\n\n## Steps\n- [ ] Write it\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	x := start(t, emptyFake(), 140, 34)
	x.see("No tasks yet")
	x.press("n")
	x.see("What do you want?")
	x.write(path)
	x.press("enter", "enter", "enter")
	x.see("2 of 3", "# Ready", "Write it")
}

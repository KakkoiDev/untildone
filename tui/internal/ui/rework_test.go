package ui

import (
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
	x.press("esc")
	x.see("new")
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

func TestTheTestOfTheModelIsTakenOver(t *testing.T) {
	f := fakeAt()
	f.Update(func(f *engine.Fake) {
		p := f.Projects[engine.FakeDone]
		p.Verdict, p.Why = "UNPROVEN", "only a test of the model"
		f.Projects[engine.FakeDone] = p
	})
	x := start(t, f, 100, 34)
	x.see("UNPROVEN")
	x.press("j", "j", "j", "j", "enter")
	x.see("Press a when that test is right")
	x.press("a")
	x.see("Does this prove step 2?", "grep -q Bonjour")
	x.press("y")
	x.see("It is in line again")
	wasCalled(t, f, "Rework(1, , 2, python3 hello.py | grep -q Bonjour)")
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

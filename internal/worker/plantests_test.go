package worker

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

const ocrGoal = `Build an OCR app in Python, in the file ocr.py. It uses the program tesseract, which is installed.
A file that does not exist or is not an image gives a clear message on stderr and exit code 1.
Write tests for all of this in test_ocr.py. There are two images to test with: samples/receipt.png and samples/receipt.txt.
Write a README.md that explains how to use it.`

func planner(t *testing.T, goal string) *Worker {
	return &Worker{space: workspace.New(t.TempDir(), nil, 30), state: &task.State{Goal: goal}}
}

func TestBareName(t *testing.T) {
	for in, want := range map[string]string{"ocr.py (new file)": "ocr.py", "`a.py`": "a.py", "a b.txt [new]": "a b.txt", "ocr.py": "ocr.py", "photo (1).png": "photo (1).png",
		"notes (old)": "notes (old)", "": ""} {
		if got := bareName(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestAPlanHasWhatTheGoalNames(t *testing.T) {
	w := planner(t, ocrGoal)
	got := w.forgotten([]part{{key: "ocr.py", do: "Write ocr.py: the app"}})
	var names []string
	for _, p := range got {
		names = append(names, p.key)
	}
	if !slices.Equal(names, []string{"test_ocr.py", "README.md"}) {
		t.Fatalf("%+v", got)
	}
	os.WriteFile(under(w.space.Root, "README.md"), nil, 0o666)
	if got = w.forgotten([]part{{key: "ocr.py"}, {key: "test_ocr.py"}}); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestTestsComeAfterThePrograms(t *testing.T) {
	var got []string
	for _, p := range testsLast([]part{{key: "test_a.py"}, {key: "a.py"}, {key: "b_test.py"}, {key: "b.py"}, {key: "README.md"}}) {
		got = append(got, p.key)
	}
	if want := []string{"a.py", "b.py", "test_a.py", "b_test.py", "README.md"}; !slices.Equal(got, want) {
		t.Error(got)
	}
}

func TestTestsAreRun(t *testing.T) {
	w := planner(t, "")
	check := runsTests("test_x.py")
	for text, want := range map[string]bool{
		"import unittest\nclass T(unittest.TestCase):\n    def test_a(self): pass\n": true,
		"import unittest\nclass T(unittest.TestCase):\n    def test_a(self): 1/0\n":  false,
		"print('all good')\n": false,
		"":                    false,
	} {
		os.WriteFile(under(w.space.Root, "test_x.py"), []byte(text), 0o666)
		if code, out := w.space.Run(check, 60, false); (code == 0) != want {
			t.Errorf("%q: exit %d\n%s", text, code, out)
		}
	}
	if runsTests("latest.py") != "" || runsTests("tests/test_x.py") == "" || runsTests("x_test.py") == "" {
		t.Error("names")
	}
	w.state.Steps = []*task.Step{{ID: 1, Text: "Write tests for x.py in test_x.py"}, {ID: 2, Text: "Write x.py"}}
	if got := w.testCheck(w.state.Steps[0]); got != "" {
		t.Error("the tests cannot pass before the program is written:", got)
	}
	w.state.Steps[1].Status = "done"
	if got := w.testCheck(w.state.Steps[0]); got != check {
		t.Error(got)
	}
	if got := contains("ocr.py", []any{"ocr.py"}); got != "" {
		t.Error(got)
	}
}

func TestAProgramNeedNotNameTheExample(t *testing.T) {
	w := planner(t, "")
	os.MkdirAll(under(w.space.Root, "samples"), 0o777)
	os.WriteFile(under(w.space.Root, "samples/note.txt"), []byte("x"), 0o666)
	for check, want := range map[string]string{
		contains("ocr.py", []any{"samples/note.txt"}):                     "samples/note.txt",
		contains("ocr.py", []any{"def main", "samples/note.txt"}):         "samples/note.txt",
		contains("ocr.py", []any{"def main"}):                             "",
		contains("README.md", []any{"samples/note.txt"}):                  "",
		contains("test_ocr.py", []any{"samples/note.txt"}):                "",
		"python3 ocr.py samples/note.txt | grep -q x":                     "",
		"python3 ocr.py samples/note.txt | grep -qiF -- samples/note.txt": "",
	} {
		if got := w.onlyMentions(check); got != want {
			t.Errorf("%s: %q, want %q", check, got, want)
		}
	}
}

func TestAStepOfManyNotesStillMakesItsFile(t *testing.T) {
	text := "Create ocr.py with Tesseract that processes an image or a folder as specified.\nAlso: Write ocr.py: if IMAGE is given, print the text\nAlso: Write ocr.py: write a .txt file in the folder for each"
	if got := toMake(text); len(got) == 0 || got[0].name != "ocr.py" {
		t.Errorf("made: %v", got)
	}
	if got := toMake("Create temp.csv\nAlso: Delete temp.csv"); len(got) != 0 {
		t.Errorf("what is deleted at the end need not be there: %v", got)
	}
}

func TestAProgramIsNotSearchedForWords(t *testing.T) {
	w := planner(t, "")
	step := &task.Step{ID: 1, Text: "Create ocr.py that reads images"}
	w.state.Steps = []*task.Step{step}
	for check, bad := range map[string]bool{
		"grep -q 'import' ocr.py":                        true,
		"test -s ocr.py && grep -q 'def main' ocr.py":    true,
		"python3 ocr.py x.png | grep -q blue":            false,
		"test -s ocr.py && python3 -m py_compile ocr.py": false,
	} {
		if got := strings.Contains(w.useless(step, check), "only looks for words"); got != bad {
			t.Errorf("%s: refused %v, want %v", check, got, bad)
		}
	}
	os.WriteFile(under(w.space.Root, "ocr.py"), []byte("x = 1\n"), 0o666)
	if got := w.useless(step, "grep -q 'def scale' ocr.py"); strings.Contains(got, "only looks") {
		t.Errorf("for a change in a program that is there, a new name says something: %s", got)
	}
}

func TestTheCheckOfAProgramRunsIt(t *testing.T) {
	w := planner(t, "")
	os.WriteFile(under(w.space.Root, "note.txt"), []byte("Bring the blue folder\n"), 0o666)
	one, two := &task.Step{ID: 1, Text: "Create ocr.py that reads images"}, &task.Step{ID: 2, Text: "Create test_ocr.py"}
	w.state.Steps = []*task.Step{one, two}
	for check, want := range map[string]string{
		"python3 test_ocr.py note.txt":        "test_ocr.py",
		"python3 -m pytest -q; bash other.sh": "other.sh",
		"python3 ocr.py note.txt | grep -q b": "",
		"python3 ./ocr.py note.txt":           "",
	} {
		if got := w.notYetThere(one, check); got != want {
			t.Errorf("%s: %q, want %q", check, got, want)
		}
	}
	free := &task.Step{ID: 3, Text: "Write a program that says hello"}
	w.state.Steps = append(w.state.Steps, free)
	if got := w.notYetThere(free, "python3 hello.py") + w.notYetThere(free, "python3 ocr.py"); got != "ocr.py" {
		t.Errorf("a step without a name: %q", got)
	}
	if got := w.examples(); got != "WHAT IS IN THEM\n--- note.txt\nBring the blue folder\n\n" {
		t.Errorf("examples: %q", got)
	}
	if got := w.programOf(one, "") + w.programOf(two, "test_ocr.py"); got != "ocr.py" {
		t.Errorf("program: %q", got)
	}
}

func TestALongerExampleIsShownWholeWhenThereIsRoom(t *testing.T) {
	for _, c := range []struct {
		sizes []int
		whole []bool
	}{
		{[]int{605}, []bool{true}},
		{[]int{1500}, []bool{false}},
		{[]int{605, 40, 40}, []bool{true, true, true}},
		{[]int{700, 700}, []bool{true, false}},
		{[]int{290, 290, 290, 800}, []bool{true, true, true, false}},
	} {
		w := planner(t, "a program")
		for n, size := range c.sizes {
			write(under(w.space.Root, fmt.Sprintf("in%d.txt", n)), strings.Repeat(fmt.Sprint(n), size))
		}
		shown := w.examples()
		for n, size := range c.sizes {
			if got := strings.Contains(shown, strings.Repeat(fmt.Sprint(n), size)); got != c.whole[n] {
				t.Errorf("%v: file %d shown whole: %v", c.sizes, n, got)
			}
		}
		if len(shown) > shownInAll+200 {
			t.Errorf("%v: %d characters", c.sizes, len(shown))
		}
	}
}

func TestAProgramIsNotOneFixedText(t *testing.T) {
	for check, bad := range map[string]bool{
		`test "$(cat main.py)" = "import sys" && python3 main.py 1 | grep -q I`:                             true,
		`bash -c "test \"$(cat main.py 2>/dev/null)\" = \"import sys\" && python3 main.py 1 | grep -q 'I'"`: true,
		`[ "$(< ./main.py)" == x ] && python3 main.py 1`:                                                    true,
		`test "import sys" = "$(cat main.py)" && python3 main.py 1 | grep -q I`:                             true,
		`test "$(python3 main.py 1)" = I`:                                                                   false,
		`python3 main.py 1 > out.txt; test "$(cat out.txt)" = I`:                                            false,
		`test "$(cat main.py)" != "" && python3 main.py 1 | grep -q I`:                                      false,
		`test "$(head -1 main.py)" = "import sys" && python3 main.py 1 | grep -q I`:                         false,
	} {
		if got := wholeSource(check, "main.py"); got != bad {
			t.Errorf("%s: refused %v, want %v", check, got, bad)
		}
	}
}

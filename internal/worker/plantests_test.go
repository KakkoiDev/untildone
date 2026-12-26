package worker

import (
	"os"
	"slices"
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

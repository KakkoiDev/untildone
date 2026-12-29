package worker

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
)

const csvjson = "Write csvjson.py: `python3 csvjson.py FILE` prints a CSV file as JSON. data/orders.csv and data/orders.json show what goes in and what comes out."

// worked plays a goal: the plan has a step for each of these files, check is what the model proposes as a check, and what it
// writes comes from content. It gives the requests that are about a file of the user, and the end.
func worked(t *testing.T, goal string, protect []string, files map[string]string, plan []string, check string, content map[string]string) (w *Worker, about []string, status string) {
	t.Helper()
	var rows []any
	for _, name := range plan {
		rows = append(rows, py.NewObject("asked", "a thing", "file", name, "do", "Write "+name+": Create a sample file", "contains", []any{"id"}))
	}
	w, _ = idle(t, nil, func(_ int, q *asked) answer {
		step := ""
		for _, mark := range []string{"\n\nSTEP\n", "YOUR STEP NOW (1)\n", "YOUR STEP NOW (2)\n", "YOUR STEP NOW (3)\n"} {
			if _, after, is := strings.Cut(q.last, mark); is {
				step = append(fileNames(firstLine(after)), "")[0]
			}
		}
		_, wanted, writes := strings.Cut(q.last, "Write the complete content of ")
		if writes {
			step = append(fileNames(firstLine(wanted)), "")[0]
		}
		if _, given := files[step]; given {
			about = append(about, step)
		}
		switch _, asks, isAsked := strings.Cut(q.last, "\n\nThe file "); {
		case isAsked: // the answers follow the words of the question, as those of the 8B do
			about = append(about, strings.Fields(asks)[0])
			return answer{text: fmt.Sprintf(`{"answer":"%s"}`, map[bool]string{true: "change", false: "read"}[strings.Contains(asks, "exactly the same as now")])}
		case strings.Contains(q.last, "Which files must be") || strings.Contains(q.last, "Go through the task"):
			return answer{text: py.Dumps(py.NewObject("steps", rows), false)}
		case strings.Contains(q.last, "belong together"):
			return answer{text: `{"command":"python3 csvjson.py data/orders.csv"}`}
		case strings.Contains(q.last, "Which of these two files"):
			return answer{text: `{"file":"data/orders.csv"}`}
		case strings.Contains(q.last, "Write one shell command"):
			return answer{text: py.Dumps(py.NewObject("file", step, "check", strings.ReplaceAll(check, "STEP", step)), false)}
		case writes: // the content alone, without the action
			return answer{text: content[step] + "```"}
		}
		return answer{text: py.Dumps(py.NewObject("thought", "", "tool", "write_file", "path", step, "content", content[step]), false)}
	})
	w.state.Goal, w.state.Protect = goal, protect
	fill(t, w, files)
	return w, about, w.Run()
}

func whatIsIn(w *Worker, name string) string {
	text, _ := os.ReadFile(filepath.Join(w.space.Root, name))
	return string(text)
}

// TestAnExampleIsNoWork, real: "Write data/orders.csv: Create a sample CSV file" was a step for the example that the program is
// checked with. Its check was a guess at words in it, and it passed when the user's file ended in "must be created".
func TestAnExampleIsNoWork(t *testing.T) {
	files := map[string]string{"data/orders.csv": "id\n1\n", "data/orders.json": "[{\"id\": \"1\"}]\n"}
	program := "import csv, json, sys\nprint(json.dumps(list(csv.DictReader(open(sys.argv[1])))))\n"
	for name, plan := range map[string][]string{
		"behind the program":     {"csvjson.py", "data/orders.csv", "data/orders.json"},
		"before the program":     {"data/orders.csv", "data/orders.json", "csvjson.py"},
		"both in one step":       {"data/orders.csv, data/orders.json", "csvjson.py"},
		"named without a folder": {"orders.csv", "./data/orders.json", "csvjson.py"},
	} {
		w, about, status := worked(t, csvjson, nil, files, plan, "grep -q created STEP", map[string]string{"csvjson.py": program, "data/orders.csv": "id\n7\ncreated\n", "data/orders.json": "created\n"})
		if status != "done" || len(about) > 0 {
			t.Errorf("%s: %s, and %d requests about files that cannot change: %q", name, status, len(about), about)
		}
		for file, text := range files {
			if whatIsIn(w, file) != text {
				t.Errorf("%s: %s is now %q", name, file, whatIsIn(w, file))
			}
		}
		left := events(w, "no_work")
		if len(left) != len(plan)-1 {
			t.Errorf("%s: %d steps without work", name, len(left))
		}
		for _, one := range left {
			if one.Get("held_by") != int64(1) {
				t.Errorf("%s: %s", name, py.Dumps(one, false))
			}
		}
		for _, step := range w.state.Steps[1:] {
			if step.Status != "done" || step.Turns+step.Attempts+step.Asked > 0 || !strings.Contains(step.Text, "orders") {
				t.Errorf("%s: %+v", name, step)
			}
		}
	}
}

// TestWithoutTheRuleTheModelIsAsked as before, and the user's example is worked on.
func TestWithoutTheRuleTheModelIsAsked(t *testing.T) {
	t.Setenv("UNTILDONE_WITHOUT", "truth-stays,shown-pair")
	files := map[string]string{"data/orders.csv": "id\n1\n", "data/orders.json": "[{\"id\": \"1\"}]\n"}
	w, about, _ := worked(t, csvjson, nil, files, []string{"csvjson.py", "data/orders.csv"}, "grep -q created STEP",
		map[string]string{"csvjson.py": "import sys\nopen(sys.argv[1])\nprint('[{\"id\": \"1\"}]')\n", "data/orders.csv": "id\n1\ncreated\n"})
	if len(about) < 4 || !slices.Equal(about[:2], []string{"data/orders.csv", "data/orders.csv"}) || len(events(w, "no_work")) > 0 || whatIsIn(w, "data/orders.csv") == files["data/orders.csv"] {
		t.Errorf("%q, orders.csv: %q", about, whatIsIn(w, "data/orders.csv"))
	}
	if state, _ := os.ReadFile(filepath.Join(w.store.Dir, "state.json")); strings.Contains(string(state), `"given"`) {
		t.Error("the state has something new")
	}
}

// TestTheTestsOfTheUserAreRunAndNotWritten: a step for test_calc.py has the tests as its check, so with a right calc.py it passes at once.
func TestTheTestsOfTheUserAreRunAndNotWritten(t *testing.T) {
	const right = "def add(a, b):\n    return a + b\n"
	tests := "from calc import add\nimport unittest\nclass T(unittest.TestCase):\n    def test_add(self):\n        self.assertEqual(add(2, 2), 4)\n"
	files := map[string]string{"calc.py": "def add(a, b):\n    return a - b - 1\n", "test_calc.py": tests}
	w, about, status := worked(t, "Fix the bug in calc.py: add(2, 2) must give 4. The tests in test_calc.py show what is expected.", nil, files,
		[]string{"calc.py", "test_calc.py"}, "python3 -m unittest test_calc.py", map[string]string{"calc.py": right, "test_calc.py": "spoiled\n"})
	if status != "done" || slices.Contains(about, "test_calc.py") || whatIsIn(w, "test_calc.py") != tests || whatIsIn(w, "calc.py") != right {
		t.Errorf("%s %q\n%s", status, about, whatIsIn(w, "test_calc.py"))
	}
	if len(events(w, "no_work")) != 0 {
		t.Error("the check of the program reads test_calc.py, which does not say that the task leaves it alone")
	}
}

// TestProtectedTestsThatPassAlreadyAreNoWork: such a step has no check, because one that passes before any work proves nothing. The
// model was asked for one, for a file that it cannot write.
func TestProtectedTestsThatPassAlreadyAreNoWork(t *testing.T) {
	tests := "from calc import add\nimport unittest\nclass T(unittest.TestCase):\n    def test_add(self):\n        self.assertEqual(add(2, 2), 4)\n"
	files := map[string]string{"calc.py": "def add(a, b):\n    return a + b\n", "test_calc.py": tests}
	goal := "Add a function sub to calc.py. The tests in test_calc.py must still pass."
	check := "python3 -c 'from calc import sub' && python3 -m unittest test_calc.py"
	content := map[string]string{"calc.py": files["calc.py"] + "def sub(a, b):\n    return a - b\n", "test_calc.py": tests + "# sub\n"}
	w, about, status := worked(t, goal, []string{"test_calc.py"}, files, []string{"calc.py", "test_calc.py"}, check, content)
	if status != "done" || slices.Contains(about, "test_calc.py") || len(events(w, "no_work")) != 1 {
		t.Errorf("%s %q %d", status, about, len(events(w, "no_work")))
	}
	// Without --protect nobody knows whether the task adds a test there: the step stays, and is worked on.
	w, about, _ = worked(t, "Add a function sub to calc.py. Add a test for it to test_calc.py.", nil, files, []string{"calc.py", "test_calc.py"}, "case STEP in calc.py) "+check+";; *) grep -q sub test_calc.py;; esac", content)
	if !slices.Contains(about, "test_calc.py") || len(events(w, "no_work")) != 0 || !strings.Contains(whatIsIn(w, "test_calc.py"), "# sub") {
		t.Errorf("%q %d\n%s", about, len(events(w, "no_work")), whatIsIn(w, "test_calc.py"))
	}
}

// TestAFileThatMustChangeKeepsItsStep, and no question is asked about it.
func TestAFileThatMustChangeKeepsItsStep(t *testing.T) {
	for goal, files := range map[string]map[string]string{
		"Fix index.html and index.css: the page must be blue.": {"index.html": "<p>red</p>\n", "index.css": "p { color: red }\n"},
		"Add a section Install to README.md that says blue.":   {"README.md": "# red\n"},
	} {
		var plan []string
		content := map[string]string{}
		for name, text := range files {
			plan, content[name] = append(plan, name), strings.ReplaceAll(text, "red", "blue")
		}
		slices.Sort(plan)
		w, about, status := worked(t, goal, nil, files, plan, "grep -q blue STEP", content)
		if status != "done" || len(events(w, "no_work"))+len(events(w, "input_file")) > 0 || len(w.state.Steps) != len(files) {
			t.Errorf("%s: %s, %d steps", goal, status, len(w.state.Steps))
		}
		for _, name := range plan {
			if !slices.Contains(about, name) || whatIsIn(w, name) != content[name] {
				t.Errorf("%s: %s is %q", goal, name, whatIsIn(w, name))
			}
		}
	}
}

// TestWhatAStepIsHeldBy, case by case.
func TestWhatAStepIsHeldBy(t *testing.T) {
	compare := sameAs("python3 up.py < 'my in.txt'", "a.json")
	w, _ := idle(t, nil, nil)
	fill(t, w, map[string]string{"my in.txt": "a\n", "a.json": "A\n", "b.log": "x\n", "up.py": "print()\n"})
	must(w.space.ProtectFrom(filepath.Join(w.store.Dir, "protected"), nil, nil))
	w.state.Goal = "Write up.py. The files show how."
	w.store.AddStep(1, "Write up.py", compare+" && grep -c x b.log", "model")
	w.store.AddStep(2, "Write a file", "", "")
	step := w.state.Steps[1]
	is := func(want bool, why string, given ...string) {
		t.Helper()
		step.Given = given
		if by, said := w.NoWork(step); (said != "") != want || want && by != 1 {
			t.Errorf("%s: %q", why, said)
		}
	}
	is(false, "the answer is not protected: the model wrote this comparison", "a.json")
	w.guard(compare)
	is(true, "the answer", "a.json")
	is(true, "the input, with a space in its name", "my in.txt")
	is(true, "both", "my in.txt", "a.json")
	is(false, "only read by the check", "b.log")
	is(false, "one of the two may change", "a.json", "b.log")
	is(false, "a step that names no file of the user")
	step.Check = "false"
	is(false, "it has a check of its own", "a.json")
	step.Check, step.Text = "", "Write new.txt"
	is(false, "it makes a file too", "a.json")
	step.Text, w.state.Goal = "Write a file", "Write up.py. Write a.json again."
	is(false, "the task orders it", "a.json")
	is(true, "the task orders the other one", "my in.txt")
}

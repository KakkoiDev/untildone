package worker

import (
	"slices"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
)

// planned2 plans with a model that gives these rows to both questions.
func planned2(t *testing.T, goal string, rows []row) (texts, checks, partOf []string) {
	t.Helper()
	w, _ := idle(t, nil, func(_ int, q *asked) answer {
		if strings.Contains(q.last, "as few as possible") || strings.Contains(q.last, "from its first word") {
			return planAnswer(rows)
		}
		return answer{text: `{}`}
	})
	w.state.Goal = goal
	w.Plan(true)
	for _, step := range w.state.Steps {
		texts, checks, partOf = append(texts, step.Text), append(checks, step.Check), append(partOf, step.PartOf)
	}
	return texts, checks, partOf
}

// TestOneFileIsOneStepHoweverItIsWritten: "./hello.py" and "hello.py" were two files, so one of them got two or three steps.
func TestOneFileIsOneStepHoweverItIsWritten(t *testing.T) {
	texts, _, _ := planned2(t, "Write hello.py that greets.", []row{{"x", "./hello.py", "prints hello"}})
	if len(texts) != 1 {
		t.Errorf("the file with ./ and the file of the task are two steps: %q", texts)
	}
	texts, checks, partOf := planned2(t, "Write a program: `python3 mini.py FILE` runs it.",
		[]row{{"x", "lexer.py", "splits the words"}, {"x", "./mini.py", "runs it"}, {"x", "mini.py", "runs it too"}})
	if len(texts) != 2 || !slices.Equal(partOf, []string{"mini.py", ""}) || strings.Contains(strings.Join(checks, " "), "./") {
		t.Errorf("%q %q %q", texts, checks, partOf)
	}
	// and the task may write the command with ./
	_, _, partOf = planned2(t, "Write a program: `python3 ./mini.py FILE` runs it.", []row{{"x", "mini.py", "runs it"}, {"x", "lexer.py", "splits the words"}})
	if !slices.Equal(partOf, []string{"mini.py", ""}) {
		t.Errorf("python3 ./mini.py: %q", partOf)
	}
}

// TestFilesThatOneStepNamesGetNoStepOfTheirOwn: a model that names three files in one step had three more steps for them.
func TestFilesThatOneStepNamesGetNoStepOfTheirOwn(t *testing.T) {
	texts, _, _ := planned2(t, "Write index.html, style.css and script.js.", []row{{"x", "index.html, style.css, script.js", "the site"}})
	if len(texts) != 1 {
		t.Errorf("%q", texts)
	}
}

// TestATestIsNotTheProgramThatHasParts: with only the command of the tests in the task, the program was made a part of its tests,
// and so it was done when it could be compiled.
func TestATestIsNotTheProgramThatHasParts(t *testing.T) {
	_, _, partOf := planned2(t, "Write calc.py, which adds two numbers, and tests for it in test_calc.py. `python3 -m pytest test_calc.py` must pass.",
		[]row{{"x", "calc.py", "adds two numbers"}, {"x", "test_calc.py", "tests the sum"}})
	if slices.ContainsFunc(partOf, func(s string) bool { return s != "" }) {
		t.Errorf("%q", partOf)
	}
}

func planAnswer(rows []row) answer {
	var out []any
	for _, r := range rows {
		out = append(out, py.NewObject("asked", r[0], "file", r[1], "do", r[2], "contains", []any{"zebra"}))
	}
	return answer{text: py.Dumps(py.NewObject("steps", out), false)}
}

// TestTheProgramThatTheTaskStartsHasAStep (rule started-program).
func TestTheProgramThatTheTaskStartsHasAStep(t *testing.T) {
	rows := []row{{"x", "lexer.py", "splits the text"}, {"x", "parser.py", "computes"}}
	goal := "Make a calculator in files of their own. `python3 calc.py 2+3` prints 5."
	texts, _, partOf := planned2(t, goal, rows)
	if len(texts) != 3 || !strings.HasPrefix(texts[2], "Write calc.py") || !slices.Equal(partOf, []string{"calc.py", "calc.py", ""}) {
		t.Errorf("%q %q", texts, partOf)
	}
	if texts, _, partOf := planned2(t, strings.ReplaceAll(goal, "python3", "python"), rows); len(texts) != 3 || !slices.Equal(partOf, []string{"calc.py", "calc.py", ""}) {
		t.Errorf("python: %q %q", texts, partOf)
	}
	for _, goal := range []string{ // a command that starts a file of tests or a module, or names a file that a step has
		"Make a calculator. `python3 -m pytest test_x.py` passes.",
		"Make a calculator. `python3 parser.py 2+3` prints 5.",
		"Make a calculator. `python3 ./parser.py input.py` prints 5.",
	} {
		if texts, _, _ := planned2(t, goal, rows); len(texts) != 2 {
			t.Errorf("%s: %q", goal, texts)
		}
	}
	t.Setenv("UNTILDONE_WITHOUT", "started-program")
	if texts, _, _ := planned2(t, goal, rows); len(texts) != 2 {
		t.Errorf("without the rule: %q", texts)
	}
}

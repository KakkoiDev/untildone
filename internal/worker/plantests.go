package worker

import (
	"os/exec"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// What a plan needs besides the answer of the model: names without remarks, tests that run, and every file that the goal plainly asks for.

var (
	remark     = py.Compile(`^(.*\.\w{1,8})\s*(\([^()]*\)|\[[^\[\]]*\])$`)
	program    = py.Compile(`\.(py|sh|js|ts|rb|go|pl|php|lua)$`)
	testsIn    = py.Compile("\\b(?:write|add|create|make)\\b[^\n]*?\\btests?\\b[^\n]*?\\b(?:in|into|to|as)\\s+(?:the file )?`?([\\w./-]+\\.py)\\b", py.I)
	pythonTest = py.Compile(`(^|/)(test_[^/]*|[^/]*_test)\.py$`)
)

// bareName takes away what a model adds to a name: "ocr.py (new file)".
func bareName(name string) string {
	name = strings.Trim(name, " `'\"")
	if m := remark.Match(name); m != nil {
		return py.Strip(m.Group(1))
	}
	return name
}

var looksInProgram = py.Compile(`grep [^|;&]*?-- ('[^']*'|\S+) (\S+\.(?:py|sh|js|ts|rb|go|pl|php|lua))(?= |$)`)

// onlyMentions: a check from words that wants the name of a file that is there in the text of a program. A program that gets its input as an
// argument would have to name the example to pass.
func (w *Worker) onlyMentions(check string) string {
	for _, m := range looksInProgram.FindIter(check) {
		if word := strings.Trim(m.Group(1), "'"); word != "" && !isTest(m.Group(2)) && w.exists(word) {
			return word
		}
	}
	return ""
}

func isTest(name string) bool { return pythonTest.Search(name) != nil }

// runsTests is the check of a file with tests: there is at least one, and all pass. "" if we do not know how to run them.
func runsTests(name string) string {
	if !isTest(name) || strings.HasPrefix(name, "-") {
		return ""
	}
	if exec.Command("python3", "-c", "import pytest").Run() == nil {
		return "python3 -m pytest -q -p no:cacheprovider " + py.Quote(name) // it fails when there are none
	}
	return "out=$(python3 -m unittest " + py.Quote(name) + " 2>&1); echo \"$out\"; echo \"$out\" | grep -qx OK && ! echo \"$out\" | grep -q '^Ran 0 tests'"
}

// testsLast puts the tests behind the programs of a plan: they are done when they pass, and before there is a program they cannot.
func testsLast(steps []part) []part {
	last := -1
	for n, s := range steps {
		if strings.HasSuffix(s.key, ".py") && !isTest(s.key) {
			last = n
		}
	}
	var before, tests []part
	for n, s := range steps[:last+1] {
		if isTest(s.key) {
			tests = append(tests, s)
		} else {
			before = append(before, steps[n])
		}
	}
	return slices.Concat(before, tests, steps[last+1:])
}

// asksFor are the files that a sentence plainly says to write, also in "Write tests for this in test_a.py".
func asksFor(sentence string) (names []string) {
	for _, made := range toMake(sentence) {
		names = append(names, made.name)
	}
	if m := testsIn.Search(sentence); m != nil && isTest(m.Group(1)) {
		names = append(names, m.Group(1))
	}
	return unique(names)
}

// forgotten are steps for the files that the goal plainly says to write and the plan does not have.
func (w *Worker) forgotten(steps []part) (more []part) {
	for _, line := range strings.Split(w.state.Goal, "\n") {
		for _, sentence := range split(sentenceEnd, line) {
			for _, name := range asksFor(sentence) {
				known := slices.ContainsFunc(slices.Concat(steps, more), func(s part) bool { return s.key == name })
				if !known && !w.exists(name) && !w.unwritable(name) && len(more) < 6 {
					more = append(more, part{key: name, do: py.Strip(sentence)})
				}
			}
		}
	}
	return more
}

// testCheck is the check for a step that writes tests, "" for any other, and while a program is still to be written by a later step.
func (w *Worker) testCheck(step *task.Step) string {
	for _, name := range asksFor(step.Text) {
		check := runsTests(name)
		if check == "" {
			continue
		}
		for _, later := range w.state.Steps {
			if later.ID > step.ID && later.Status != "done" && slices.ContainsFunc(toMake(later.Text), func(o output) bool {
				return strings.HasSuffix(o.name, ".py") && !isTest(o.name) && !w.exists(o.name)
			}) {
				return ""
			}
		}
		return check
	}
	return ""
}

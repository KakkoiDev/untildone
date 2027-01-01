package worker

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// What a plan needs besides the answer of the model: names without remarks, tests that run, and every file that the goal plainly asks for.

var (
	remark     = py.Compile(`^(.*\.\w{1,8})\s*(\([^()]*\)|\[[^\[\]]*\])$`)
	program    = py.Compile(`\.(py|sh|js|ts|rb|go|pl|php|lua)$`)
	testsIn    = py.Compile("\\b(?:write|add|create|make)\\b[^\n]*?\\btests?\\b[^\n]*?\\b(?:in|into|to|as)\\s+(?:the file )?`?([\\w./-]+\\.(?:py|blood))\\b", py.I)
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

// programOf is the program that a step makes, or "".
func (w *Worker) programOf(step *task.Step, made string) string {
	if made == "" {
		made = strings.Join(firstOf(w.named(step), 1), "")
	}
	if !isProgramName(made) || isTest(made) {
		return ""
	}
	return made
}

// itReads is the least that a program must be: there, not empty, and without mistakes in its form.
func itReads(name string) string {
	file := py.Quote(name)
	switch {
	case filepath.Base(name) == "__init__.py": // an empty one makes a folder a package, and is right
		return "test -e " + file + " && python3 -m py_compile " + file
	case strings.HasSuffix(name, ".py"):
		return "test -s " + file + " && python3 -m py_compile " + file
	case strings.HasSuffix(name, ".sh"):
		return "test -s " + file + " && bash -n " + file
	case runsBlood() && isBlood(name) && ruleOff("blood-reads"): // as it was: a file alone was only there
		return "test -s " + file + " && " + inPackage(name, "{ test ! -e package.blood || blood check; }")
	case runsBlood() && isBlood(name):
		// A package is checked without running it. A file alone can only be run: with nothing to read, and only what the compiler
		// says of it counts, not what the program does then. Without this a 4B model's seven lines of English were "a program".
		// Checks run with pipefail: a compiler that refuses ends with 1, and without `|| true` that made the pipe "fail" and its
		// negation pass. A 4B model's file with `let mut` in it was "done" that way.
		// In a package it is started too (the rule starts-too). `blood check` finds nothing wrong with `main() -> u64`, and `blood run`
		// refuses to start it: two programs of a 40B model were "done" that had never run once.
		if !ruleOff("starts-too") {
			starts := "! { blood run " + py.Quote(filepath.Base(name)) + ` < /dev/null 2>&1 || true; } | grep -E -A6 '^(error: )?\[[a-z]+\] rejected '`
			return "test -s " + file + " && " + inPackage(name, "if test -e package.blood; then blood check; fi && "+starts)
		}
		alone := "! { blood run " + py.Quote(filepath.Base(name)) + ` < /dev/null 2>&1 || true; } | grep -E -A6 '^\[[a-z]+\] rejected '`
		return "test -s " + file + " && " + inPackage(name, "if test -e package.blood; then blood check; else "+alone+"; fi")
	}
	return "test -s " + file
}

// examples are the short texts among the files: what is in them is what a program must often read, or print.
//
// Each has room for 300 characters, and one that is longer gets what the others leave free of 1200 when it fits in whole (the rule
// whole-examples). Of a log of 605 characters, the only example there was, the middle was left out. So nobody could tell what a right
// program prints for it, the check asked for a line that begins with 200, and a program that printed three wrong numbers passed.
func (w *Worker) examples() string {
	type example struct{ name, text string }
	var all []example
	used := 0
	for _, path := range w.space.FilesN(100) {
		info, err := os.Stat(path)
		if err != nil || info.Size() == 0 || info.Size() > 2000 || isProgramName(path) || w.space.IsProtected(w.space.Rel(path)) {
			continue
		}
		if text, good := readStrict(path); good {
			one := example{w.space.Rel(path), py.Strip(text)}
			all = append(all, one)
			used += len(one.name) + 6 + min(len(one.text), shownOfAFile)
		}
		if used > 900 {
			break
		}
	}
	out, free := "", shownInAll-used
	for _, one := range all {
		more := len(one.text) - shownOfAFile
		if more > 0 && more <= free && !ruleOff("whole-examples") {
			free -= more
		} else {
			one.text = clipHead(one.text, shownOfAFile)
		}
		out += fmt.Sprintf("--- %s\n%s\n", one.name, one.text)
	}
	if out == "" {
		return ""
	}
	return "WHAT IS IN THEM\n" + out + "\n"
}

var runsFile = py.Compile(`(?:^|[\s;&|(])(?:python3?|bash|sh|node|ruby|perl|php|blood run)\s+(?:-[a-zA-Z]\s+)?([\w./-]+\.\w{1,5})\b`)

// notYetThere: a check that runs a file which is not there and which this step says nothing of. Another step makes it, or nobody does.
func (w *Worker) notYetThere(step *task.Step, check string) string {
	own, others := fileNames(step.Text), []string{}
	for _, other := range w.state.Steps {
		if other != step {
			others = append(others, fileNames(other.Text)...)
		}
	}
	for _, m := range runsFile.FindIter(check) {
		name := strings.TrimPrefix(m.Group(1), "./")
		if !w.exists(name) && !slices.Contains(own, name) && (len(own) > 0 || slices.Contains(others, name)) { // a step without any name may mean this one
			return name
		}
	}
	return ""
}

// onlySearches: nothing but searches in files, and looks whether they are there.
var onlySearches = py.Compile(`\s*(?:(?:grep|test|\[)\s[^|;&]*(?:&&\s*|;\s*)?)*(?:grep|test|\[)\s[^|;&]*`)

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

// wayAround: the rule no-way-around. In `RUN IT AND COMPARE || grep -q 'def main' ask.py` the last part lets every program through that has
// these words in it. Asked for a third check that does not pass yet, a model proposed just that; the next turn wrote a `def main`, and the
// words of a person were SUCCESS. It gives the program that the last alternative only looks at, "" when there is none.
func wayAround(check string) string {
	plain := quotedPart.ReplaceAllStringFunc(check, func(text string) string { return strings.Repeat("_", len(text)) })
	at := strings.LastIndex(plain, "||")
	if at < 0 || strings.ContainsAny(plain[at:], ")}") { // inside of a group it is an alternative to a part only
		return ""
	}
	if programs, _ := seen(check[at+2:]); len(programs) > 0 && !slices.ContainsFunc(programs, isTest) {
		return programs[0]
	}
	return ""
}

func isTest(name string) bool {
	return pythonTest.Search(name) != nil || runsBlood() && bloodTest.Search(name) != nil
}

// runsTests is the check of a file with tests: there is at least one, and all pass. "" if we do not know how to run them.
func runsTests(name string) string {
	if !isTest(name) || strings.HasPrefix(name, "-") {
		return ""
	}
	if isBlood(name) { // `blood test` fails when there is no test, and runs those of the whole package
		return "grep -q '^test ' " + py.Quote(name) + " && " + inPackage(name, "blood test")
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
		if tested(s.key) && !isTest(s.key) {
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
				known := slices.ContainsFunc(slices.Concat(steps, more), func(s part) bool { // also one of "a.html, a.css" in one step
					return s.key == name || s.key != s.do && slices.Contains(fileNames(s.key), name)
				})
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
				return tested(o.name) && !isTest(o.name) && !w.exists(o.name)
			}) {
				return ""
			}
		}
		return check
	}
	return ""
}

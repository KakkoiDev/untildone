package worker

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The rule own-answers. The answers of an example were guarded when the model proposed the check, and not when the person wrote it: with
// "check: bash go.sh | diff - go.out" a model could write a wrong program, then write its output into go.out, or other words into go.sh,
// and the run said SUCCESS. What the person compares with is the truth, whoever wrote the check.
//
// Left alone is what the task orders to be written, and a script that is itself the work: it starts no program that the task names.

const fileOfCheck = `('[^']*'|"[^"]*"|[\w./-]*\w)`

var (
	comparesWith = []*py.Regexp{
		py.Compile(`\b(?:diff|cmp)\s+(?:-\w\S*\s+)*-\s+` + fileOfCheck),
		py.Compile(`\b(?:diff|cmp)\s+(?:-\w\S*\s+)*` + fileOfCheck + `\s+(?:-(?=\s|$|[;&|)])|<\()`),
		py.Compile(`\b(?:diff|cmp)\s+(?:-\w\S*\s+)*<\([^()]*\)\s+` + fileOfCheck),
	}
	twoFiles   = py.Compile(`\b(?:diff|cmp)\s+(?:-\w\S*\s+)*` + fileOfCheck + `\s+` + fileOfCheck)
	writesInto = py.Compile(`>\s*` + fileOfCheck)
	runsScript = py.Compile(`\b(?:bash|sh|zsh)\s+` + fileOfCheck)
)

// guardOwn protects what the checks of the person compare with, before the first turn.
func (w *Worker) guardOwn() {
	if ruleOff("own-answers") {
		return
	}
	var names []string
	for _, step := range w.state.Steps {
		if step.CheckFrom == "user" && !ended(step) {
			names = append(names, w.ownAnswers(step.Check)...)
			for _, c := range comparedIn(step) {
				if answer := strings.Trim(c.answer, `'"`); w.isOfPerson(answer) && w.isText(answer) {
					names = append(names, answer)
				}
			}
			w.keepInputs(comparedIn(step))
		}
	}
	w.keep(keepIf(unique(names), func(name string) bool { return !w.toWrite(name) }))
}

func (w *Worker) ownAnswers(check string) (names []string) {
	there := func(said string) string {
		if name := filepath.Clean(strings.Trim(said, `'"`)); !filepath.IsAbs(name) && !strings.HasPrefix(name, "..") && isFile(under(w.space.Root, name)) {
			return name
		}
		return ""
	}
	for _, form := range comparesWith {
		for _, m := range form.FindIter(check) {
			names = append(names, there(m.Group(1)))
		}
	}
	var written []string
	for _, m := range writesInto.FindIter(check) {
		written = append(written, filepath.Clean(strings.Trim(m.Group(1), `'"`)))
	}
	for _, m := range twoFiles.FindIter(check) { // which of the two is the answer: the one that the check does not write, or that alone is there
		a, b := there(m.Group(1)), there(m.Group(2))
		switch {
		case a != "" && (b == "" || slices.Contains(written, b)) && !slices.Contains(written, a):
			names = append(names, a)
		case b != "" && (a == "" || slices.Contains(written, a)) && !slices.Contains(written, b):
			names = append(names, b)
		}
	}
	names = keepIf(names, func(name string) bool { return name != "" })
	if len(names) == 0 {
		return nil
	}
	for _, m := range runsScript.FindIter(check) {
		if name := there(m.Group(1)); name != "" && w.startsTheWork(name) {
			names = append(names, name)
		}
	}
	return names
}

// startsTheWork: the script names a program that the task speaks of, so it is a way to use it and not the work.
func (w *Worker) startsTheWork(script string) bool {
	text, good := readStrict(under(w.space.Root, script))
	if !good {
		return false
	}
	return slices.ContainsFunc(anyFileName.FindAll(text), func(name string) bool {
		return filepath.Base(name) != filepath.Base(script) && isProgramName(name) && (w.speaksOf(name) ||
			slices.ContainsFunc(w.said(), func(text string) bool { return strings.Contains(text, filepath.Base(name)) }))
	})
}

// said is all that the person wrote: the goal and the steps.
func (w *Worker) said() []string {
	texts := []string{w.state.Goal}
	for _, step := range w.state.Steps {
		texts = append(texts, step.Text)
	}
	return texts
}

// The verb stands right before the name, or before a list with it: "print what is in go.out" is no order to write that file.
const orderedFile = `(?i)\b(?:write|create|make|generate|regenerate|update|change|edit|fix|repair|correct|rewrite|extend)\s+(?:(?:the|a|an|new|files?|[^\s\w]?[\w./-]+\.\w+[^\s\w.,;:]?\s+and)\s+)*[^\s\w]?(?:[\w-]+/)*`

// forbids is what stands in front of the verb in "do not change go.out" and "never touch or edit go.out".
var forbids = regexp.MustCompile(`(?i)(?:\b(?:not|never|nor|cannot|dont)|n['’]t)\s+(?:(?:to|it|or|and|be|you|have|need|want|allowed|ever|even|try|touch|open|delete|move|rename|overwrite|` +
	`write|create|make|generate|regenerate|update|change|edit|fix|repair|correct|rewrite|extend)\s+)*$`)

// toWrite: a sentence of the task or of a step orders this file, or what the person said about the result.
func (w *Worker) toWrite(name string) bool {
	order := regexp.MustCompile(orderedFile + regexp.QuoteMeta(filepath.Base(name)) + `(?:[^\w.-]|\.?$|\.\s)`)
	texts := w.said()
	for _, step := range w.state.Steps {
		texts = append(texts, step.Said)
	}
	return slices.ContainsFunc(texts, func(text string) bool {
		return slices.ContainsFunc(order.FindAllStringIndex(text, -1), func(at []int) bool { return !forbids.MatchString(text[:at[0]]) })
	})
}

package worker

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// The rule shown-pair: "page.md and page.html are an example" is a fact about two files of the person, and the task often says in the
// command which of them goes in. A 40B model, asked which of the two the program reads, said "neither" 10 times of 10 for a task with
// `blood run md2html.blood -- FILE.md` in it. So nothing was compared with the example; page.md became a step, "Write page.md", and was
// written over in two runs of three; and a page with two mistakes was a success.

var (
	callsExample = regexp.MustCompile(`(?i)\b(?:examples?|samples?|shows?)\b`)
	inBackticks  = regexp.MustCompile("`([^`\n]+)`")
)

// calledExample: a sentence of the task names both files and says that they show something, and none orders one of them.
func (w *Worker) calledExample(a, b string) bool {
	if ruleOff("shown-pair") || w.ordered(a) || w.ordered(b) {
		return false
	}
	return slices.ContainsFunc(split(sentenceEnd, w.state.Goal), func(sentence string) bool {
		return strings.Contains(sentence, filepath.Base(a)) && strings.Contains(sentence, filepath.Base(b)) && callsExample.MatchString(sentence)
	})
}

// givenTo: the task shows a command that starts a program with a file of the kind of input, and none with one of the kind of answer.
func (w *Worker) givenTo(input, answer string) bool {
	if !w.calledExample(input, answer) {
		return false
	}
	found := false
	for _, m := range inBackticks.FindAllStringSubmatch(w.state.Goal, -1) {
		words := strings.Fields(m[1])
		if !slices.ContainsFunc(words, isProgramName) {
			continue
		}
		for _, word := range words {
			switch filepath.Ext(strings.Trim(word, `<>[]"'`)) {
			case filepath.Ext(answer):
				return false
			case filepath.Ext(input):
				found = true
			}
		}
	}
	return found
}

// keepExamples protects the files that the task calls an example, also when no check compares with them.
func (w *Worker) keepExamples(found []example) {
	for _, e := range found {
		if w.calledExample(e.input, e.answer) {
			w.keep([]string{e.input, e.answer})
		}
	}
}

// notCompared are the examples of the person that no check looked at.
func (w *Worker) notCompared() []string {
	for _, s := range w.state.Steps {
		if len(comparisons(s.Check)) > 0 || s.CheckFrom == "user" {
			return nil
		}
	}
	for _, e := range w.pairs() {
		if w.calledExample(e.input, e.answer) {
			return []string{e.input, e.answer}
		}
	}
	return nil
}

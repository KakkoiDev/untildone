package worker

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The rule shown-pair: "page.md and page.html are an example" is a fact about two files of the person, and the task often says in the
// command which of them goes in. A 40B model, asked which of the two the program reads, said "neither" 10 times of 10 for a task with
// `blood run md2html.blood -- FILE.md` in it. So nothing was compared with the example; page.md became a step, "Write page.md", and was
// written over in two runs of three; and a page with two mistakes was a success.

var (
	callsExample = regexp.MustCompile(`(?i)\b(?:examples?|samples?|shows?|exemples?|exemplos?|ejemplos?|esempi[oi]?|beispiele?|voorbeeld(?:en)?)\b|例|見本|サンプル|示例|样例|예시|예제|пример`)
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

// notCompared are the examples of the person that no passing check compared.
func (w *Worker) notCompared() (missing []string) {
	var checked []compared
	var own []string // checks of the person
	for _, s := range w.state.Steps {
		if s.Status == "done" {
			checked = append(checked, comparisons(s.Check)...)
			if s.CheckFrom == "user" {
				own = append(own, s.Check)
			}
		}
	}
	matches := func(input, answer string) bool {
		if slices.ContainsFunc(own, func(check string) bool { return ownComparison(check, input, answer) }) {
			return true
		}
		return slices.ContainsFunc(checked, func(c compared) bool {
			if strings.Trim(c.answer, "'\"") != answer {
				return false
			}
			words, err := py.ShlexSplit(c.command)
			if err != nil {
				return false
			}
			return slices.ContainsFunc(words, func(word string) bool {
				return strings.TrimPrefix(word, "file://$PWD/") == input
			})
		})
	}
	for _, e := range w.allPairs() { // every pair, also those beyond the three that go into a check
		if !w.calledExample(e.input, e.answer) || matches(e.input, e.answer) || e.either && matches(e.answer, e.input) {
			continue
		}
		missing = append(missing, e.input, e.answer)
	}
	return missing
}

// ownComparison: a check of the person that names both files of an example and compares, in whatever form people write that.
func ownComparison(check, input, answer string) bool {
	names := pathWord.FindAll(check)
	has := func(name string) bool {
		for _, word := range names {
			if strings.TrimPrefix(word, "./") == name {
				return true
			}
		}
		return false
	}
	return has(input) && has(answer) && compares.MatchString(check)
}

var compares = regexp.MustCompile(`\b(?:diff|cmp|comm)\b|=\s*"?\$\((?:cat |< ?)|"?\$\((?:cat |< ?)[^)]*\)"?\s*=`)

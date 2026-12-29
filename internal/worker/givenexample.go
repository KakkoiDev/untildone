package worker

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule given-example: "site.txt is an example" is a fact about a file of the person, and the plan made a step of it, "Write
// site.txt". Two files that belong together are known by the check that compares them (NoWork); one alone was not. A 40B model worked on
// such a step for 32 turns, there was nothing to do in it, and a run whose program was right ended as FAILED.
//
// It stays a step when the task orders the file, or when it speaks of a change where the file is named: then something is to be done.

var changes = py.Compile(`\b(?:add|append|change|correct|edit|extend|fill|fix|improve|insert|remove|rename|replace|sort|translate|update)(?:s|ed)?\b`, py.I)

// onlyExamples: every file that the step names is there, and the task calls it an example and asks nothing for it.
func (w *Worker) onlyExamples(step *task.Step) bool {
	if ruleOff("given-example") {
		return false
	}
	undecided := slices.ContainsFunc(w.state.Steps, func(other *task.Step) bool { return other != step && !ended(other) && other.CheckFrom == "" })
	return !slices.ContainsFunc(step.Given, func(name string) bool {
		return !w.calledExample(name, name) || w.toChange(name) || undecided && w.hasTwin(name)
	})
}

// hasTwin: the file is one of two that belong together. The check of another step may be measured with them, and then the report says that.
func (w *Worker) hasTwin(name string) bool {
	return slices.ContainsFunc(w.twins(), func(names []string) bool { return slices.Contains(names, name) })
}

// toChange: a sentence of the task that names the file, or the one after it ("Add a line to it."), speaks of a change.
func (w *Worker) toChange(name string) bool {
	named := false
	for _, sentence := range split(sentenceEnd, w.state.Goal) {
		names := strings.Contains(sentence, filepath.Base(name))
		if (names || named) && changes.Search(anyFileName.Sub("", sentence)) != nil { // edits.txt is a name, not a wish
			return true
		}
		named = names
	}
	return false
}

package worker

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// Which of two plans is taken. The words of the user say what a task needs; a file that they do not speak of is an idea of the model.

var startOfThing = py.Compile(`^(?:(?:write|create|make|add|build|a|an|the)\s+)+`, py.I)

// speaksIn: does the text name this file? With or without its folder.
func speaksIn(text, name string) bool {
	base := filepath.Base(name)
	return name != "" && (py.Compile(`(?<![\w.-])`+py.Escape(base)+`(?![\w-]|\.\w)`).Search(text) != nil || slices.Contains(fileNames(text), name)) // 結果をresult.txtに書く
}

// better: is the second plan the better one? The plan with more new files was, and that rewarded invention: `Task.html` and `test.md`,
// which no task spoke of, beat the plan that had just md2html.py. So the plan with more of what the task speaks of counts, and
// of two with as much the one with less besides. Else the first stays. A goal that names no file to write ("a page about tea") says
// nothing on this, and there the number counts.
func (w *Worker) better(second, first []part) bool {
	if len(first) == 0 {
		return true
	}
	if ruleOff("asked-plan") || !slices.ContainsFunc(split(sentenceEnd, w.state.Goal), func(s string) bool { return len(asksFor(s)) > 0 }) {
		return w.newFiles(second) > w.newFiles(first)
	}
	asked, besides := w.spokenOf(second)
	before, more := w.spokenOf(first)
	return asked > before || asked == before && asked > 0 && besides < more
}

// spokenOf counts the new files of a plan that the task speaks of, by their name or by the words that the model gives for them ("a
// stylesheet"), and the steps that are neither that nor the change of a file that is there: ideas of the model, and examples of
// the user. Whether the task changes any other file is asked later (onlyRead), and says nothing against a plan.
func (w *Worker) spokenOf(steps []part) (asked, besides int) {
	flat := func(s string) string { return strings.ToLower(strings.Join(py.Split(s), " ")) }
	goal, example := flat(w.state.Goal), map[string]bool{}
	for _, names := range w.twins() {
		example[names[0]], example[names[1]] = true, true
	}
	for _, step := range steps {
		if step.key == step.do {
			continue
		}
		given := step.given
		if given == "" && isFile(under(w.space.Root, step.key)) {
			given = step.key
		}
		thing := startOfThing.Sub("", flat(step.asked))
		switch {
		case given != "":
			if !slices.ContainsFunc(strings.Split(given, "\n"), func(name string) bool { return !example[name] }) {
				besides++
			}
		case speaksIn(w.state.Goal, step.key), thing != "" && len(fileNames(thing)) == 0 && py.Compile(`(?<!\w)`+py.Escape(thing)+`(?!\w)`).Search(goal) != nil:
			asked++
		default:
			besides++
		}
	}
	return asked, besides
}

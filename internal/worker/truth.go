package worker

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// Steps for what cannot change. For a task that said "data/orders.csv and data/orders.json show what goes in and what comes out", an 8B
// model planned "Write data/orders.csv: Create a sample CSV file". Asked whether such a file is only read, it answers by the words
// of the question and not by the task (onlyRead). The checks do say it: what one step is measured with is no work for another.

// byItsName gives a step for "orders.csv" the name of the file that is meant, data/orders.csv: else the step would be to make another
// one next to it.
func byItsName(step part) part {
	for _, name := range strings.Split(step.given, "\n") {
		if folder, base := filepath.Split(name); folder != "" {
			alone := py.Compile(`(?<![\w./-])` + py.Escape(base) + `(?![\w/-]|\.\w)`)
			if alone.Search(step.key) != nil {
				step.key, step.do = alone.Sub(name, step.key), alone.Sub(name, step.do)
			}
		}
	}
	return step
}

// leaveOut ends the planned steps for which there is nothing to do, before anything is asked or tried for them.
func (w *Worker) leaveOut() {
	for _, step := range w.state.Steps {
		if ended(step) || tries(step) > 0 {
			continue
		}
		if by, why := w.NoWork(step); why != "" {
			step.Status, step.NoWork = "done", why
			w.log("no_work", "step", step.ID, "files", step.Given, "held_by", by)
			w.save()
		}
	}
}

// goalInstead: a plan of nothing but files that the person gave is no plan. All its steps were over before the first turn, and the run said
// SUCCESS with nothing made. The task itself is the step then.
func (w *Worker) goalInstead() {
	last := 0
	for _, step := range w.state.Steps {
		if step.NoWork == "" {
			return
		}
		last = max(last, step.ID)
	}
	if last > 0 {
		w.store.AddStep(last+1, w.state.Goal, "", "")
		w.log("goal_instead", "step", last+1)
		w.save()
	}
}

// NoWork says why there is nothing to do for a planned step, and which step's check says so (0: the task itself does); "" when there may be something: every file
// that it names is a file of the user, and the check of that other step is measured with it.
//
// Not when the step has a check of its own (the tests of the user in test_calc.py: with them the step is how the tests are run, and
// it passes without work once the program is right), when it also makes a file, or when the task plainly orders one of the files:
// then the user wants two things that do not go together, and a step that fails says so.
func (w *Worker) NoWork(step *task.Step) (by int, why string) {
	if len(step.Given) == 0 || step.Check != "" || len(w.missing(step)) > 0 || ruleOff("truth-stays") {
		return 0, ""
	}
	for _, other := range w.state.Steps {
		if other != step && !slices.ContainsFunc(step.Given, func(name string) bool { return !w.holds(other.Check, name) || w.ordered(name) }) {
			is := "is"
			if len(step.Given) > 1 {
				is = "are"
			}
			return other.ID, fmt.Sprintf("%s %s what step %d is checked against", strings.Join(step.Given, " and "), is, other.ID)
		}
	}
	if w.onlyExamples(step) {
		if len(step.Given) > 1 {
			return 0, strings.Join(step.Given, " and ") + " are examples that you gave"
		}
		return 0, step.Given[0] + " is an example that you gave"
	}
	return 0, ""
}

// holds: is this file a fixed side of the check? A protected file that the check names, or one of an example: the answer, which is
// protected, or the input that belongs to it. The input is not put back when it changes, but with another input that answer is
// no longer the right one, and a comparison with an example is never given up.
//
// A file that a check only reads is not enough: "python3 -m pytest test_calc.py" does not say whether the task adds a test there.
func (w *Worker) holds(check, name string) bool {
	if w.space.IsProtected(name) && slices.Contains(checkWord.FindAll(check), name) {
		return true
	}
	drafting := !exists(filepath.Join(w.store.Dir, "protected", "list.json")) // nothing is worked on, so nothing is protected
	return slices.ContainsFunc(comparisons(check), func(c compared) bool {
		return (drafting || w.space.IsProtected(fileOf(c.answer)) || !ruleOff("folder-input") && w.space.ProtectsIn(fileOf(c.answer))) && (c.answer == py.Quote(name) || strings.HasPrefix(name, fileOf(c.answer)+"/") || given(c.command, name) || w.inGivenFolder(c.command, name) || strings.HasSuffix(c.command, `"file://$PWD/`+name+`"`))
	})
}

// given: the command gets this file.
func given(command, name string) bool { return slices.Contains(handedTo(command), name) }

// inGivenFolder, the rule folder-input: the command gets a folder of the person, and this text is in it. For `python3 site.py source out` a plan had the
// step "Write source/posts/bread.md: Keep or create the example". It wrote another post there, the step with the example wrote the old one back, and so
// they went on for two hours: the run was FAILED. A program in the folder may be what is to be changed.
func (w *Worker) inGivenFolder(command, name string) bool {
	if ruleOff("folder-input") || isProgramName(name) || !w.isOfPerson(name) {
		return false
	}
	return slices.ContainsFunc(handedTo(command), func(folder string) bool {
		folder = strings.TrimSuffix(folder, "/")
		return filepath.IsLocal(folder) && folder != "." && strings.HasPrefix(name, folder+"/") && isFolder(under(w.space.Root, folder)) && !w.writtenByCheck(folder)
	})
}

var checkWord = py.Compile(`[\w./-]+`)

// ordered: does a sentence of the task plainly say to write this file?
func (w *Worker) ordered(name string) bool {
	return slices.ContainsFunc(split(sentenceEnd, w.state.Goal), func(sentence string) bool {
		return slices.ContainsFunc(asksFor(sentence), func(asked string) bool { return filepath.Base(asked) == filepath.Base(name) })
	})
}

// examplesLast puts the steps for files of the user that come in twos behind the others, when the plan has a program: whether they are its
// examples is known when its check is made. An 8B model names them in the order of the text, sometimes before the program.
func (w *Worker) examplesLast(steps []part) []part {
	if ruleOff("truth-stays") || !slices.ContainsFunc(steps, func(s part) bool { return runnerOf(s.key) != "" && !isTest(s.key) }) {
		return steps
	}
	twin := map[string]bool{}
	for _, names := range w.twins() {
		twin[names[0]], twin[names[1]] = true, true
	}
	var first, last []part
	for _, step := range steps {
		if step.given != "" && !slices.ContainsFunc(strings.Split(step.given, "\n"), func(name string) bool { return !twin[name] }) {
			last = append(last, step)
		} else {
			first = append(first, step)
		}
	}
	return append(first, last...)
}

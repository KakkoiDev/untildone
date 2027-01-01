package worker

import (
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// What must be there at the end, whatever the check of a step says of it. P625 held only for a task of one step: in a plan, a check that
// also passes without the program (`! python3 sum.py x | grep -q Error`) made every step "done" before the program was made.

// notStarted is the rule last-starts: the programs that the task, or a step of it, shows in backticks as started, and that are not there.
// Only the last step of a plan is asked: before it, a later step may still make the program. Not a program that a step speaks of to take
// it away.
func (w *Worker) notStarted(step *task.Step) (missing []string) {
	steps := w.state.Steps
	if ruleOff("last-starts") || len(steps) < 2 || step != steps[len(steps)-1] {
		return nil
	}
	texts := []string{w.state.Goal}
	for _, s := range steps {
		texts = append(texts, s.Text)
	}
	for _, text := range texts {
		for _, m := range inBackticks.FindAllStringSubmatch(text, -1) {
			for _, name := range strings.Fields(m[1]) {
				start := runnerOf(name) + " " + name
				if runnerOf(name) == "" || m[1] != start && !strings.HasPrefix(m[1], start+" ") || placeholder.MatchString(name) ||
					w.exists(name) || w.unwritable(name) || slices.Contains(missing, name) ||
					slices.ContainsFunc(texts, func(t string) bool { return takesAway.Search(t) != nil && speaksIn(t, name) }) {
					continue
				}
				missing = append(missing, name)
			}
		}
	}
	return missing
}

// keepMade notes the programs that a step that ends as done has made.
func (w *Worker) keepMade(step *task.Step) {
	named := keepIf(step.Touched, func(name string) bool { return speaksIn(step.Text, name) })
	for _, name := range slices.Concat(step.Creates, named) {
		if isProgramName(name) && w.exists(name) && !w.unwritable(name) && !slices.Contains(step.Made, name) {
			step.Made = append(step.Made, name)
		}
	}
}

// goneSince is the rule made-stays: a program that this step made and that is not there any more, though nothing asked for that. A check
// that says nothing of it passed all the same, and a step without a check was not looked at again.
func (w *Worker) goneSince(step *task.Step) []string {
	if ruleOff("made-stays") {
		return nil
	}
	return keepIf(step.Made, func(name string) bool { return !w.exists(name) && !w.askedAway(step, name) })
}

// stillThere is the last look at a step without a check: nothing measures it but the files that must be there.
func (w *Worker) stillThere(step *task.Step) bool {
	missing := unique(slices.Concat(w.notStarted(step), w.goneSince(step)))
	if len(missing) == 0 || step.Status == "settled" {
		return true
	}
	what := "Required file missing: " + strings.Join(missing, ", ")
	step.LastCheck = "exit 1\n" + what
	if !slices.Contains(step.Tried, what) {
		step.Tried = lastOf(append(step.Tried, what), 6)
	}
	return false
}

var takingVerbs = wordSet("delete remove erase move rename merge combine join consolidate replace inline clean tidy")

// askedAway: the task or another step may want this file gone. Said too often rather than too seldom: a file that was to go and is wanted
// back is work that can never end. So a later order that takes away and names no file ("remove the old modules") counts.
func (w *Worker) askedAway(step *task.Step, name string) (yes bool) {
	defer tooLong()
	for _, sentence := range split(sentenceEnd, w.state.Goal) {
		if takesAway.Search(sentence) != nil && speaksIn(sentence, name) {
			return true
		}
	}
	return slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool {
		return s != step && slices.ContainsFunc(orders(s.Text), func(o order) bool {
			return takingVerbs[o.verb] && (speaksIn(o.whole, name) || s.ID > step.ID && len(fileNames(py.Head(o.whole, enough))) == 0)
		})
	})
}

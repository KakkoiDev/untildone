package worker

import (
	"regexp"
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
			command := asPython3(m[1])
			for _, name := range strings.Fields(command) {
				start := runnerOf(name) + " " + name
				if runnerOf(name) == "" || command != start && !strings.HasPrefix(command, start+" ") || placeholder.MatchString(name) ||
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

// takenLater: the step had been done, or a later one is, and a later one was told to take this file away: "Write draft.txt", then "Rename draft.txt
// to final.txt". The last look missed draft.txt, and a right result FAILED.
func (w *Worker) takenLater(step *task.Step, name string) bool {
	return slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool {
		return s.ID > step.ID && (step.Status == "done" || s.Status == "done") && slices.ContainsFunc(orders(s.Text), func(o order) bool {
			what := o.rest
			if end := whatItTakes.FindStringIndex(what); end != nil {
				what = what[:end[0]]
			}
			return carriesOff[o.verb] && speaksIn(what, name)
		})
	})
}

var (
	carriesOff = wordSet("delete remove erase move rename")
	// "Move draft.txt to final.txt" takes draft.txt, "Move the first line of draft.txt to final.txt" and "Delete all but draft.txt" do not
	whatItTakes = regexp.MustCompile(`(?i)\s(?:to|into|as|in|inside|from|out|of|but|except|with|without|so|that|which)\b`)
)

// butTaken, the rule taken-away, is the check of the harness that the files of a step are there, without those that a later step, which has begun, was
// told to take away, and that are gone. A person said "Delete b.txt" of a file that an earlier step had made. It was deleted, "test -s b.txt" failed, so
// finished work was broken, the file was put back, and that went round until the order was given up: FAILED, whatever the model did.
func (w *Worker) butTaken(step *task.Step) string {
	if ruleOff("taken-away") {
		return step.Check
	}
	later := keepIf(unique(slices.Concat(step.Creates, w.spoken(step.Text))), func(name string) bool {
		return !w.exists(name) && slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool { return s.ID > step.ID && s.Status != "todo" }) && w.takenLater(step, name)
	})
	parts := slices.DeleteFunc(strings.Split(step.Check, " && "), func(part string) bool {
		return slices.ContainsFunc(later, func(name string) bool {
			return part == "test -e "+py.Quote(name) || part == "test -s "+py.Quote(name) || strings.Contains(" && "+itReads(name)+" && ", " && "+part+" && ")
		})
	})
	if len(parts) == 0 {
		return "true"
	}
	return strings.Join(parts, " && ")
}

// alsoGone, the rule said-gone, is a check of the model for a step that is to be finished, and before it the look that the files which the step says to
// delete are gone. "add has to add. Delete old.txt." got a test of add; it passed, the step was done, the run said SUCCESS, and old.txt was there. Not
// for finished work: a later step may make a file of that name again.
func (w *Worker) alsoGone(step *task.Step) string {
	if ruleOff("said-gone") || step.Status == "done" || step.Check == "" {
		return step.Check
	}
	check := ""
	for _, name := range unique(toDelete(step.Text)) {
		if onlyAtTimes(step.Text, name) {
			continue
		}
		if gone := "test ! -e " + py.Quote(name); !strings.Contains(step.Check, gone) {
			check += "{ " + gone + " || { echo " + py.Quote(name+" is to be deleted, and it is still there") + "; false; }; } && "
		}
	}
	if check == "" {
		return step.Check
	}
	return check + "{ " + step.Check + "\n}"
}

var (
	endOfOrder = regexp.MustCompile(`[.!?;](?:\s|$)|\n`)
	atTimes    = regexp.MustCompile(`(?i)\b(?:when|whenever|if|unless|once|until|while|after|before|each|every|on|at)\b|(?:^|\s|` + "`" + `)--?[a-z]`)
)

// onlyAtTimes: "Remove todo.txt when it is empty", "On exit, delete lock.txt" say what the program does, and not that the file has to go now. To ask for
// that would have the model delete a file of the person.
func onlyAtTimes(text, name string) bool {
	for _, order := range endOfOrder.Split(text, -1) {
		if strings.Contains(order, name) && len(toDelete(order)) > 0 && !atTimes.MatchString(order) {
			return false
		}
	}
	return true
}

// onlyGone, the rule only-gone: the step says to delete files, and nothing else, so no test of a program can show it. "Delete old.txt." had a test asked
// for that fails: a model found that add(0.1, 0.2) is not 0.3, and a right program of the person was changed for it. Any other word is a reason to ask.
func onlyGone(text string) bool {
	names := toDelete(text)
	if ruleOff("only-gone") || len(names) == 0 {
		return false
	}
	slices.SortFunc(names, func(a, b string) int { return len(b) - len(a) })
	for _, name := range names {
		text = strings.ReplaceAll(text, name, " ")
	}
	return strings.Trim(ofDeleting.ReplaceAllString(text, ""), " \t\r\n.,;!`'\"/") == ""
}

var ofDeleting = regexp.MustCompile(`(?i)\b(?:please|delete|remove|erase|the|files?|folders?|and|also|too)\b|[,` + "`" + `'"/]`)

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

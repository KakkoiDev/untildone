package worker

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// TakeUp gives a step that was not done all its tries again, because a person asks for it: with what they say, and with their check
// if they give one.
//
// A check that the model thought up and that never passed may be the impossible part, so another one is made. What compares with
// the user's example, and what runs the tests, is no idea of the model: it stays.
func TakeUp(step *task.Step, said, check string) {
	step.Status, step.Before, step.Empty, step.Final = "todo", tries(step), false, false
	step.Rounds, step.Regressed, step.Fails, step.Reached = 0, 0, 0, nil
	waiting := Unheard(step)
	step.Clashes, step.Earlier = 0, step.Attempts
	if said != "" {
		if waiting && !strings.Contains("\n"+step.Said+"\n", "\n"+said+"\n") { // no server answered, or the person stopped it to say more
			said = step.Said + "\n" + said
		}
		if !waiting || len(said) > len(step.Said) {
			step.Said = said
		}
		step.Heard = 0
	}
	known := !ThoughtUp(step)
	switch {
	case check != "":
		if step.CheckFrom == "user" && !step.OwnCheck {
			step.Replaced = step.Check
		}
		step.Check, step.CheckFrom, step.LastCheck = check, "user", ""
		if !waiting || said == "" {
			step.Earlier = -1 // what was said is proven by it. Only what is said later, without a check, is not
		}
		step.OwnCheck = true
		step.Prove = false                                              // a test that was still to be written would take its place
		step.Best, step.Record, step.Far = nil, nil, ""                 // how far another check came says nothing about this one
		step.Suspected, step.Waits, step.Unsteady = false, false, false // what the person says is right is no guess of the model
	case !known:
		if step.Check != "" && !slices.Contains(step.RejectedChecks, step.Check) {
			step.RejectedChecks = append(step.RejectedChecks, step.Check)
		}
		step.Check, step.CheckFrom, step.LastCheck, step.Asked = "", "", "", 0
		step.Another = true
	default:
		step.RejectedChecks = slices.DeleteFunc(step.RejectedChecks, func(c string) bool { return c == step.Check })
		step.CheckTurn = tries(step)
	}
	step.Dropped, step.DroppedSaid = "", ""
}

// Unheard: the person said something, and no attempt was made since, or one that was stopped before its first turn.
func Unheard(step *task.Step) bool {
	return step.Said != "" && (step.Attempts == step.Earlier || step.Attempts == step.Earlier+1 && step.Turns == step.Since)
}

// AsItIs lets the work on a step begin from the files as they are now, because a person may have changed them since the run ended: what was
// kept of that run, its best version and the files as they were before it, is not put back over them.
func AsItIs(step *task.Step) {
	step.Saved, step.Best, step.Cleaned = 0, nil, step.Turns
}

// yoursStays: what a person changed between two runs is not undone with the work of the model. When it is a file that a step works on, the step goes
// on from the files as they are; anything else, such as a note or what the program wrote when it was tried by hand, goes into the kept versions
// and does not cost the step its best one.
func (w *Worker) yoursStays() {
	yours := w.state.Yours
	if len(yours) == 0 {
		return
	}
	w.state.Theirs = unique(append(w.state.Theirs, workspace.Tests(yours)...))
	again := []int{}
	for _, step := range w.open() {
		if step.Saved != step.ID {
			continue // nothing is kept that could be put back
		}
		start, best, first := w.snapshot(step, ""), w.snapshot(step, "-best"), w.snapshot(step, "-first")
		if slices.ContainsFunc(yours, func(name string) bool { return w.worksOn(step, name) }) ||
			w.space.Renew(start, yours) != nil || w.space.Renew(best, yours) != nil || w.space.Renew(first, yours) != nil {
			if aside := w.setAside(step, "-best"); os.MkdirAll(filepath.Dir(aside), 0o777) == nil && os.Rename(filepath.Join(best, "files"), aside) == nil {
				w.log("best_kept", "step", step.ID, "kept_in", aside) // it may have been farther than what the person has now
			}
			os.RemoveAll(best)
			AsItIs(step)
			again = append(again, step.ID)
		}
	}
	w.state.Yours = nil
	w.log("changed_between", "files", firstOf(yours, 20), "steps", again)
	w.save()
}

// worksOn: the step makes or changes this file, or it was there before and its check looks at it: how far another version came then says nothing.
func (w *Worker) worksOn(step *task.Step, name string) bool {
	if slices.Contains(slices.Concat(step.Creates, step.Touched, w.named(step), w.spoken(step.Text)), name) {
		return true
	}
	began := w.space.Began(w.snapshot(step, ""))
	return began != nil && began.File(name) && slices.Contains(anyFileName.FindAll(step.Check), name)
}

// Unproven: finished, and nobody looked at more than that a file is there, or that a program can be started (onlySeen).
func Unproven(step *task.Step) bool {
	return step.Status == "done" && step.NoWork == "" && !step.Away && !goneProves(step) && (step.CheckFrom == "none" || step.CheckFrom == "file" || onlySeen(step))
}

// goneProves: the step says to delete files and nothing else (the rule only-gone), and its check is the look that each of them is gone. That proves it,
// as it does for the step of a plan that only deletes (Away). "Delete old.txt." said with rework was done, old.txt was gone, and the run was UNPROVEN
// with the advice to say what proves it.
func goneProves(step *task.Step) bool {
	if step.CheckFrom != "file" || !onlyGone(step.Text) {
		return false
	}
	var looks []string
	for _, name := range unique(toDelete(step.Text)) {
		looks = append(looks, "test ! -e "+py.Quote(name))
	}
	parts := strings.Split(step.Check, " && ")
	slices.Sort(looks)
	slices.Sort(parts)
	return slices.Equal(looks, parts)
}

// ProveIt takes up a step that is finished but unproven, to have a test written for it. Its files may well be right as they are.
func ProveIt(step *task.Step) {
	step.Status, step.Before, step.Final, step.Prove = "todo", tries(step), false, true
	step.Rounds, step.Regressed, step.Fails, step.CheckTurn = 0, 0, 0, tries(step)
}

// ThoughtUp: the check is an idea of the model, so it may be the thing that is wrong.
func ThoughtUp(step *task.Step) bool {
	return step.CheckFrom == "model" && len(comparisons(step.Check)) == 0 && runsPython.Search(step.Check) == nil
}

// WrittenFromWords: the check is a test that the model wrote from what a person said. It failed before the repair, which says that it can
// see something, not that this is what the person meant: to "the messages come out in the wrong order", said of a right program, a model
// wrote a test about a carriage return inside a message.
func WrittenFromWords(step *task.Step) bool {
	return step.Added && step.CheckFrom == "model" && strings.Contains(step.Check, "rework_")
}

// givenUpForItsCheck is the rule another-check: the step ended because a check that the model thought up never passed. In a run of an hour,
// a 40B model wanted a line that no right program prints, and the step was left after 165 seconds. It gets one more round, with another check.
func givenUpForItsCheck(step *task.Step) bool {
	return !ruleOff("another-check") && step.Status == "settled" && step.Final && step.Rounds == 0 && step.Regressed < 3 &&
		step.Dropped != "" && step.Check == step.Dropped && ThoughtUp(step)
}

// personSays is what the person told about the result, for the model.
func personSays(step *task.Step) string {
	if step.Said == "" {
		return ""
	}
	return "THE PERSON LOOKED AT THE RESULT AND SAYS\n" + clipHead(step.Said, 1500)
}

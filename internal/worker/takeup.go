package worker

import (
	"slices"

	"github.com/KakkoiDev/untildone/internal/task"
)

// TakeUp gives a step that was not done all its tries again, because a person asks for it: with what they say, and with their check
// if they give one.
//
// A check that the model thought up and that never passed may be the impossible part, so another one is made. What compares with
// the user's example, and what runs the tests, is no idea of the model: it stays.
func TakeUp(step *task.Step, said, check string) {
	step.Status, step.Before, step.Empty, step.Final = "todo", tries(step), false, false
	step.Rounds, step.Regressed, step.Fails, step.Reached = 0, 0, 0, nil
	step.Clashes, step.Earlier = 0, step.Attempts
	if said != "" {
		step.Said, step.Heard = said, 0
	}
	known := !ThoughtUp(step)
	switch {
	case check != "":
		step.Check, step.CheckFrom, step.LastCheck = check, "user", ""
		step.OwnCheck = true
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

// AsItIs lets the work on a step begin from the files as they are now, because a person may have changed them since the run ended: what was
// kept of that run, its best version and the files as they were before it, is not put back over them.
func AsItIs(step *task.Step) {
	step.Saved, step.Best, step.Cleaned = 0, nil, step.Turns
}

// Unproven: finished, and nobody looked at more than that a file is there.
func Unproven(step *task.Step) bool {
	return step.Status == "done" && step.NoWork == "" && (step.CheckFrom == "none" || step.CheckFrom == "file")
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

package cli

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/supervisor"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/worker"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// putBack gives a task that is over back to the line: what `untildone rework` does, but it waits for its turn, and whoever asks for it can
// leave. A task that could not run is tried again. One that has begun and waits takes the words, too: a person has stopped it to say them, or
// says which tests of the model are right, one after the other.
func putBack(line *task.Queue, a *Args) int {
	rows, err := line.Rows()
	if err != nil {
		return problem("%s", proc.Error(err))
	}
	var row *task.Row
	for _, one := range rows {
		if one.ID == a.ID {
			row = one
		}
	}
	words := py.Strip(a.Said) != "" || a.Check != "" || a.Step != 0 || a.Accept
	open := ""
	if row != nil && a.Accept {
		open = staysOpen(row)
	}
	switch {
	case row == nil:
		tell(noTask(a.ID))
		return 2
	case row.Status == "running" && running(line):
		tell(fmt.Sprintf("task %d runs now. Wait for its end, or stop it first: untildone queue stop", row.ID))
		return 2
	case !words && (row.Status == "waiting" || row.Status == "running"):
		tell(fmt.Sprintf("task %d waits in line already", row.ID))
		return 2
	case !isDir(row.Dir):
		return problem("the folder of task %d is not there any more: %s", row.ID, row.Dir)
	}
	if wrong := reopened(row, a, words); wrong != "" {
		return problem("%s", wrong)
	}
	state := task.ReadState(filepath.Join(row.Dir, ".untildone", "state.json"))
	another := state != nil && !recordOf(row, state) // it would put the record of that one away
	found := false
	err = line.Change(func(rows *[]*task.Row) {
		for _, one := range slices.Clone(*rows) {
			if one.ID == row.ID {
				found = true
				if one.Status == "finished" || one.Status == "failed" {
					one.Status, one.Rounds, one.Place = "waiting", 0, 0
					if another {
						*rows = task.BehindBegun(*rows, one)
					}
				}
				if state != nil && !another {
					*rows = task.AheadOfWaiting(*rows, one)
				}
				one.Result, one.Errors = "", 0
			}
		}
	})
	if err != nil {
		return problem("%s", proc.Error(err))
	}
	if !found {
		tell(noTask(a.ID))
		return 2
	}
	say(fmt.Sprintf("task %d is in line again", row.ID))
	if open != "" {
		tell(fmt.Sprintf("note: your yes counts for the checks of the model, and does not answer this, so the task can end as UNPROVEN again: %s. What does: "+
			"untildone queue rework %d --step N --check \"COMMAND\" (N is in: untildone status %s)", open, row.ID, py.Quote(row.Dir)))
	}
	hint("Work through the line with: untildone queue run")
	return 0
}

// staysOpen is why a finished task is UNPROVEN when --accept is no answer to that: an example that nothing was compared with, for example. The task went
// back in line without a word, all of it ran again, and the same UNPROVEN came, with "Look at it yourself" to somebody who had just done so.
func staysOpen(row *task.Row) string {
	state := task.ReadState(filepath.Join(row.Dir, ".untildone", "state.json"))
	if state != nil && !worker.RuleOff("yes-seen") {
		state.NotCompared = nil // the yes does answer that (P1075)
	}
	if state == nil || state.Status != "done" || len(state.NotCompared)+len(state.SameAlways)+len(state.EmptyBreaks) == 0 {
		return ""
	}
	_, why := verdict(state)
	return strings.TrimSuffix(why, ". Look at it yourself")
}

// reopened takes up in the record of the task what has to be done again. "" when that went well.
func reopened(row *task.Row, a *Args, words bool) string {
	if !exists(filepath.Join(row.Dir, ".untildone", "state.json")) {
		if words {
			return fmt.Sprintf("nothing was made for task %d yet, so there is nothing to repair", row.ID)
		}
		return ""
	}
	store, err := open(row.Dir)
	if err != nil {
		return proc.Error(err)
	}
	lock, err := supervisor.Lock(store)
	if errors.Is(err, task.ErrLocked) {
		return fmt.Sprintf("a run works in the folder of task %d now. Wait for its end: untildone status %s", row.ID, py.Quote(row.Dir))
	}
	if err != nil {
		return proc.Error(err)
	}
	defer lock.Close()
	if store, err = task.Open(row.Dir); err != nil {
		return proc.Error(err)
	}
	goal, steps, _, wrong := assignment(ofRow(row), row.Dir)
	if wrong != "" {
		return wrong
	}
	state := store.State
	if state == nil || !same(state, goal, steps) {
		if words {
			return fmt.Sprintf("the record in %s is not the one of task %d: a later task worked there, or its task file was changed. To do it once more: untildone queue rework %d", row.Dir, row.ID, row.ID)
		}
		return "" // it begins anew
	}
	if !words && row.Status == "failed" { // it could not run, or had used its --attempts: it goes on where it was
		sparing(state)
		if err := store.Save(); err != nil {
			return proc.Error(err)
		}
		return ""
	}
	if a.Accept {
		if py.Strip(a.Said) != "" || a.Check != "" || a.Step != 0 {
			return "--accept says that the result is right, so it goes alone: without words, --step and --check"
		}
		if wrong := accept(store, row); wrong != "" {
			return wrong
		}
	} else if wrong := rework(store, a); wrong != "" {
		return ofTheLine(wrong, row)
	}
	state.Status, state.Trouble = "running", "" // as when it was stopped: the next run goes on
	if err := store.Save(); err != nil {
		return proc.Error(err)
	}
	return ""
}

// ofTheLine writes the commands that rework names as they are typed for a task of the queue: whoever reads them need not be in its folder,
// and `untildone rework` there or anywhere would not put it back in line.
func ofTheLine(said string, row *task.Row) string {
	return strings.NewReplacer("untildone rework", fmt.Sprintf("untildone queue rework %d", row.ID),
		"untildone status", "untildone status "+py.Quote(row.Dir), "untildone run", "untildone queue run").Replace(said)
}

// accept makes the checks that the model thought up, and that the program passes, those of the person, who has looked at the result and says that
// it is right.
func accept(store *task.Store, row *task.Row) string {
	state, ids := store.State, []int{}
	// The rule yes-counts: what the program does not pass of the cases that the model thought up is then wrong. They stayed, and the same UNPROVEN
	// came again: a right program could never be called so once the model had one wrong idea.
	open := worker.OnlySuspected(state)
	if worker.RuleOff("yes-counts") {
		open = nil
	}
	for _, s := range state.Steps {
		if s.Status == "done" && py.Strip(s.Check) != "" && (s.CheckFrom == "model" || s.CheckFrom == "user" && state.Drafted) {
			ids = append(ids, s.ID)
			if s.CheckFrom == "model" {
				worker.TakeUp(s, "", s.Check)
			}
		}
	}
	if len(open) > 0 {
		state.Looked = append(state.Looked, "You said that the result is right, so these cases do not count: "+strings.Join(suspects(state), ", "))
		state.Steps = slices.DeleteFunc(state.Steps, func(s *task.Step) bool { return slices.Contains(open, s.ID) })
		ids = append(ids, open...)
	}
	// A rule of the task for which no case could be run makes the run UNPROVEN (P718), and the report asks the person to look: the yes answers that too.
	noCase := !worker.RuleOff("yes-counts") && !worker.RuleOff("untried-counts") && worker.YesToNoCase(state)
	// The rule yes-seen: an example that no check compared is what the report asks the person to look at. They had, and the same UNPROVEN came again.
	if state.Status == "done" && len(state.NotCompared) > 0 && !worker.RuleOff("yes-seen") {
		state.YesTo, state.YesOf, state.YesSaw = append(state.YesTo, state.NotCompared...), "", worker.ProgramsIn(filepath.Dir(store.Dir))
	} else if len(ids) == 0 && !noCase {
		return "no check of the model waits for your yes here. To see what proves the work: untildone status " + py.Quote(row.Dir)
	}
	if state.Drafted {
		if isFile(row.Task) { // the next run reads it again
			text, err := task.ReadText(row.Task)
			if err == nil && task.IsDraft(text) {
				err = workspace.Overwrite(row.Task, task.Accepted(text))
			}
			if err != nil {
				return proc.Error(err)
			}
		}
		state.Drafted = false
	}
	state.Reworks = 0
	sparing(state)
	store.Log("rework", "steps", ids, "said", "", "accepted", true)
	return ""
}

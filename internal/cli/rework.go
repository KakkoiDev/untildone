package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/worker"
)

// rework gives the result back to the model, with what the person says about it. The files stay as they are.
//
// A step that did not pass is taken up again. Where all is done, or the step that is named is, what the person says is a step of its
// own: its check passes, so nothing would be done for it otherwise.
func rework(store *task.Store, a *Args) (problem string) {
	state, said := store.State, py.Strip(a.Said)
	if len(state.Steps) == 0 { // the words would become the only step, and when it passes nobody misses the task
		return "nothing was made here yet, not even a plan, so there is nothing to repair. Go on with the task: untildone run"
	}
	state.Reworks = 0 // a person asks: it has all its rounds again
	defer func() {    // also the steps that nothing was said about: the work goes on with every step that is open
		for _, s := range state.Steps {
			if problem == "" && s.Status != "done" {
				worker.AsItIs(s)
			}
		}
	}()
	find := func(id int) *task.Step {
		for _, s := range state.Steps {
			if s.ID == id {
				return s
			}
		}
		return nil
	}
	var again []*task.Step
	about := (*task.Step)(nil)
	if a.Step != 0 {
		about = find(a.Step)
		if about == nil {
			return fmt.Sprintf("there is no step %d here. The steps: untildone status", a.Step)
		}
		if about.Status != "done" {
			again = append(again, about)
		} else if said != "" { // the same words once more, after a try that did not get to the end of them: no second step
			for _, s := range state.Steps {
				if s.Added && s.Status != "done" && strings.HasPrefix(s.Text, said+"\nThis is about what was made for: "+firstLine(about.Text)) {
					again = append(again, s)
				}
			}
		}
	} else {
		// Of cases that the model thought up the person has said nothing yet: what they do say is no part of that repair, whose check knows
		// nothing of it. It gets a step and a test of its own, as when everything passed; without words the cases are repaired.
		guesses := []int{}
		if said != "" {
			guesses = worker.OnlySuspected(state)
		}
		for _, s := range state.Steps {
			if s.Status != "done" && !slices.Contains(guesses, s.ID) {
				again = append(again, s)
			}
		}
	}
	// Finished, and nothing tested it: a test is written for it, and passed. Also when the person has something to say about the rest.
	var unproven []*task.Step
	untested, _ := worker.Untested(state)
	for _, s := range untested {
		if a.Check == "" && worker.Provable(s) && (about == nil && s.PartOf == "" || about == s && said == "") { // a part is proven by its program
			unproven = append(unproven, s)
		}
	}
	if len(again) == 0 && said == "" && a.Check != "" && about != nil {
		again = append(again, about) // done, and the person knows a better proof
	}
	for _, s := range unproven {
		worker.ProveIt(s)
	}
	if len(unproven) > 0 {
		ids := []int{}
		for _, s := range unproven {
			ids = append(ids, s.ID)
		}
		store.Log("prove", "steps", ids)
		if len(again) == 0 && said == "" {
			return ""
		}
	}
	if said != "" {
		state.RulesLeft = nil
		state.Looked = nil // what was tried of the rules was tried on the program from before these words
	}
	// The words of the person as a step of their own, at the end. Its test is written from them.
	add := func() int {
		text, last := said, 0
		if about != nil {
			text += fmt.Sprintf("\nThis is about what was made for: %s", firstLine(about.Text))
		}
		for _, s := range state.Steps {
			last = max(last, s.ID)
		}
		source := ""
		if a.Check != "" {
			source = "user"
		}
		store.AddStep(last+1, text, a.Check, source)
		added := state.Steps[len(state.Steps)-1]
		added.Added = true
		return added.ID
	}
	if len(again) == 0 {
		if said == "" {
			switch {
			case about != nil:
				return fmt.Sprintf("step %d passed its check, so say what is wrong with it: untildone rework --step %d \"what should be different\"", about.ID, about.ID)
			case a.Check != "":
				return "nothing failed here, so say which step your check is for: untildone rework --step N --check \"COMMAND\". The steps: untildone status"
			case len(untested) > 0 && !slices.ContainsFunc(untested, worker.Provable):
				return fmt.Sprintf("nothing failed here, but your own check of step %d only looks whether the program is there. Say what proves it: untildone rework --step %d --check \"COMMAND\", "+
					"or what is wrong: untildone rework \"what should be different\"", untested[0].ID, untested[0].ID)
			}
			return "nothing failed here, so say what is wrong: untildone rework \"what should be different\""
		}
		store.Log("rework", "steps", []int{add()}, "said", said)
		return ""
	}
	if a.Check != "" && len(again) > 1 {
		return fmt.Sprintf("--check is for one step, and %d are open: say which with --step", len(again))
	}
	// A step that was made of earlier words has a test of those words, or none yet and is named by them: nothing of it knows the new ones,
	// and the run would end as SUCCESS with them left undone. So they get a step, and a test, of their own too.
	more := said != "" && a.Check == "" && slices.ContainsFunc(again, func(s *task.Step) bool {
		return s.Added && !s.Suspected && !s.Waits && s.CheckFrom != "user" && s.Text != said && !strings.HasPrefix(s.Text, said+"\n")
	})
	ids := []int{}
	for _, s := range again {
		worker.TakeUp(s, said, a.Check)
		ids = append(ids, s.ID)
	}
	if more {
		ids = append(ids, add())
	}
	store.Log("rework", "steps", ids, "said", said)
	return ""
}

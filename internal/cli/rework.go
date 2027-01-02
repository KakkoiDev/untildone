package cli

import (
	"fmt"
	"regexp"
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
	if wrong := garbledOption(a.Check); wrong != "" {
		return wrong
	}
	if wrong := copied(said, py.Strip(a.Check)); wrong != "" {
		return wrong
	}
	// The rule fine-is-fine. "that is fine" asks for nothing, but as a step of its own it made a finished task FAILED, after all the tries
	// of one step, and every later rework worked on that step again.
	if a.Check == "" && onlyApproves(said) && !worker.RuleOff("fine-is-fine") {
		return nothingAsked(state, a.ID > 0)
	}
	if len(state.Steps) == 0 { // the words would become the only step, and when it passes nobody misses the task
		return "nothing was made here yet, not even a plan, so there is nothing to repair. Go on with the task: untildone run"
	}
	state.Reworks = 0 // a person asks: it has all its rounds again
	defer func() {    // also the steps that nothing was said about: the work goes on with every step that is open
		if problem != "" {
			return
		}
		sparing(state)
		for _, s := range state.Steps {
			if s.Status != "done" {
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
	// A step that only waits for its test was finished. As when all passed, what is said about it is a step of its own: put on that step, it
	// was lost when no test came, and the step was done again as before.
	finished := func(s *task.Step) bool { return s.Status == "done" || s.Prove && said != "" && a.Check == "" }
	about := (*task.Step)(nil)
	if a.Step != 0 {
		about = find(a.Step)
		if about == nil {
			return fmt.Sprintf("there is no step %d here. The steps: untildone status", a.Step)
		}
		if !finished(about) {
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
			// Steps made of words do not count: the same words typed again must not find the cases accepted because the first time added one.
			guesses = worker.OnlySuspected(&task.State{Steps: slices.DeleteFunc(slices.Clone(state.Steps), func(s *task.Step) bool {
				return s.Added && !s.Suspected && !s.Waits
			})})
		}
		for _, s := range state.Steps {
			if !finished(s) && !slices.Contains(guesses, s.ID) {
				again = append(again, s)
			}
		}
	}
	// Finished, and nothing tested it: a test is written for it, and passed. Also when the person has something to say about the rest.
	var unproven []*task.Step
	untested, _ := worker.Untested(state)
	for _, s := range untested {
		if a.Check == "" && worker.Provable(s) && (about == nil && (s.PartOf == "" || s.Apart) || about == s && said == "") { // a part is proven by its program
			unproven = append(unproven, s)
		}
	}
	still := ""
	if len(again) == 0 && said == "" && a.Check != "" && about != nil {
		if still = worker.StillToCompare(state, about, a.Check); still == "" {
			again = append(again, about) // done, and the person knows a better proof
		}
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
		state.YesTo, state.YesOf, state.YesSaw = nil, "", "" // something is not right after all
		for _, s := range state.Steps {
			if s.Said == said && s.Status == "done" {
				s.Earlier = s.Attempts // said once more: the work of before was not enough
			}
		}
		worker.RulesOfBefore(state)
	}
	said += still // only one of them is not empty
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
			case len(untested) > 0 && untested[0].NoTests && !worker.Provable(untested[0]):
				return fmt.Sprintf("nothing failed here, but your own check of step %d runs the tests, and there are none. Have some written, or say what proves it: untildone rework --step %d --check \"COMMAND\", "+
					"or what is wrong: untildone rework \"what should be different\"", untested[0].ID, untested[0].ID)
			case state.Status == "done" && len(untested) == 0 && (state.LookSkipped || state.Unsure != ""):
				// What is not right yet is the look at the finished program. A task of the queue has no other command that makes up for it.
				store.Log("rework", "steps", []int{}, "said", "")
				return ""
			case len(untested) > 0 && !slices.ContainsFunc(untested, worker.Provable):
				looks := "whether the program is there"
				if worker.OnlyWords(untested[0]) {
					looks = "for words in the text of the program"
				}
				return fmt.Sprintf("nothing failed here, but your own check of step %d only looks %s. Say what proves it: untildone rework --step %d --check \"COMMAND\", "+
					"or what is wrong: untildone rework \"what should be different\"", untested[0].ID, looks, untested[0].ID)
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
	// Typed again, for example because no server answered: the step that was made of them is taken up, and no second one is made (P636).
	if more {
		text := said
		if about != nil {
			text += "\nThis is about what was made for: " + firstLine(about.Text)
		}
		if n := slices.IndexFunc(state.Steps, func(s *task.Step) bool {
			return s.Added && s.Status != "done" && (s.Text == text || about == nil && strings.HasPrefix(s.Text, said+"\n"))
		}); n >= 0 {
			if more = false; !slices.Contains(again, state.Steps[n]) {
				again = append(again, state.Steps[n])
			}
		}
	}
	ids := []int{}
	for _, s := range again {
		heard, check, waiting := s.Earlier, s.Check, worker.Unheard(s)
		worker.TakeUp(s, said, a.Check)
		// Without new words, and with the same check, it still counts that the last words were tried (P635): else a file that the person then
		// repaired by hand passed, and those words were made a second step, which failed.
		if said == "" && s.Said != "" && !waiting && !s.Suspected && check != "" && s.Check == check {
			s.Earlier = heard
		}
		ids = append(ids, s.ID)
	}
	if more {
		ids = append(ids, add())
	}
	store.Log("rework", "steps", ids, "said", said)
	return ""
}

// copied: the command was typed as the report shows it, and what stands there for the words of the person was taken for them. It made a
// finished task FAILED, and COMMAND took the place of the person's own check.
func copied(said, check string) string {
	switch {
	case said == "what should be different" || said == "...":
		return fmt.Sprintf("%q only stands for your own words, so nothing was changed. Say what is wrong, for example: untildone rework \"the total must have two decimals\"", said)
	case check == "COMMAND":
		return "COMMAND only stands for a command of yours, so nothing was changed. Give one that succeeds when the work is right, for example: " +
			"--check \"grep -q hello hello.txt\""
	}
	return ""
}

// sparing: the attempts of before do not count against the --attempts of the runs to come. It is kept in the record: a run that the queue starts,
// or one that goes on after a stop, knows nothing of the rework, and ended at once without a look at what the person had said.
func sparing(state *task.State) {
	for _, s := range state.Steps {
		s.Spared = s.Attempts
	}
}

var (
	praise = regexp.MustCompile(`^(ok|okay|fine|good|great|perfect|nice|thanks|thank|lgtm|works)$`)
	filler = regexp.MustCompile(`^(all|and|everything|is|it|it's|its|like|looks|look|no|now|so|that|that's|thats|the|this|very|well|yes|you|i)$`)
	noGood = regexp.MustCompile(`(?i)\bno\s+(good|great|nice|fine)\b`) // and not "no, it is fine"
	aWord  = regexp.MustCompile(`[^\s.,;:!()-]+`)
)

// onlyApproves: every word says that the result is good, or is a little word around one that does. Any other word may ask for something,
// so then the words are work: "it is not fine" and "make it look good" are.
func onlyApproves(said string) bool {
	if noGood.MatchString(said) {
		return false
	}
	good := false
	for _, word := range aWord.FindAllString(strings.ToLower(strings.ReplaceAll(said, "\u2019", "'")), -1) {
		if praise.MatchString(word) {
			good = true
		} else if !filler.MatchString(word) {
			return false
		}
	}
	return good
}

// onlyYesMissing: the work is UNPROVEN because only the model stands behind its checks, and for no other reason.
func onlyYesMissing(state *task.State) bool {
	untested, _ := worker.Untested(state)
	return state.Status == "done" && (state.OnlyOwn || len(state.OwnSteps) > 0) && state.Unsure == "" && len(state.NotCompared)+len(state.SameAlways)+len(state.EmptyBreaks)+len(untested) == 0
}

// sayYes is how a person takes over the checks of the model, or "" when the command is too long to be typed.
func sayYes(state *task.State, queued bool) string {
	if queued {
		return ": untildone rework --accept" // ofTheLine puts the number in
	}
	if state.Drafted {
		return ", take the line of `untildone draft` out of TASK.md, then: untildone run"
	}
	if s := lastTested(state); s != nil && !strings.ContainsAny(s.Check, "\n") && len(s.Check) <= 200 {
		return fmt.Sprintf(": untildone rework --step %d --check %s", s.ID, py.Quote(s.Check))
	}
	return ""
}

// nothingAsked says what was done with words that only approve, and what may be typed next.
func nothingAsked(state *task.State, queued bool) string {
	next := "If something is wrong, say what: untildone rework \"what should be different\""
	switch {
	case len(worker.OnlySuspected(state)) > 0:
		next = "If the cases that the report lists are right, and the program has to do them: untildone rework. If they are wrong, there is nothing to do"
	case slices.ContainsFunc(state.Steps, func(s *task.Step) bool { return s.Status != "done" }):
		next = "Some steps are not done. To have them worked on: untildone rework"
	case onlyYesMissing(state): // this person has just said that it is right, and nobody told them how that is made to count
		if yes := sayYes(state, queued); yes != "" {
			next = "To say that it is right" + yes + ". " + next
		}
	}
	return "your words ask for no change, so nothing was changed. " + next
}

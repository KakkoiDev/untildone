package supervisor

import (
	"slices"

	"github.com/KakkoiDev/untildone/internal/task"
)

// given is what the person said: the goal, the steps and the settings. state.json is within reach of every command: one that wrote `true` over the checks and
// ended its worker had the next worker believe it, and the run ended SUCCESS with nothing made. So the supervisor, which never reads
// these back from the file, holds them for as long as it lives (the rule `checks-stay`).
//
// The settings are in there, too: with another shell_prefix every check passed, and with another limit the run went on for ever.
type given struct {
	drafted bool
	goal    string
	protect []string
	config  task.Config
	steps   []task.Step
}

// givenBy takes the state as it was read from the file. What is in memory is not the same: the file has *** for the key of the server and
// another sign for a byte that is not UTF-8, and a step with one of these was taken for a changed one and not done any more.
func givenBy(state *task.State) *given {
	g := &given{drafted: state.Drafted, goal: state.Goal, protect: slices.Clone(state.Protect), config: state.Config}
	for _, step := range state.Steps {
		g.steps = append(g.steps, *step)
	}
	return g
}

// putInto says whether the state said otherwise. A step whose check was changed is not done any more.
func (g *given) putInto(state *task.State) (changed bool) {
	if g.drafted && !state.Drafted {
		state.Drafted, changed = true, true
	}
	if g.goal != state.Goal || !slices.Equal(g.protect, state.Protect) {
		state.Goal, state.Protect, changed = g.goal, slices.Clone(g.protect), true
	}
	if state.Config.PutBack(g.config) {
		changed = true
	}
	theirs := map[int]bool{} // the numbers of the steps that have a check or a tick of the person
	for n, was := range g.steps {
		at := slices.IndexFunc(state.Steps, func(s *task.Step) bool { return s.ID == was.ID })
		if at < 0 {
			step := was
			state.Steps = slices.Insert(state.Steps, min(n, len(state.Steps)), &step)
			changed = true
			theirs[was.ID] = was.CheckFrom == "user" || was.Ticked
			continue
		}
		step, other := state.Steps[at], false
		if step.Text != was.Text {
			step.Text, other = was.Text, true
		}
		if was.CheckFrom == "user" || was.Ticked {
			theirs[was.ID] = true
			if step.Check != was.Check || step.CheckFrom != was.CheckFrom || step.Ticked != was.Ticked {
				step.Check, step.CheckFrom, step.Ticked, other = was.Check, was.CheckFrom, was.Ticked, true
			}
		}
		if other {
			step.Status, step.LastCheck, changed = "todo", "", true
			if was.Ticked {
				step.Status = "done"
			}
		}
	}
	for _, step := range state.Steps {
		if !theirs[step.ID] && (step.CheckFrom == "user" || step.Ticked) { // nobody but the person makes a check theirs
			step.Ticked, changed = false, true
			if step.CheckFrom == "user" {
				step.CheckFrom = "model"
			}
		}
	}
	return changed
}

// keepGiven repairs state.json. Only while no worker runs: the one that runs has the truth in memory and writes over the file.
func (s *Supervisor) keepGiven() {
	if s.given == nil {
		return
	}
	state := task.ReadState(s.Store.Path)
	if state == nil || !s.given.putInto(state) {
		return
	}
	s.Store.State = state
	if err := s.Store.Save(); err == nil {
		s.Store.Log("given_restored")
	}
}

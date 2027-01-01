package plan

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// The last stage: the plan as a whole, the yes of the person, and the files.

// tryAll tries every check once more: the person may have moved steps or changed files since it was made.
func (e *Engine) tryAll() {
	s := &e.State
	if s.Ask != "" {
		return
	}
	for n := range s.Steps {
		step := &s.Steps[n]
		if gone := e.goneFrom(*step); gone != "" {
			e.note("The test of step %d is of no use any more: %s is not there any more. Please say anew how it is tested.", n+1, gone)
			e.dropTests(step)
			continue
		}
		if step.Written == step.Text && e.there(".untildone/state.json") { // it was tried before the work; what it says now is how far that is
			continue
		}
		why := ""
		if step.Words == "" && len(step.Tests) == 0 && e.thereAlready(n) {
			why = step.File + " is there already, or an earlier step makes it"
		} else {
			why = e.Try(step.check())
		}
		if why != "" {
			e.note("The test of step %d is of no use any more: %s. Please say anew how it is tested.", n+1, why)
			e.dropTests(step)
		}
	}
	if s.Ask = "approve"; slices.ContainsFunc(s.Steps, func(step Step) bool { return !step.Settled }) {
		e.enter(Tests)
	}
}

// goneFrom is a file of the examples of the step that has been removed since: its check can never pass.
func (e *Engine) goneFrom(step Step) string {
	for _, test := range step.Tests {
		for _, name := range []string{test.Input, test.Output} {
			if name != "" && !e.there(name) {
				return name
			}
		}
	}
	return ""
}

func (e *Engine) askApproval() Question {
	switch e.State.Ask {
	case "replace":
		return Question{Ask: e.inTheWay() + " is there already. Replace it? yes / no"}
	case "queue":
		return Question{Show: "Written: PLAN.md (for you) and TASK.md (for the model). Nothing is built yet.\n" +
			"The queue is the list of projects that wait to be worked on. The work begins only when you start it.", Ask: "Add this project to the queue? [Y/n]"}
	case "again":
		return Question{Show: "The plan of this folder is approved and written: PLAN.md and TASK.md.", Ask: "change: go back into it / new: begin another plan / quit"}
	case "end":
		return Question{Done: true}
	}
	return Question{Show: e.Markdown(), Ask: "Approve? yes / back"}
}

// inTheWay is the first file that nobody has allowed to replace.
func (e *Engine) inTheWay() string {
	for _, name := range []string{"PLAN.md", "TASK.md"} {
		if _, err := os.Lstat(filepath.Join(e.root, name)); err == nil && !slices.Contains(e.State.Replace, name) {
			return name
		}
	}
	return ""
}

func (e *Engine) takeApproval(text string) error {
	s := &e.State
	switch s.Ask {
	case "approve":
		if !one(text, yesses) {
			e.note("Nothing is written before you say yes. `back` changes the plan.")
			return nil
		}
		s.Replace = nil
		return e.write()
	case "replace":
		if !one(text, yesses) {
			s.Ask = "approve"
			e.note("Nothing was written, and %s is as it was. Give it another name, then approve again.", e.inTheWay())
			return nil
		}
		s.Replace = append(s.Replace, e.inTheWay())
		return e.write()
	case "queue":
		switch {
		case text == "" || one(text, yesses):
			if err := e.Queue(); err != nil {
				return err
			}
			s.Queued = true
		case !one(text, noes):
			e.note("Please type y or n.")
			return nil
		}
		s.Ask = "end"
	case "again":
		switch {
		case one(text, []string{"change"}):
			e.enter(Approval)
		case one(text, []string{"new"}):
			return e.anew()
		default:
			e.note("Please type change, new or quit.")
		}
	}
	return nil
}

// anew keeps the records of this plan under another name and begins an empty one.
func (e *Engine) anew() error {
	stamp := fmt.Sprint(e.Now().Unix())
	for _, name := range []string{"plan.json", "plan.jsonl"} {
		if err := os.Rename(e.path(name), e.path(strings.Replace(name, "plan", "plan-"+stamp, 1))); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	e.fresh()
	return nil
}

func (e *Engine) write() error {
	if e.inTheWay() != "" {
		e.State.Ask = "replace"
		return nil
	}
	if e.Alone != nil { // a run that began since puts TASK.md back, and the next one would do the old plan and call it done
		release, ok := e.Alone()
		if !ok {
			e.State.Ask = "approve"
			e.note("Nothing was written: a run works in this folder now, and it keeps TASK.md as it was when it began. "+
				"Your plan is kept. Approve it again when that run has ended: untildone status %s", py.Quote(e.root))
			return nil
		}
		defer release()
	}
	text, err := e.Task()
	if err != nil {
		e.note("Nothing was written: %s.", err)
		e.enter(Checklist)
		return nil
	}
	if err := workspace.Overwrite(filepath.Join(e.root, "PLAN.md"), e.Markdown()+"\n"); err != nil {
		return err
	}
	if err := workspace.Overwrite(filepath.Join(e.root, "TASK.md"), text); err != nil {
		return err
	}
	for n := range e.State.Steps {
		e.State.Steps[n].Written = e.State.Steps[n].Text
	}
	for _, name := range e.State.Left {
		if e.there(name) && !strings.Contains(text, name) {
			e.putAway(name)
		}
	}
	e.State.Left = nil
	e.enter(written)
	e.State.Ask = "queue"
	return e.keep("written", "files", []string{"PLAN.md", "TASK.md"})
}

// Markdown is PLAN.md: the plan for the person.
func (e *Engine) Markdown() string {
	s := e.State
	rows := []string{"# Plan", "", "## Problem", "", s.Problem}
	if len(s.Wrong) > 0 {
		rows = append(rows, "", "You added:")
		for _, one := range s.Wrong {
			rows = append(rows, "- "+oneLine(one))
		}
	}
	if s.OwnWords || s.Restated == nil {
		rows = append(rows, "", "## Understanding ("+s.On+": your own words, as above)")
	} else {
		rows = append(rows, "", "## Understanding (confirmed by you, "+s.On+")", "")
		for _, one := range s.Restated.Understanding {
			rows = append(rows, "- "+one)
		}
		for _, one := range s.Restated.Assumptions {
			rows = append(rows, "- taken for granted: "+one)
		}
	}
	for _, one := range s.Asked {
		answer := oneLine(one.Answer)
		if answer == "" {
			answer = "(no answer)"
		}
		rows = append(rows, "- "+one.Question+" You: "+answer)
	}
	rows = append(rows, "", "## Options", "")
	if s.Research.Why != "" {
		rows = append(rows, s.Research.Why, "")
	}
	for n, o := range s.Options {
		mark := ""
		if n+1 == s.Chosen {
			mark = " **(chosen by you)**"
		}
		rows = append(rows, fmt.Sprintf("%d. %s%s", n+1, o.Name, mark), "   - "+strings.ReplaceAll(o.shown(), "\n     ", "\n   - "))
	}
	rows = append(rows, "", "## Checklist and tests", "")
	return strings.Join(append(rows, e.testsInWords("")...), "\n")
}

// Task is TASK.md: the plan for the model. It is read back before it is written, because what a person typed can look like a step or
// a heading; then their words stand behind a >, where nothing of that counts.
func (e *Engine) Task() (string, error) {
	s := e.State
	title, rest, _ := strings.Cut(s.Problem, "\n")
	goal := slices.Clone(s.Wrong)
	if s.Restated != nil && !s.OwnWords {
		goal = append(goal, strings.Join(append(slices.Clone(s.Restated.Understanding), s.Restated.Assumptions...), "\n"))
	}
	for _, one := range s.Asked {
		if one.Answer != "" {
			goal = append(goal, one.Question+" "+one.Answer)
		}
	}
	if s.Chosen > 0 {
		goal = append(goal, "How: "+s.Options[s.Chosen-1].Name+". "+s.Options[s.Chosen-1].How)
	}
	body := strings.Join(slices.DeleteFunc(goal, func(one string) bool { return one == "" }), "\n\n")
	var items []task.Item
	steps := "\n\n## Steps\n"
	for _, step := range s.Steps {
		items = append(items, task.Item{Text: step.Text, Check: step.check()})
		steps += "- [ ] " + step.Text + "\n  check: `" + step.check() + "`\n"
	}
	for _, text := range []string{
		"# " + title + "\n\n" + py.Strip(py.Strip(rest)+"\n\n"+body) + steps,
		"# The task\n\n> " + strings.ReplaceAll(s.Problem+"\n\n"+body, "\n", "\n> ") + steps,
	} {
		if _, found := task.ParseMarkdown(text); slices.Equal(found, items) {
			return text, nil
		}
	}
	return "", errors.New("the steps cannot be written as a TASK.md that is read back with the same meaning. Say one that has a sign such as # or [, or a line that begins with check:, in other words")
}

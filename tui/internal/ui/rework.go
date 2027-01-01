package ui

import (
	"errors"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

// rework is the page on which a person says what is wrong with a result. The task goes back in line with it.
type rework struct {
	app  *App
	back screen
	task engine.Task
	w, h int

	form    *huh.Form
	what    *huh.Text
	proof   hinted
	said    string
	check   string
	step    int // 0: all of it
	first   string
	problem string
	sending bool
}

type reworkedMsg struct{ err error }

const inLineAgain = "It is in line again."

func canRework(t *engine.Task) bool {
	return (t.Status == engine.Finished || t.Status == engine.Failed) && !workedOnAlone(t) && !t.Unread
}

// rework opens that page. A task that could not run has nothing to say anything about: it is tried again.
func (a *App) rework(t engine.Task) tea.Cmd {
	if a.doing != "" {
		return nil
	}
	switch {
	case t.Status == engine.Running || workedOnAlone(&t):
		a.say(warn, "This task is being worked on. Wait for its end, then say what is wrong.")
		return nil
	case t.Status == engine.Waiting:
		a.say(plain, "This task waits for its turn. When it is over, you can say what is wrong.")
		return nil
	case t.Unread:
		return nil
	case t.Status == engine.Failed || len(t.Project.Steps) == 0:
		return a.act("Putting it back in line", func() (string, error) { return a.again(), a.engine.Rework(t.ID, "", 0, "") })
	}
	return a.goTo(newRework(a, a.current, t))
}

func (a *App) again() string {
	if a.running {
		return inLineAgain
	}
	return inLineAgain + " Press s to start."
}

func newRework(a *App, back screen, t engine.Task) *rework {
	r := &rework{app: a, back: back, task: t}
	r.ask()
	return r
}

// unfinished counts the steps that did not pass.
func (r *rework) unfinished() (n int) {
	for _, s := range r.task.Project.Steps {
		if s.Status != "done" {
			n++
		}
	}
	return n
}

func (r *rework) ask() {
	steps, open := r.task.Project.Steps, r.unfinished()
	title := "What is wrong, or missing?"
	if open > 0 || r.task.Project.Verdict == "UNPROVEN" {
		title = "What is wrong, or missing? (Empty: try again what is not right yet)"
	}
	r.what = huh.NewText().Key("said").Title(title).Placeholder("A comma in quotes splits the cell; it must not").ExternalEditor(false).Value(&r.said)
	r.proof = newHinted("You may leave it empty: then the model writes a test from your words.")
	fields := []huh.Field{r.what}
	r.first = "said"
	if len(steps) > 1 {
		options := []huh.Option[int]{huh.NewOption("All of it", 0)}
		for _, s := range steps {
			options = append(options, huh.NewOption(stepState(s).mark+" "+cut(fmt.Sprintf("%d. %s", s.ID, oneLine(clean(s.Text))), 60), s.ID))
		}
		fields = append(fields, huh.NewSelect[int]().Key("step").Title("Which step is it about?").Options(options...).Height(min(7, len(options)+1)).Value(&r.step))
	} else if len(steps) == 1 && open == 1 {
		r.step = steps[0].ID
	}
	fields = append(fields, r.proof.field.Key("check").Title("A command that succeeds when it is right").Value(&r.check).Validate(func(s string) error {
		switch s = strings.TrimSpace(s); {
		case s != "" && r.step == 0 && open > 1:
			return errors.New("Say which step this command is for: go back with shift+tab.")
		case s != "" && strings.TrimSpace(r.said) == "" && r.step == 0 && open == 0 && len(steps) > 1:
			return errors.New("Say which step this command proves, or what is wrong: go back with shift+tab.")
		case s == "" && strings.TrimSpace(r.said) == "" && open == 0 && r.task.Project.Verdict != "UNPROVEN":
			return errors.New("Every check passed, so say what is wrong: go back with shift+tab.")
		}
		return nil
	}))
	r.form = huh.NewForm(huh.NewGroup(fields...)).WithShowHelp(false).WithShowErrors(false).WithTheme(r.app.theme.huh()).WithKeyMap(formKeys())
	r.w = 0
}

func (r *rework) title() string { return fmt.Sprintf("Task %d  Repair", r.task.ID) }
func (r *rework) open() tea.Cmd { return r.form.Init() }
func (r *rework) tick() tea.Cmd { return nil }
func (r *rework) typing() bool  { return !r.sending }
func (r *rework) working() bool { return r.sending }

func (r *rework) update(msg tea.Msg) tea.Cmd {
	a := r.app
	switch msg := msg.(type) {
	case snapshotMsg:
		return nil
	case reworkedMsg:
		r.sending, a.doing = false, ""
		if msg.err != nil {
			r.problem = sentence(msg.err)
			if strings.Contains(msg.err.Error(), "nothing failed here") {
				r.problem = "Every check passed, so say what is wrong, or give a command for one step."
			}
			r.ask()
			return tea.Batch(r.form.Init(), a.read(true))
		}
		a.say(good, a.again())
		a.home.want = r.task.ID
		return tea.Batch(a.goTo(r.back), a.read(true))
	case tea.KeyPressMsg:
		if r.sending {
			return nil
		}
		r.problem = ""
		if msg.String() == "esc" {
			return a.goTo(r.back)
		}
	}
	if r.sending {
		return nil
	}
	cmd := passOn(r.form, msg, r.first, "check")
	if r.form.State == huh.StateCompleted {
		return r.send()
	}
	return cmd
}

func (r *rework) send() tea.Cmd {
	a := r.app
	if a.doing != "" {
		r.ask()
		return r.form.Init()
	}
	step, check, said := r.step, strings.TrimSpace(r.check), strings.TrimSpace(r.said)
	r.sending, a.doing, a.notice = true, "Putting it back in line", note{}
	return to(r, func() tea.Msg { return reworkedMsg{a.engine.Rework(r.task.ID, said, step, check)} })
}

func (r *rework) resize(w, h int) {
	if w == r.w && h == r.h {
		return
	}
	r.w, r.h = w, h
	hints(h >= 9, r.proof)
	r.what.Lines(max(1, min(4, h-14)))
	r.form.WithWidth(w - 2).WithHeight(h)
	r.form.Update(nil) // draws the fields again
}

func (r *rework) view() string { return indent(r.form.View()) }

func (r *rework) note() note {
	if r.problem != "" {
		return note{bad, r.problem}
	}
	if n := formError(r.form); n != "" {
		return note{bad, n}
	}
	return note{dim, "The files stay as they are now; the model repairs them when its turn comes."}
}

func (r *rework) keys() []key.Binding {
	return []key.Binding{bind("enter", "next", "enter"), bind("esc", "leave", "esc"), bind("ctrl+j", "new line", "ctrl+j"), bind("shift+tab", "back", "shift+tab")}
}

// ownTest is the first step that only a test of the model proves, or nil.
func (p *taskPage) ownTest() *engine.Step {
	t := &p.task
	if t.Project.Verdict != "UNPROVEN" || t.Status == engine.Running || t.Project.Alive {
		return nil
	}
	for i, s := range t.Project.Steps {
		if s.Status == "done" && s.CheckFrom == "model" && strings.TrimSpace(s.Check) != "" {
			return &t.Project.Steps[i]
		}
	}
	return nil
}

// accept makes the test of the model the one of the person: what it proves is proven then.
func (p *taskPage) accept() tea.Cmd {
	s, a := p.ownTest(), p.app
	if s == nil || a.doing != "" {
		return nil
	}
	p.tab = steps
	id, step, check := p.task.ID, s.ID, s.Check
	a.ask = &question{
		text: fmt.Sprintf("Does this prove step %d?  %s", step, cut(oneLine(clean(check)), 120)),
		yes:  "it is right",
		do: func() tea.Cmd {
			return a.act("Taking over the test", func() (string, error) { return a.again(), a.engine.Rework(id, "", step, check) })
		},
	}
	return nil
}

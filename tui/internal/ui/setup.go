package ui

import (
	"context"
	"errors"
	"net/url"
	"os/exec"
	"slices"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

// setup is the page Settings.
type setup struct {
	app    *App
	old    engine.Settings
	was    engine.Settings // the same as this page writes them: a slash at the end of the address is no change of the person
	form   *huh.Form
	pick   *huh.Select[string]
	hinted []hinted
	w, h   int

	url, model, hours, command string
	search                     bool

	tried   string // the address that was tested last
	testing bool
	server  engine.Server
	problem string
}

type (
	testMsg struct {
		url    string
		server engine.Server
	}
	savedMsg struct{ err error }
)

func newSetup(a *App) *setup {
	s := a.settings
	p := &setup{app: a, old: s, url: s.URL, model: s.Model, hours: strconv.FormatFloat(s.Hours, 'f', -1, 64), command: s.ServerCmd, search: !s.NoSearch}
	if s.Hours <= 0 {
		p.hours = "1"
	}
	p.was = p.now()
	p.ask()
	return p
}

func (p *setup) ask() {
	p.pick = huh.NewSelect[string]().Key("model").Title("Model").Options(p.models()...).Value(&p.model)
	where := newHinted("The model runs there. With Ollama: http://127.0.0.1:11434/v1")
	hours := newHinted("If it is not finished by then, the next task has a turn. It goes on later; nothing is lost.")
	command := newHinted("Only if untildone is to start it for you. With Ollama, leave it empty.")
	p.hinted = []hinted{where, hours, command}
	p.form = huh.NewForm(huh.NewGroup(
		where.field.Key("url").Title("Address of the model server").Value(&p.url).Validate(goodURL),
		p.pick,
		huh.NewSelect[bool]().Key("search").Title("Search the web while you plan?").Options(
			huh.NewOption("Yes, and show me what is looked up", true),
			huh.NewOption("No, nothing leaves this machine", false)).Value(&p.search),
		hours.field.Key("hours").Title("Longest turn of one task, in hours").Value(&p.hours).Validate(goodHours),
		command.field.Key("command").Title("Command that starts the model server").Value(&p.command),
	)).WithShowHelp(false).WithShowErrors(false).WithTheme(p.app.theme.huh()).WithKeyMap(formKeys())
	p.w = 0
}

// models lists what can be chosen; what is set now is always among it.
func (p *setup) models() []huh.Option[string] {
	list := []huh.Option[string]{huh.NewOption("The first one the server has", "")}
	for _, m := range p.server.Models {
		if m != "" {
			list = append(list, huh.NewOption(m, m))
		}
	}
	for _, m := range []string{p.old.Model, p.model} {
		if !slices.ContainsFunc(list, func(o huh.Option[string]) bool { return o.Value == m }) {
			label := oneLine(m)
			if p.server.Up {
				label += " (not on this server)"
			}
			list = append(list, huh.NewOption(label, m))
		}
	}
	return list
}

func goodURL(s string) error {
	if u, err := url.Parse(address(s)); err != nil || u.Host == "" {
		return errors.New("This is not an address. It looks like this: http://127.0.0.1:11434/v1")
	}
	return nil
}

func address(s string) string {
	s = strings.TrimRight(strings.TrimSpace(s), "/")
	if s != "" && !strings.Contains(s, "://") {
		s = "http://" + s
	}
	return s
}

func toHours(s string) (float64, error) {
	return strconv.ParseFloat(strings.Replace(strings.TrimSpace(s), ",", ".", 1), 64)
}

func goodHours(s string) error {
	if h, err := toHours(s); err != nil || !(h > 0 && h <= 1000) {
		return errors.New("Give a number of hours above 0, such as 1 or 0.5.")
	}
	return nil
}

func (p *setup) now() engine.Settings {
	h, err := toHours(p.hours)
	if err != nil {
		h = p.old.Hours
	}
	return engine.Settings{URL: address(p.url), Model: p.model, Hours: h, ServerCmd: strings.TrimSpace(p.command), NoSearch: !p.search}
}

func (p *setup) title() string  { return "Settings" }
func (p *setup) dirty() bool    { return p.now() != p.was && address(p.url) != "" }
func (p *setup) typing() bool   { return true }
func (p *setup) working() bool  { return p.testing }
func (p *setup) tick() tea.Cmd  { return nil }
func (p *setup) oneLine() bool  { return oneLiner(p.form) }
func (p *setup) choosing() bool { return choosing(p.form) }
func (p *setup) open() tea.Cmd  { return tea.Batch(p.form.Init(), p.test()) }

func (p *setup) test() tea.Cmd {
	at := address(p.url)
	if at == p.tried || goodURL(at) != nil {
		return nil
	}
	p.tried, p.testing = at, true
	e := p.app.engine
	return to(p, func() tea.Msg {
		ctx, stop := context.WithTimeout(context.Background(), probeLimit)
		defer stop()
		return testMsg{at, cleanServer(e.Probe(ctx, at))}
	})
}

// goodCommand finds a program that is not there now, and not when the server is gone in the night.
func goodCommand(text string) error {
	words := strings.Fields(text)
	if len(words) == 0 || strings.ContainsAny(words[0], "'\"\\$=~") {
		return nil
	}
	if _, err := exec.LookPath(words[0]); err != nil {
		return errors.New("The command that starts the server cannot run: there is no program " + words[0] + " here.")
	}
	return nil
}

func (p *setup) save() tea.Cmd {
	a := p.app
	if a.doing != "" {
		return nil
	}
	for _, err := range []error{goodURL(p.url), goodHours(p.hours), goodCommand(p.command)} {
		if err != nil {
			p.problem = err.Error()
			return nil
		}
	}
	p.problem = ""
	a.doing, a.notice = "Saving", note{}
	next := p.now()
	return to(p, func() tea.Msg { return savedMsg{a.engine.Save(next)} })
}

func (p *setup) update(msg tea.Msg) tea.Cmd {
	a := p.app
	switch msg := msg.(type) {
	case snapshotMsg:
		return nil
	case testMsg:
		if msg.url == p.tried {
			p.testing, p.server = false, msg.server
			p.pick.Options(p.models()...)
			p.w = 0
		}
		return nil
	case savedMsg:
		a.doing = ""
		if msg.err != nil {
			p.problem = "Not saved: " + sentence(msg.err)
			return nil
		}
		text := "Settings saved."
		if a.running && p.now() != p.old {
			text += " The running queue takes them after a stop and a start (press s twice)."
		}
		a.say(good, text)
		return tea.Batch(a.goTo(a.home), a.read(true))
	case tea.KeyPressMsg:
		p.problem = ""
		switch msg.String() {
		case "esc":
			if p.dirty() {
				a.ask = &question{"Leave without saving your changes?", "leave", func() tea.Cmd { return a.goTo(a.home) }, "", nil}
				return nil
			}
			return a.goTo(a.home)
		case "ctrl+s":
			return p.save()
		case "ctrl+t":
			p.tried = ""
			if err := goodURL(address(p.url)); err != nil {
				p.problem = err.Error()
				return nil
			}
			return p.test()
		}
	}
	cmd := passOn(p.form, msg, "url", "command")
	if p.form.State == huh.StateCompleted {
		p.ask()
		return tea.Batch(p.form.Init(), p.save())
	}
	if p.form.GetFocusedField().GetKey() != "url" {
		cmd = tea.Batch(cmd, p.test())
	}
	return cmd
}

func (p *setup) resize(w, h int) {
	if w == p.w && h == p.h {
		return
	}
	p.w, p.h = w, h
	hints(h >= 7, w, p.hinted...)
	p.pick.Height(min(len(p.models())+1, max(3, h/3)))
	p.form.WithWidth(w - 2).WithHeight(h)
	p.form.Update(nil) // draws the fields again
}

func (p *setup) view() string { return indent(p.form.View()) }

func (p *setup) note() note {
	switch {
	case p.problem != "":
		return note{bad, p.problem}
	case formError(p.form) != "":
		return note{bad, formError(p.form)}
	case p.testing:
		return note{plain, p.app.spinner() + " Trying " + p.tried + " …"}
	case p.tried == "":
		return note{}
	case p.server.WantsKey:
		return note{warn, "! " + p.server.Error}
	case strings.HasPrefix(p.server.Error, "Something answers"):
		return note{warn, "! " + p.server.Error}
	case !p.server.Up && strings.Contains(p.tried, ":11434"):
		return note{warn, "! Ollama does not answer at " + p.tried + ". Start it, then press ctrl+t to try again."}
	case !p.server.Up:
		return note{warn, "! No model server answers at " + p.tried + ". Start it, then press ctrl+t to try again."}
	case len(p.server.Models) == 0:
		return note{warn, "! " + noModel}
	}
	return note{good, "✓ The server answers. It has " + engine.Plural(len(p.server.Models), "model") + "."}
}

func (p *setup) keys() []key.Binding {
	keys := []key.Binding{bind("enter", "next", "enter"), bind("ctrl+s", "save", "ctrl+s"), bind("esc", "leave", "esc"),
		bind("shift+tab", "back", "shift+tab"), bind("ctrl+t", "test", "ctrl+t"), p.app.helpKey()}
	switch at := p.form.GetFocusedField().GetKey(); at {
	case "model", "search":
		keys = slices.Insert(keys, 1, bind("↑↓", "choose", "up", "down"))
	case "url": // the first field has none before it
		keys = slices.Delete(keys, 3, 4)
	case "command": // on the last one enter saves, and the line said "enter next"
		keys = slices.Delete(keys, 0, 2)
		keys = slices.Insert(keys, 0, bind("enter", "save", "enter", "ctrl+s"))
	}
	return keys
}

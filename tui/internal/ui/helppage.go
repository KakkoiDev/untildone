package ui

import (
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

type helpPage struct {
	app   *App
	back  screen
	pager pager
	w     int
}

func newHelp(a *App, back screen) *helpPage { return &helpPage{app: a, back: back} }

func (p *helpPage) title() string { return "Help" }
func (p *helpPage) open() tea.Cmd { return nil }
func (p *helpPage) tick() tea.Cmd { return nil }
func (p *helpPage) typing() bool  { return false }
func (p *helpPage) working() bool { return false }

func (p *helpPage) update(msg tea.Msg) tea.Cmd {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "esc", "?", "enter", "backspace":
			return p.app.goTo(p.back)
		}
		p.pager.key(k)
	}
	return nil
}

func (p *helpPage) resize(w, h int) {
	if w != p.w {
		p.w = w
		p.pager.set(helpLines(w))
	}
	p.pager.resize(w, h)
}

func (p *helpPage) view() string { return p.pager.view(p.app.theme) }

func (p *helpPage) note() note {
	if n := len(p.pager.lines); n > p.pager.h && p.pager.top < p.pager.bottom() {
		return note{dim, "There is more below."}
	}
	return note{}
}

func (p *helpPage) keys() []key.Binding {
	return []key.Binding{bind("esc", "back", "esc"), bind("↑↓", "scroll", "up", "down"), bind("q", "quit", "q")}
}

func helpLines(w int) []line {
	b := painter{w: min(w, wide)}
	part := func(name string, rows [][2]string, k ...tone) {
		b.add(" ", plain, name, bold)
		for i, r := range rows {
			color := accent
			if k != nil {
				color = k[i]
			}
			b.add("   "+fit(r[0], 11), color, r[1], plain)
		}
		b.gap()
	}
	b.add(" ", plain, "You hand in a task. A model on your machine works on it in small steps, and a command checks every step. The queue takes one task after the other, also while this screen is closed.", plain)
	b.gap()
	part("Marks", [][2]string{
		{"✓", "done"},
		{"?", "finished, but not proven: look at it yourself"},
		{"~", "finished, but a check does not pass"},
		{"!", "given up, or it could not run"},
		{"▶", "being worked on"},
		{"·", "waiting"},
		{"↻", "untildone stepped in, so that the work went on"},
	}, good, warn, warn, bad, good, dim, warn)
	part("Everywhere", [][2]string{
		{"↑↓ or j k", "move"},
		{"enter", "open"},
		{"esc", "back"},
		{"?", "this page"},
		{"q", "quit; the queue goes on"},
		{"ctrl+c", "quit, also while you type"},
	})
	part("Tasks", [][2]string{
		{"n", "new task"},
		{"s", "start or stop the queue; stopping loses nothing"},
		{"x", "remove a task from the list; its files stay"},
		{"r", "repair: say what is wrong with a task that is over, or try it again"},
		{"f", "the files in the folder of the task"},
		{"K J", "move a waiting task up or down; shift+↑↓ too"},
		{"F L", "make a waiting task the first or the last one"},
		{"/", "show only some tasks"},
		{"o", "settings: server and model"},
	})
	part("A task", [][2]string{
		{"tab, 1-4", "Steps, Activity, Conversation, Result"},
		{"/", "search in Activity and Conversation"},
		{"a", "the test that the model wrote is right: it counts as yours"},
		{"r f x", "repair, files, remove, as in the list"},
		{"n N", "next and previous find"},
		{"g G", "top, and end (new lines appear by themselves)"},
	})
	return b.out[:len(b.out)-1]
}

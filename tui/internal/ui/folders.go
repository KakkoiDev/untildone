package ui

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
)

// folders lets the person walk to a folder. (The file picker of Bubbles cannot take the folder one is in, and trips over a
// folder that got smaller in between.)
type folders struct {
	app  *App
	back screen
	path string
	list list.Model
	err  string
	busy bool
}

type (
	folderMsg     struct{ path string } // the choice
	folderListMsg struct {
		path  string
		names []string
		err   error
	}
	folderRow string // "" = this one
)

func (f folderRow) FilterValue() string { return string(f) }

func newFolders(a *App, back screen, start string) *folders {
	f := &folders{app: a, back: back, path: start, list: list.New(nil, folderPainter{a.theme}, 80, 10)}
	l := &f.list
	l.SetShowTitle(false)
	l.SetShowFilter(false)
	l.SetFilteringEnabled(false)
	l.SetShowStatusBar(false)
	l.SetShowPagination(false)
	l.SetShowHelp(false)
	l.DisableQuitKeybindings()
	return f
}

func (f *folders) title() string { return "Pick a folder" }
func (f *folders) tick() tea.Cmd { return nil }
func (f *folders) typing() bool  { return false }
func (f *folders) working() bool { return f.busy }
func (f *folders) open() tea.Cmd { return f.read(f.path, true) }

// read lists the folders in path. With up it takes the nearest one above that exists.
func (f *folders) read(path string, up bool) tea.Cmd {
	f.busy = true
	return to(f, func() tea.Msg {
		entries, err := os.ReadDir(path)
		for up && err != nil && path != filepath.Dir(path) {
			path = filepath.Dir(path)
			entries, err = os.ReadDir(path)
		}
		var names []string
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".") {
				continue
			}
			dir := e.IsDir()
			if e.Type()&os.ModeSymlink != 0 {
				info, err := os.Stat(filepath.Join(path, e.Name()))
				dir = err == nil && info.IsDir()
			}
			if dir {
				names = append(names, e.Name())
			}
		}
		return folderListMsg{path, names, err}
	})
}

func (f *folders) leave(path string) tea.Cmd {
	cmd := f.app.goTo(f.back)
	if path == "" {
		return cmd
	}
	return f.back.update(folderMsg{path})
}

func (f *folders) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case folderListMsg:
		f.busy, f.err = false, ""
		if msg.err != nil {
			f.err = sentence(msg.err)
			return nil
		}
		f.path = msg.path
		items := []list.Item{folderRow("")}
		for _, n := range msg.names {
			items = append(items, folderRow(n))
		}
		f.list.SetItems(items)
		f.list.Select(0)
		return nil
	case tea.KeyPressMsg:
		if msg.String() == "esc" {
			return f.leave("")
		}
		if f.busy {
			return nil
		}
		switch msg.String() {
		case "enter", "right", "l":
			r, ok := f.list.SelectedItem().(folderRow)
			switch {
			case !ok:
				return nil
			case r != "":
				return f.read(filepath.Join(f.path, string(r)), false)
			case msg.String() == "enter":
				return f.leave(f.path)
			}
			return nil
		case "left", "h", "backspace":
			return f.read(filepath.Dir(f.path), false)
		}
	}
	var cmd tea.Cmd
	f.list, cmd = f.list.Update(msg)
	return cmd
}

func (f *folders) resize(w, h int) { f.list.SetSize(w, max(1, h-2)) }

func (f *folders) view() string {
	inRange(&f.list)
	return " " + f.app.theme.bold.Render(shortPath(f.path, f.app.opt.Home, f.list.Width()-2)) + "\n\n" + f.list.View()
}

func (f *folders) note() note {
	if f.err != "" {
		return note{bad, f.err}
	}
	return note{dim, "For a new folder, go back and type its name."}
}

func (f *folders) keys() []key.Binding {
	return []key.Binding{bind("enter", "open or take", "enter"), bind("←", "folder above", "left"), bind("↑↓", "move", "up"), bind("esc", "back", "esc")}
}

type folderPainter struct{ theme *theme }

func (p folderPainter) Height() int                         { return 1 }
func (p folderPainter) Spacing() int                        { return 0 }
func (p folderPainter) Update(tea.Msg, *list.Model) tea.Cmd { return nil }

func (p folderPainter) Render(out io.Writer, m list.Model, index int, item list.Item) {
	r, _ := item.(folderRow)
	text, style := oneLine(string(r))+"/", p.theme.plain
	if r == "" {
		text, style = "Take this folder", p.theme.good
	}
	bar := "   "
	if index == m.Index() {
		bar, style = p.theme.accent.Render(" ▌")+" ", style.Bold(true)
	}
	io.WriteString(out, bar+style.Render(cut(text, m.Width()-4)))
}

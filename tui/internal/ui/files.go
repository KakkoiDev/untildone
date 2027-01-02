package ui

import (
	"bytes"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

// files shows what is in the folder of a task, the newest first, and the text of one of them.
type files struct {
	app  *App
	page *taskPage // esc leads there
	back screen
	list list.Model
	more bool
	err  string // of the file that was to be read
	lost string // why the folder cannot be listed
	busy bool

	looking bool   // the folder is being listed
	status  string // of the task, and the end of its run, when that began
	ended   time.Time
	w       int
	shown   string // the file that is shown
	text    string
	pager   pager
}

type fileRow struct {
	name string
	size int64
	time time.Time
}

func (f fileRow) FilterValue() string { return f.name }

type (
	filesMsg struct {
		rows  []fileRow
		more  bool
		err   error
		again bool // a look that nobody asked for
	}
	textMsg struct {
		name, text string
		err        error
	}
)

const (
	mostFiles = 1000
	mostText  = 512 << 10
)

// tools are folders that programs fill, not the model.
var tools = []string{"node_modules", "__pycache__", "venv"}

func newFiles(a *App, page *taskPage) *files {
	f := &files{app: a, page: page, back: a.current, list: list.New(nil, filePainter{a.theme}, 80, 10)}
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

func (f *files) title() string { return fmt.Sprintf("Task %d  Files", f.page.task.ID) }

// tick looks again while the task is worked on, and once more when that is over: what the run writes has to appear here too.
func (f *files) tick() tea.Cmd {
	t := f.app.find(f.page.task.ID)
	if t == nil || f.looking || f.busy || f.shown != "" {
		return nil
	}
	if t.Status != engine.Running && !t.Project.Alive && string(t.Status) == f.status && t.Project.Ended.Equal(f.ended) {
		return nil
	}
	return f.look(true)
}
func (f *files) typing() bool  { return false }
func (f *files) working() bool { return f.busy }

func (f *files) open() tea.Cmd {
	f.busy = true
	return f.look(false)
}

func (f *files) look(again bool) tea.Cmd {
	f.looking, f.status, f.ended = true, "", time.Time{}
	if t := f.app.find(f.page.task.ID); t != nil {
		f.status, f.ended = string(t.Status), t.Project.Ended
	}
	dir := f.page.task.Dir
	return to(f, func() tea.Msg {
		m := filesIn(dir)
		m.again = again
		return m
	})
}

func filesIn(dir string) filesMsg {
	var out filesMsg
	seen := 0
	if real, err := filepath.EvalSymlinks(dir); err == nil { // WalkDir does not go into a link
		dir = real
	}
	err := filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			if path == dir {
				return err
			}
			return nil
		}
		hidden := strings.HasPrefix(e.Name(), ".") && path != dir
		if e.IsDir() {
			if hidden || slices.Contains(tools, e.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if seen++; seen > 20*mostFiles {
			out.more = true
			return fs.SkipAll
		}
		if info, err := e.Info(); err == nil && !hidden && info.Mode().IsRegular() {
			name, _ := filepath.Rel(dir, path)
			out.rows = append(out.rows, fileRow{name, info.Size(), info.ModTime()})
		}
		return nil
	})
	slices.SortStableFunc(out.rows, func(a, b fileRow) int { return b.time.Compare(a.time) })
	if len(out.rows) > mostFiles { // cut after sorting: the newest are the ones to show, wherever they stand in the alphabet
		out.rows, out.more = out.rows[:mostFiles], true
	}
	out.err = err
	return out
}

func textOf(dir, name string) textMsg {
	file, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		return textMsg{name, "", err}
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, mostText+1))
	switch {
	case err != nil:
	case bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0:
		return textMsg{name, "This file is no text.", nil}
	case len(data) == 0:
		return textMsg{name, "This file is empty.", nil}
	case len(data) > mostText:
		return textMsg{name, strings.ToValidUTF8(string(data[:mostText]), "") + "\n… and more", nil}
	}
	return textMsg{name, string(data), err}
}

func (f *files) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case filesMsg:
		f.looking, f.more, f.lost = false, msg.more, ""
		if !msg.again {
			f.busy, f.err = false, ""
		}
		if msg.err != nil {
			f.lost = sentence(msg.err)
		}
		was, _ := f.list.SelectedItem().(fileRow)
		top := f.list.Index() == 0 // who is at the newest stays there
		items := make([]list.Item, len(msg.rows))
		for i, r := range msg.rows {
			items[i] = r
		}
		f.list.SetItems(items)
		if at := slices.IndexFunc(msg.rows, func(r fileRow) bool { return r.name == was.name }); at >= 0 && !top {
			f.list.Select(at)
		}
		return nil
	case textMsg:
		f.busy, f.err = false, ""
		if msg.err != nil {
			f.err = sentence(msg.err)
			return nil
		}
		f.shown, f.text = msg.name, msg.text
		f.pager = pager{w: f.pager.w, h: f.pager.h}
		f.lay()
		return nil
	case tea.KeyPressMsg:
		k := msg.String()
		if f.shown != "" {
			if k == "esc" || k == "backspace" || k == "left" || k == "h" {
				f.shown, f.text = "", ""
				return nil
			}
			f.pager.key(msg)
			return nil
		}
		switch k {
		case "esc", "backspace", "left", "h", "f":
			return f.app.goTo(f.back)
		case "enter", "right", "l":
			if r, ok := f.list.SelectedItem().(fileRow); ok && !f.busy {
				f.busy = true
				dir := f.page.task.Dir
				return to(f, func() tea.Msg { return textOf(dir, r.name) })
			}
			return nil
		}
	}
	var cmd tea.Cmd
	f.list, cmd = f.list.Update(msg)
	return cmd
}

func (f *files) lay() {
	b := painter{w: max(4, f.w)}
	for _, l := range strings.Split(strings.TrimRight(clean(strings.ReplaceAll(f.text, "\t", "    ")), "\n"), "\n") {
		b.add(" ", plain, l, plain)
	}
	f.pager.set(b.out)
}

func (f *files) resize(w, h int) {
	f.list.SetSize(w, max(1, h-2))
	f.pager.resize(w, max(1, h-2))
	if w != f.w {
		f.w = w
		if f.shown != "" {
			f.lay()
		}
	}
}

func (f *files) view() string {
	home := f.app.opt.Home
	if f.shown != "" {
		return " " + f.app.theme.bold.Render(cut(oneLine(f.shown), f.w-2)) + "\n\n" + f.pager.view(f.app.theme)
	}
	head := " " + f.app.theme.bold.Render(shortPath(f.page.task.Dir, home, f.w-2)) + "\n\n"
	if len(f.list.Items()) == 0 {
		if f.busy || f.err != "" || f.lost != "" {
			return head
		}
		return head + " " + f.app.theme.dim.Render("There are no files yet.")
	}
	inRange(&f.list)
	return head + f.list.View()
}

func (f *files) note() note {
	switch {
	case f.err != "":
		return note{bad, f.err}
	case f.lost != "":
		return note{bad, f.lost}
	case f.shown != "" && len(f.pager.lines) > f.pager.h:
		return note{dim, fmt.Sprintf("Line %d of %d.", min(len(f.pager.lines), f.pager.top+f.pager.h), len(f.pager.lines))}
	case f.shown != "":
		return note{}
	case f.more:
		return note{dim, "There are more files than are shown here."}
	}
	return note{dim, "The newest first. What the folder held before is in .untildone/original/files."}
}

func (f *files) keys() []key.Binding {
	move := bind("↑↓", "move", "up", "down")
	if f.shown != "" {
		return []key.Binding{bind("esc", "back", "esc"), bind("↑↓", "scroll", "up", "down"), helpKey, bind("q", "quit", "q")}
	}
	return []key.Binding{bind("enter", "read", "enter"), bind("esc", "back", "esc"), move, helpKey, bind("q", "quit", "q")}
}

type filePainter struct{ theme *theme }

func (p filePainter) Height() int                         { return 1 }
func (p filePainter) Spacing() int                        { return 0 }
func (p filePainter) Update(tea.Msg, *list.Model) tea.Cmd { return nil }

func (p filePainter) Render(out io.Writer, m list.Model, index int, item list.Item) {
	r, _ := item.(fileRow)
	right := "  " + r.time.Local().Format("2 Jan 15:04") + "  " + sizeOf(r.size) + " "
	if m.Width() < 50 {
		right = ""
	}
	bar, style := "   ", p.theme.plain
	if index == m.Index() {
		bar, style = p.theme.accent.Render(" ▌")+" ", p.theme.bold
	}
	room := max(4, min(m.Width(), wide)-4-width(right))
	io.WriteString(out, bar+style.Render(fit(oneLine(clean(r.name)), room))+p.theme.dim.Render(right))
}

func sizeOf(n int64) string {
	switch {
	case n < 1000:
		return fmt.Sprintf("%4d B ", n)
	case n < 1000*1000:
		return fmt.Sprintf("%4d kB", n/1000)
	}
	return fmt.Sprintf("%4d MB", n/1000/1000)
}

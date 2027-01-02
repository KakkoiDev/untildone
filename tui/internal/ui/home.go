package ui

import (
	"cmp"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

type home struct {
	last  int         // the task that the cursor was at last
	place map[int]int // of each waiting task: 1 is the next one
	app   *App
	list  list.Model
	want  int       // go to this task when it is there
	more  []tea.Cmd // the moves that were asked for while another one was under way
	w, h  int
}

type row struct{ engine.Task }

func (r row) FilterValue() string { return r.Goal + " " + filepath.Base(r.Dir) }

// holds finds what contains the words. The list would also take letters that are strewn over the text, and "after" found almost everything.
func holds(term string, targets []string) (out []list.Rank) {
	term = strings.ToLower(strings.TrimSpace(term))
	for i, t := range targets {
		if strings.Contains(strings.ToLower(t), term) {
			out = append(out, list.Rank{Index: i})
		}
	}
	return out
}

func newHome(a *App) *home {
	h := &home{app: a, list: list.New(nil, rowPainter{a, 1}, 80, 20)}
	l := &h.list
	l.SetShowTitle(false)
	l.SetShowFilter(false)
	l.SetShowStatusBar(false)
	l.SetShowPagination(false)
	l.SetShowHelp(false)
	l.DisableQuitKeybindings()
	l.KeyMap.ShowFullHelp.SetEnabled(false)
	l.KeyMap.CloseFullHelp.SetEnabled(false)
	l.FilterInput.Prompt = ""
	l.Filter = holds
	return h
}

func (h *home) open() tea.Cmd { return nil }
func (h *home) tick() tea.Cmd { return nil }
func (h *home) working() bool { return false }
func (h *home) typing() bool  { return h.list.SettingFilter() }

func (h *home) title() string {
	n := len(h.list.VisibleItems())
	if n > h.list.Paginator.PerPage {
		return fmt.Sprintf("Tasks  %d of %d", h.list.Index()+1, n)
	}
	return "Tasks"
}

func (h *home) selected() *engine.Task {
	if r, ok := h.list.SelectedItem().(row); ok {
		return &r.Task
	}
	return nil
}

// fill takes over the tasks: at work, in line, over (newest first). The cursor stays on its task.
func (h *home) fill() {
	id := 0
	if t := h.selected(); t != nil {
		id = t.ID
	}
	tasks := slices.Clone(h.app.tasks)
	rank := func(t engine.Task) int {
		switch t.Status {
		case engine.Running:
			return 0
		case engine.Waiting:
			return 1
		}
		return 2
	}
	at := map[int]int{}
	h.place = map[int]int{}
	for i, t := range h.line() {
		at[t.ID], h.place[t.ID] = i, i+1
	}
	slices.SortStableFunc(tasks, func(x, y engine.Task) int {
		if d := cmp.Compare(rank(x), rank(y)); d != 0 {
			return d
		}
		if rank(x) == 2 {
			return cmp.Compare(y.ID, x.ID)
		}
		return cmp.Or(cmp.Compare(at[x.ID], at[y.ID]), cmp.Compare(x.ID, y.ID))
	})
	items := make([]list.Item, len(tasks))
	for i, t := range tasks {
		items[i] = row{t}
	}
	h.set(items)
	fresh := h.want != 0 && h.app.find(h.want) != nil
	if fresh {
		id, h.want = h.want, 0
	}
	if id != 0 {
		h.choose(id)
	}
	if fresh && h.list.IsFiltered() { // it came in behind a filter that hides it: nobody saw the task that was just put in line
		if t := h.selected(); t == nil || t.ID != id {
			h.list.ResetFilter()
			h.choose(id)
		}
	}
}

// set filters at once. The list would do it with a command: later, and for quick typing in any order.
func (h *home) set(items []list.Item) {
	at := h.list.Index()
	if filter := h.list.SetItems(items); filter != nil {
		h.list, _ = h.list.Update(filter())
		// SetItems counted the pages while nothing matched yet: there was one, and the cursor stayed on the first for good
		h.list.SetSize(h.list.Width(), h.list.Height())
		h.list.Select(max(0, min(at, len(h.list.VisibleItems())-1)))
	}
}

func (h *home) choose(id int) {
	for i, item := range h.list.VisibleItems() {
		if item.(row).ID == id {
			h.list.Select(i)
			return
		}
	}
	if n := len(h.list.VisibleItems()); h.list.Index() >= n {
		h.list.Select(max(0, n-1))
	}
}

func (h *home) update(msg tea.Msg) tea.Cmd {
	press, ok := msg.(tea.KeyPressMsg)
	if ok && !h.typing() {
		a := h.app
		switch press.String() {
		case "enter", "right", "l":
			if t := h.selected(); t != nil {
				return a.goTo(newTaskPage(a, *t))
			}
			return nil
		case "n":
			if a.create == nil {
				a.create = newCreate(a)
			}
			return a.goTo(a.create)
		case "s":
			return a.toggle()
		case "o":
			return a.goTo(newSetup(a))
		case "x", "delete":
			if t := h.selected(); t != nil {
				return a.remove(*t, nil)
			}
			return nil
		case "r":
			if t := h.selected(); t != nil {
				return a.rework(*t)
			}
			return nil
		case "a":
			if t := h.selected(); t != nil {
				return a.accept(*t)
			}
			return nil
		case "f":
			if t := h.selected(); t != nil {
				return a.goTo(newFiles(a, newTaskPage(a, *t)))
			}
			return nil
		case "K", "shift+up":
			return h.move("up")
		case "J", "shift+down":
			return h.move("down")
		case "F":
			return h.move("first")
		case "L":
			return h.move("last")
		}
	}
	before, typing := h.list.FilterValue(), h.typing()
	if t := h.selected(); t != nil && !h.typing() { // while one types, the list jumps to its first
		h.last = t.ID
	}
	var cmd tea.Cmd
	h.list, cmd = h.list.Update(msg)
	if h.list.FilterValue() != before {
		h.set(h.list.Items())
		h.choose(h.last) // the task one was at, and not the first
		return nil
	}
	if typing != h.typing() { // the list jumps to its first when the filter is opened, also when nothing is typed then
		h.choose(h.last)
	}
	return cmd
}

// remove takes a task out of the list, after a question. from is the page of that task, which is left then, or nil.
func (a *App) remove(t engine.Task, from *taskPage) tea.Cmd {
	if a.doing != "" { // the "yes" would be dropped: one thing at a time
		return nil
	}
	if !a.running && t.Orphan() {
		a.say(warn, "This task is still being worked on. Press s to stop it, then remove it.")
		return nil
	}
	if t.Status == engine.Running && a.running {
		a.say(warn, "This task is being worked on. Stop the queue first (press s), then remove it.")
		return nil
	}
	id, goal := t.ID, t.Goal
	a.ask = &question{
		text: "Remove “" + cut(goal, 50) + "” from the list? Its folder and all files stay.",
		yes:  "remove",
		do: func() tea.Cmd {
			if from != nil && a.current == screen(from) {
				a.goTo(a.home)
			}
			return a.act("Removing the task", func() (string, error) { return "Removed. Its folder and files are still there.", a.engine.Remove(id) })
		},
	}
	return nil
}

// line are the waiting tasks in the order in which they run, also those that a filter hides.
func (h *home) line() []engine.Task { return engine.Line(h.app.tasks) }

const (
	moving    = "Moving the task"
	saidFirst = "Moved to the front: it is the next one."
	saidLast  = "Moved to the end of the line."
)

// move asks untildone to give the chosen task another place. There is no question first: the opposite key takes it back.
func (h *home) move(place string) tea.Cmd {
	t, a := h.selected(), h.app
	if t == nil {
		return nil
	}
	if t.Status != engine.Waiting {
		if t.Status == engine.Running {
			a.say(warn, "This task is being worked on and keeps its place. Choose one that waits.")
		} else {
			a.say(warn, "This task is over, so it has no place in the line. Choose one that waits.")
		}
		return nil
	}
	line, id := h.line(), t.ID
	if a.doing == moving { // J three times is three places. Where they end is not known here: this line is older than the moves
		said := map[string]string{"first": saidFirst, "last": saidLast}[place]
		h.more = append(h.more, func() tea.Msg { return doneMsg{or(said, "Moved."), a.engine.Move(id, place)} })
		return nil
	}
	at := slices.IndexFunc(line, func(t engine.Task) bool { return t.ID == id })
	if at == 0 && (place == "up" || place == "first") {
		a.say(plain, "It is the first of those that wait already.")
		return nil
	}
	if at == len(line)-1 && (place == "down" || place == "last") {
		a.say(plain, "It is the last one already.")
		return nil
	}
	said := map[string]string{"up": "Moved one place up.", "down": "Moved one place down.", "first": saidFirst, "last": saidLast}[place]
	return a.act(moving, func() (string, error) { return said, a.engine.Move(id, place) })
}

func (h *home) keys() []key.Binding {
	if h.typing() {
		return []key.Binding{bind("enter", "keep the filter", "enter"), bind("esc", "show all", "esc")}
	}
	start := bind("s", "start", "s")
	if h.app.running {
		start = bind("s", "stop", "s")
	}
	if len(h.app.tasks) == 0 {
		return []key.Binding{bind("n", "new task", "n"), bind("o", "settings", "o"), bind("?", "help", "?"), bind("q", "quit", "q")}
	}
	start.SetEnabled(h.app.running || h.app.count(engine.Waiting) > 0)
	if !h.app.running && slices.ContainsFunc(h.app.tasks, engine.Task.Orphan) {
		start = bind("s", "stop", "s")
	}
	keys := []key.Binding{bind("enter", "open", "enter"), bind("n", "new", "n"), start, bind("?", "help", "?"), bind("q", "quit", "q"),
		bind("x", "remove", "x"), bind("/", "filter", "/"), bind("o", "settings", "o")}
	if t := h.selected(); t != nil && t.Status == engine.Waiting && h.app.count(engine.Waiting) > 1 {
		at := len(keys) - 2 // before the filter: a window of 80 columns does not have room for all
		keys = append(slices.Insert(keys, at, bind("K J", "move", "K", "J")), bind("F L", "first, last", "F", "L"))
	}
	if t := h.selected(); t != nil && canRework(t) {
		keys = slices.Insert(keys, 2, bind("r", "repair", "r"))
	}
	if t := h.selected(); t != nil && canAccept(t) {
		keys = slices.Insert(keys, 2, bind("a", "it is right", "a"))
	}
	if h.list.IsFiltered() {
		keys = append([]key.Binding{bind("esc", "show all", "esc")}, keys...)
	}
	return keys
}

func (h *home) note() note {
	a := h.app
	waiting := a.count(engine.Waiting)
	if h.typing() {
		return note{plain, "Show only tasks with: " + h.list.FilterInput.Value() + "▏"}
	}
	switch {
	case !a.loaded:
		return note{}
	case h.trouble() != "" && len(a.tasks) == 0: // it is in the middle of the page
		return note{}
	case h.trouble() != "":
		return note{bad, h.trouble()}
	case len(a.tasks) == 0 && a.unsaved(): // the page says "No tasks yet", and the head says what the server does
		return note{plain, unsavedTask}
	case a.known() && !a.server.Up && (a.settings.ServerCmd == "" || a.running):
		text := noServer(a.settings.URL, a.server, fromList)
		if len(a.tasks) == 0 && !a.server.WantsKey { // with tasks in the list, somebody has had a server before
			text += noServerYet
		}
		return note{warn, text}
	case a.emptyServer():
		return note{warn, noModel}
	case a.serverFails():
		return note{warn, serverFails}
	case a.lacksModel():
		text := "The server does not have the model " + a.model() + ". Press o to choose one that it has"
		if strings.Contains(a.settings.URL, ":11434") {
			text += ", or get it with: ollama pull " + a.model()
		} else {
			text += "."
		}
		return note{warn, text}
	case len(a.tasks) == 0:
		return note{}
	case h.list.IsFiltered():
		return note{plain, fmt.Sprintf("Only tasks with “%s”: %d of %d.", h.list.FilterValue(), len(h.list.VisibleItems()), len(a.tasks))}
	case !a.running && slices.ContainsFunc(a.tasks, func(t engine.Task) bool { return workedOnAlone(&t) }):
		return note{dim, "A task is being worked on without the queue. You may close this screen (q): the work goes on."}
	case !a.running && slices.ContainsFunc(a.tasks, engine.Task.Orphan):
		return note{warn, "The queue was killed, and its task works on alone. Press s to stop it."}
	case a.unsaved():
		return note{plain, unsavedTask}
	case !a.running && waiting > 0:
		return note{plain, "The queue is stopped, and " + engine.Plural(waiting, "task") + " wait" + map[bool]string{true: "s"}[waiting == 1] + ". Press s to start."}
	case a.running:
		return note{dim, "You may close this screen (q): the work goes on without it."}
	}
	// A task with the mark ? is through, and the list said only "All work is over": that it waits for the word of the person stood on its
	// own page alone.
	unproven := 0
	for i := range a.tasks {
		if canAccept(&a.tasks[i]) {
			unproven++
		}
	}
	// "Press enter to look at it" stood there also while the cursor was on another task, and enter opened that one.
	way, at := "", h.list.Index()
	if t := h.selected(); t == nil || !canAccept(t) {
		way = "Go to %s and press enter."
		for i, item := range h.list.VisibleItems() {
			if r := item.(row); canAccept(&r.Task) {
				way = "Go to %s with " + map[bool]string{true: "↑", false: "↓"}[i < at] + " and press enter."
				break
			}
		}
	}
	switch {
	case unproven == 1:
		return note{plain, "All work is over. One task (?) is finished but not proven: only you can say whether it is right. " + fmt.Sprintf(or(way, "Press enter to look at %s."), "it")}
	case unproven > 1:
		return note{plain, fmt.Sprintf("All work is over. %d tasks (?) are finished but not proven: only you can say whether they are right. ", unproven) +
			fmt.Sprintf(or(way, "Press enter to look at this %s."), "one")}
	}
	return note{dim, "All work is over. Press enter to see how a task went, or n for a new one."}
}

// trouble is why nothing can work at all.
func (h *home) trouble() string {
	switch a := h.app; {
	case a.readErr != "":
		return "The queue could not be read: " + a.readErr
	case a.missing != "":
		return a.missing
	}
	return ""
}

const unsavedTask = "Your new task is not in line yet. Press n to go on with it."

const welcome = `Hand in a task, and a small model on your own machine works on it until it is finished. That can take minutes or a whole night; you can leave.

1. Press n and say what you want.
2. Look at the steps, and at how each one is checked.
3. Press s to start. Come back later and read what happened.`

func (h *home) resize(w, height int) {
	if w == h.w && height == h.h {
		return
	}
	h.w, h.h = w, height
	gap := 1
	if height < 14 {
		gap = 0
	}
	h.list.SetDelegate(rowPainter{h.app, gap})
	h.list.SetSize(w, height+gap)
}

func (h *home) view() string {
	a := h.app
	if !a.loaded {
		return ""
	}
	if len(a.tasks) == 0 {
		if text := h.trouble(); text != "" {
			lines := wrap(text, min(h.w-2, 78))
			for i, l := range lines {
				lines[i] = " " + a.theme.bad.Render(l)
			}
			return strings.Join(lines, "\n")
		}
		lines := []string{" " + a.theme.bold.Render("No tasks yet"), ""}
		for _, l := range wrap(welcome, min(h.w-3, 76)) {
			lines = append(lines, " "+l)
		}
		if len(lines) > h.h { // the steps matter more than the introduction
			lines = lines[:2]
			for _, l := range wrap(welcome[strings.Index(welcome, "1."):], h.w-3) {
				lines = append(lines, " "+l)
			}
		}
		return strings.Join(lines, "\n")
	}
	if len(h.list.VisibleItems()) == 0 {
		return " " + a.theme.dim.Render("No task matches.")
	}
	inRange(&h.list)
	return h.list.View()
}

// inRange puts a list on a page that it has. The list draws items[start:end] of its page without looking, and a page behind the last one
// was a crash, "slice bounds out of range [18:13]": the window had grown or the tasks had become fewer while a later page was shown.
// Random keys with random window sizes found it, one time in ten.
func inRange(l *list.Model) {
	if n, per := len(l.VisibleItems()), l.Paginator.PerPage; n > 0 && per > 0 && l.Paginator.Page*per >= n {
		l.Select(n - 1)
	}
}

// wide is where lines for reading end on a very wide window; the eye loses longer ones.
const wide = 110

// rowPainter draws a task in two lines.
type rowPainter struct {
	app *App
	gap int
}

func (p rowPainter) Height() int                         { return 2 }
func (p rowPainter) Spacing() int                        { return p.gap }
func (p rowPainter) Update(tea.Msg, *list.Model) tea.Cmd { return nil }

func (p rowPainter) Render(out io.Writer, m list.Model, index int, item list.Item) {
	r, ok := item.(row)
	if !ok {
		return
	}
	t, w := p.app.theme, min(m.Width(), wide)
	s := p.app.state(&r.Task)
	bar, goalStyle := "  ", t.plain
	if index == m.Index() {
		bar, goalStyle = t.accent.Render("▌")+" ", t.bold
	}
	right := ""
	if w >= 60 {
		right = fmt.Sprintf("  %11s  %11s ", progress(&r.Project), howLong(&r.Task, p.app.now()))
	} else if n := progress(&r.Project); n != "" {
		right = " " + strings.TrimSuffix(n, " steps") + " "
	}
	room := w - 4 - width(right)
	fmt.Fprint(out, bar, t.tone(s.tone).Render(s.mark), " ", goalStyle.Render(fit(r.Goal, room)), t.dim.Render(right), "\n")

	room = w - 5
	words := cut(s.words, room)
	if index == m.Index() {
		bar = t.accent.Render("▌") + " "
	}
	second := bar + "  " + t.tone(s.tone).Render(words)
	if left := room - width(words) - 3; left >= 12 {
		second += t.dim.Render("   " + shortPath(r.Dir, p.app.opt.Home, left))
	}
	fmt.Fprint(out, second)
}

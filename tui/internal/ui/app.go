// Package ui is the terminal screen of untildone. It knows the engine only through engine.Engine.
package ui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
	"github.com/charmbracelet/x/ansi"
)

const (
	busyPoll   = time.Second
	idlePoll   = 3 * time.Second
	probeUp    = 30 * time.Second
	probeDown  = 5 * time.Second
	probeLimit = 4 * time.Second
	stale      = 8 * time.Second // older than this, what is shown is called old
	noticeTime = 10 * time.Second
	minWidth   = 24
	minHeight  = 8
)

type Options struct {
	Home string           // shown as ~
	Dir  string           // where the program was started
	Now  func() time.Time // for tests; nil = the clock
	Calm bool             // the spinner stands still
}

// screen is one of the pages. Its methods run on the event loop: anything that may take time belongs in a tea.Cmd.
type screen interface {
	title() string
	open() tea.Cmd
	update(tea.Msg) tea.Cmd
	tick() tea.Cmd
	resize(w, h int)
	view() string // at most the size given to resize
	note() note   // the one next step
	keys() []key.Binding
	typing() bool // letters are text
	working() bool
}

type note struct {
	tone tone
	text string
}

// App is the whole program: the pages, and what they share.
type App struct {
	engine engine.Engine
	opt    Options
	theme  *theme
	help   help.Model
	spin   spinner.Model
	turns  bool // the spinner is turning

	w, h    int
	home    *home
	current screen
	create  *create        // kept when the person leaves it half written
	jobs    sync.WaitGroup // drafts and checks, which are of no use without the screen

	tasks    []engine.Task
	settings engine.Settings
	running  bool
	loaded   bool
	readErr  string
	reading  poll

	server    engine.Server
	serverURL string // the address that server is about
	probed    bool
	probing   poll
	probeAt   time.Time

	missing   string // why the untildone command cannot be used
	version   poll
	versionAt time.Time

	doing    string // "Starting the queue", ...
	notice   note
	noticeAt time.Time
	ask      *question
	leaving  bool // ctrl+c was pressed once over unsaved text
}

// question is a yes or no before something that cannot be undone, or that the person would have to find a key for.
type question struct {
	text string
	yes  string
	do   func() tea.Cmd
	also string // one more key that is a yes
	no   func() // what a no leaves to say, or nil
}

type (
	tickMsg     struct{}
	restMsg     struct{} // some tasks were not read to the end yet
	snapshotMsg struct {
		tasks    []engine.Task
		running  bool
		settings engine.Settings
		err      error
	}
	probeMsg struct {
		url    string
		server engine.Server
	}
	versionMsg struct{ err error }
	doneMsg    struct { // an action of the person is over
		say string
		err error
	}
	pageMsg struct { // for this page, also when another one is in front of it
		page screen
		msg  tea.Msg
	}
)

func to(page screen, do func() tea.Msg) tea.Cmd {
	return func() tea.Msg { return pageMsg{page, do()} }
}

// poll keeps reads of one thing from overlapping.
type poll struct {
	busy, again bool
	ok          time.Time
}

// start says whether to read now. While a read is under way another is dropped; sure asks for a new one right after it, whose
// result counts instead.
func (p *poll) start(sure bool) bool {
	if p.busy {
		p.again = p.again || sure
		return false
	}
	p.busy = true
	return true
}

// done says whether the result is still wanted; if not, read again.
func (p *poll) done(now time.Time) bool {
	p.busy = false
	if p.again {
		p.again = false
		return false
	}
	p.ok = now
	return true
}

func New(e engine.Engine, opt Options) *App {
	if opt.Now == nil {
		opt.Now = time.Now
	}
	a := &App{engine: e, opt: opt, theme: newTheme(true), help: help.New(), probeAt: opt.Now()}
	a.help.Styles = a.theme.help
	a.help.ShortSeparator = "  "
	a.spin = spinner.New(spinner.WithSpinner(spinner.Spinner{Frames: spinner.MiniDot.Frames, FPS: time.Second / 5}))
	if opt.Calm {
		a.spin.Spinner.Frames = a.spin.Spinner.Frames[:1]
	}
	a.reading.ok = opt.Now()
	a.home = newHome(a)
	a.current = a.home
	return a
}

func (a *App) now() time.Time { return a.opt.Now() }

func (a *App) Init() tea.Cmd {
	return tea.Batch(tea.RequestBackgroundColor, a.read(false), a.checkVersion(), a.next())
}

func (a *App) next() tea.Cmd {
	wait := idlePoll
	if a.running {
		wait = busyPoll
	}
	return tea.Tick(wait, func(time.Time) tea.Msg { return tickMsg{} })
}

// read gets the queue; sure = something was just changed, so an answer already on its way is too old.
func (a *App) read(sure bool) tea.Cmd {
	if !a.reading.start(sure) {
		return nil
	}
	e := a.engine
	return func() tea.Msg {
		m := snapshotMsg{running: e.QueueRunning(), settings: e.Settings()}
		m.tasks, m.err = e.Tasks()
		for i := range m.tasks {
			t := &m.tasks[i]
			t.Goal, t.Result, t.Project.Now = oneLine(t.Goal), oneLine(t.Result), oneLine(t.Project.Now)
		}
		return m
	}
}

func (a *App) probe(sure bool) tea.Cmd {
	if !a.probing.start(sure) {
		return nil
	}
	e, url := a.engine, a.settings.URL
	return func() tea.Msg {
		ctx, stop := context.WithTimeout(context.Background(), probeLimit)
		defer stop()
		return probeMsg{url, cleanServer(e.Probe(ctx, url))}
	}
}

func cleanServer(s engine.Server) engine.Server {
	s.Error = oneLine(s.Error)
	models := make([]string, len(s.Models))
	for i, m := range s.Models {
		models[i] = oneLine(m)
	}
	s.Models = models
	return s
}

func (a *App) checkVersion() tea.Cmd {
	if !a.version.start(false) {
		return nil
	}
	e := a.engine
	return func() tea.Msg {
		_, err := e.Version()
		return versionMsg{err}
	}
}

// act runs something the person asked for, one at a time.
func (a *App) act(doing string, do func() (string, error)) tea.Cmd {
	if a.doing != "" {
		return nil
	}
	a.doing, a.notice = doing, note{}
	return func() tea.Msg {
		say, err := do()
		return doneMsg{say, err}
	}
}

func (a *App) say(k tone, text string) { a.notice, a.noticeAt = note{k, text}, a.now() }

func (a *App) goTo(s screen) tea.Cmd {
	a.current, a.ask, a.leaving = s, nil, false // a question is about the page it was asked on: "not in line yet" stood over the task in line
	return s.open()
}

// known tells whether the state of the server is known for the address in use.
func (a *App) known() bool { return a.probed && a.serverURL == a.settings.URL }

func (a *App) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmd := a.handle(msg)
	if a.busy() && !a.turns {
		a.turns = true
		cmd = tea.Batch(cmd, a.spin.Tick)
	}
	a.layout()
	if p, ok := a.current.(interface{ after() tea.Cmd }); ok { // the size is known only now
		cmd = tea.Batch(cmd, p.after())
	}
	return a, cmd
}

func (a *App) busy() bool { return a.doing != "" || a.current.working() }

func (a *App) handle(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		a.w, a.h = msg.Width, msg.Height
		return nil
	case tea.BackgroundColorMsg:
		if dark := msg.IsDark(); dark != a.theme.dark {
			*a.theme = *newTheme(dark)
			a.help.Styles = a.theme.help
		}
		return nil
	case tea.ModeReportMsg:
		if msg.Mode == ansi.ModeUnicodeCore {
			graphemes.Store(msg.Value == ansi.ModeReset || msg.Value == ansi.ModeSet || msg.Value == ansi.ModePermanentlySet)
		}
		return nil
	case spinner.TickMsg:
		if msg.ID != a.spin.ID() {
			break
		}
		if !a.busy() {
			a.turns = false
			return nil
		}
		var cmd tea.Cmd
		a.spin, cmd = a.spin.Update(msg)
		return cmd
	case pageMsg:
		return msg.page.update(msg.msg)
	case tickMsg:
		return tea.Batch(a.next(), a.poll())
	case restMsg:
		return a.read(false)
	case snapshotMsg:
		return a.snapshot(msg)
	case probeMsg:
		if !a.probing.done(a.now()) || msg.url != a.settings.URL {
			return a.probe(true)
		}
		a.server, a.serverURL, a.probed = msg.server, msg.url, true
		a.probeAt = a.now().Add(probeUp)
		if !a.server.Up {
			a.probeAt = a.now().Add(probeDown)
		}
		return nil
	case versionMsg:
		a.version.done(a.now())
		a.versionAt, a.missing = a.now(), ""
		if msg.err != nil {
			a.missing = sentence(msg.err)
		}
		return nil
	case doneMsg:
		if more := a.home.more; len(more) > 0 && msg.err == nil {
			a.home.more = more[1:]
			return tea.Batch(more[0], a.read(true)) // still moving
		}
		a.doing, a.home.more = "", nil
		var id alone
		if errors.As(msg.err, &id) {
			a.ask = &question{fmt.Sprintf("Task %d is still being worked on, although its queue was killed. Stop it? Nothing is lost.", int(id)), "stop it", func() tea.Cmd {
				return a.act("Stopping the task; it saves its work first", func() (string, error) { return queueIsStopped, a.engine.StopQueue() })
			}, "", nil}
		} else if msg.err != nil {
			a.say(bad, sentence(msg.err))
		} else if msg.say == inLineAgain || msg.say == thanks {
			a.offerStart(msg.say)
		} else {
			a.say(good, msg.say)
			if msg.say == nothingWaits {
				a.notice.tone = warn
			}
			switch msg.say { // the head says so at once, and the next look at the queue has the last word
			case queueRuns:
				a.running = true
			case queueIsStopped:
				a.running = false
			}
		}
		return a.read(true)
	case tea.KeyPressMsg:
		return a.key(msg)
	case tea.PasteMsg:
		if a.ask != nil {
			return nil
		}
		msg.Content = clean(msg.Content)
		if p, ok := a.current.(interface{ oneLine() bool }); ok && p.oneLine() {
			if first, more := firstLine(msg.Content); more {
				msg.Content = first
				a.say(warn, "Only the first line was pasted: there is room for one here.")
			}
		}
		return a.current.update(msg)
	}
	return a.current.update(msg)
}

func (a *App) poll() tea.Cmd {
	now := a.now()
	if a.notice.tone == good && now.Sub(a.noticeAt) > noticeTime {
		a.notice = note{}
	}
	cmds := []tea.Cmd{a.read(false), a.current.tick()}
	if a.loaded && !now.Before(a.probeAt) {
		cmds = append(cmds, a.probe(false))
	}
	if a.missing != "" && now.Sub(a.versionAt) > 30*time.Second {
		cmds = append(cmds, a.checkVersion())
	}
	return tea.Batch(cmds...)
}

func (a *App) snapshot(m snapshotMsg) tea.Cmd {
	before := a.reading.ok
	if !a.reading.done(a.now()) {
		return a.read(false)
	}
	moved := !a.loaded || m.settings.URL != a.settings.URL
	a.running, a.settings, a.readErr = m.running, m.settings, ""
	if !m.running && a.notice.text == queueRuns { // it is through already, or ended since
		a.notice = note{}
	}
	if m.err != nil {
		a.readErr = sentence(m.err)
		a.reading.ok = before // what is shown gets older
	}
	if m.err == nil || len(m.tasks) > 0 {
		a.tasks = m.tasks
	}
	if a.notice.text == nothingWaits && a.count(engine.Waiting) > 0 { // handed in from somewhere else meanwhile
		a.notice = note{}
	}
	a.loaded = true
	a.home.fill()
	cmds := []tea.Cmd{a.current.update(m)}
	if moved {
		cmds = append(cmds, a.probe(true))
	} else if early := a.now().Add(probeDown); a.server.Up && a.probeAt.After(early) && slices.ContainsFunc(a.tasks, func(t engine.Task) bool {
		return t.Status == engine.Running && onServer(t.Project.Now)
	}) { // "Server up" stood in the head for half a minute after the server was gone
		a.probeAt = early
	}
	if slices.ContainsFunc(a.tasks, func(t engine.Task) bool { return t.Unread }) {
		cmds = append(cmds, tea.Tick(100*time.Millisecond, func(time.Time) tea.Msg { return restMsg{} }))
	}
	return tea.Batch(cmds...)
}

func (a *App) key(msg tea.KeyPressMsg) tea.Cmd {
	// Two quick presses of esc that arrive in one read are the same bytes as alt+esc. Nothing happened, and the page stayed.
	if msg.String() == "alt+esc" {
		msg = tea.KeyPressMsg{Code: tea.KeyEscape}
	}
	if a.notice.text != "" && a.now().Sub(a.noticeAt) > time.Second {
		a.notice = note{}
	}
	if msg.String() == "ctrl+c" {
		if a.atRisk() != "" && !a.leaving {
			a.leaving = true
			return nil
		}
		return tea.Quit
	}
	if a.leaving { // "any other key goes on", and does nothing else
		a.leaving = false
		return nil
	}
	if msg.String() == "ctrl+z" {
		return tea.Suspend
	}
	if a.w > 0 && a.small() { // nothing of the screen can be seen there: "x" and "y" removed a task unseen
		if msg.String() == "q" && a.atRisk() == "" {
			return tea.Quit
		}
		return nil
	}
	if a.ask != nil {
		q := a.ask
		switch msg.String() {
		case "y", "Y", q.also:
			a.ask = nil
			return q.do()
		case "n", "N", "esc", "q", "enter":
			if a.ask = nil; q.no != nil {
				q.no()
			}
		}
		return nil
	}
	_, helpOpen := a.current.(*helpPage)
	if k := msg.String(); !helpOpen && (k == "ctrl+g" || k == "f1" || k == "?" && a.choosing()) {
		return a.goTo(newHelp(a, a.current))
	}
	if !a.current.typing() {
		switch msg.String() {
		case "q":
			if what := a.atRisk(); what != "" {
				a.ask = &question{what + " Quit and lose what you wrote?", "quit", func() tea.Cmd { return tea.Quit }, "", nil}
				return nil
			}
			return tea.Quit
		case "?":
			if !helpOpen {
				return a.goTo(newHelp(a, a.current))
			}
		}
	}
	return a.current.update(msg)
}

func (a *App) unsaved() bool { return a.create != nil && a.create.dirty() }

// atRisk says what would be lost by quitting now, or nothing. The help can be in front of the page that holds it.
func (a *App) atRisk() string {
	page := a.current
	if p, ok := page.(*helpPage); ok {
		page = p.back
	}
	switch p := page.(type) {
	case *rework:
		if p.dirty() {
			return "What you wrote about the repair is not sent yet."
		}
	case *setup:
		if p.dirty() {
			return "Your changed settings are not saved yet."
		}
	}
	if a.unsaved() {
		return "Your new task is not in line yet."
	}
	return ""
}

func (a *App) find(id int) *engine.Task {
	for i := range a.tasks {
		if a.tasks[i].ID == id {
			return &a.tasks[i]
		}
	}
	return nil
}

// numbers are those of the tasks in the list.
func (a *App) numbers() map[int]bool {
	ids := map[int]bool{}
	for _, t := range a.tasks {
		ids[t.ID] = true
	}
	return ids
}

func (a *App) count(want ...engine.Status) (n int) {
	for i := range a.tasks {
		for _, s := range want {
			if a.tasks[i].Status == s {
				n++
			}
		}
	}
	return n
}

// message is the line above the keys: a question, a warning, an answer, or the next step.
func (a *App) message() note {
	switch {
	case a.leaving:
		return note{warn, a.atRisk() + " Press ctrl+c again to quit and lose what you wrote; any other key goes on."}
	case a.ask != nil:
		return note{warn, a.ask.text}
	case a.doing != "":
		return note{plain, a.spinner() + " " + a.doing + " …"}
	case a.notice.text != "":
		return a.notice
	}
	return a.current.note()
}

func (a *App) spinner() string { return ansi.Strip(a.spin.View()) }

func (a *App) shownKeys() []key.Binding {
	if a.leaving {
		return []key.Binding{bind("ctrl+c", "quit", "ctrl+c")}
	}
	if a.ask != nil {
		return []key.Binding{bind("y", "yes, "+a.ask.yes, "y"), bind("n", "no", "n", "esc")}
	}
	keys := inSight(a.current.keys(), a.w-2)
	if _, open := a.current.(*helpPage); !open && !slices.ContainsFunc(keys, isHelp) {
		keys = append(keys, a.helpKey()) // it can be opened from everywhere; where one only types a word to look for, it is named when there is room
	}
	return keys
}

// The help has two keys. ? is a letter where one types, and there it is ctrl+g: every terminal hands that on, and f1, which works too, is
// the brightness of the display on the keyboard of a laptop.
var (
	helpKey    = bind("?", "help", "?")
	helpTyping = bind("ctrl+g", "help", "ctrl+g", "f1")
)

func isHelp(k key.Binding) bool { return k.Help().Desc == "help" }

// helpKey is the one that opens the help from where the person is.
func (a *App) helpKey() key.Binding {
	if a.current.typing() && !a.choosing() {
		return helpTyping
	}
	return helpKey
}

// choosing: the field in use is a list of choices, where a letter is no text.
func (a *App) choosing() bool {
	p, ok := a.current.(interface{ choosing() bool })
	return ok && p.choosing()
}

// inSight moves the help forward until the line of keys has room for it. It names every other key, so it is the one that stays when the
// window is too narrow for all of them: between 40 and 60 columns the line ended before it.
func inSight(keys []key.Binding, w int) []key.Binding {
	keys = slices.DeleteFunc(slices.Clone(keys), func(k key.Binding) bool { return !k.Enabled() })
	at := slices.IndexFunc(keys, isHelp)
	long := func(n int) (sum int) {
		for _, k := range keys[:n] {
			sum += width(k.Help().Key) + 1 + width(k.Help().Desc) + 2
		}
		return sum - 2
	}
	for ; at > 0 && long(at+1) > w; at-- {
		keys[at-1], keys[at] = keys[at], keys[at-1]
	}
	return keys
}

func bind(show, does string, keys ...string) key.Binding {
	return key.NewBinding(key.WithKeys(keys...), key.WithHelp(show, does))
}

func (a *App) small() bool { return a.w < minWidth || a.h < minHeight }

// roomy tells whether there is space for empty lines between the parts.
func (a *App) roomy() bool { return a.h >= 16 }

// noteLines wraps the message; too many lines would push the page away.
func (a *App) noteLines() []string {
	n := a.message()
	if n.text == "" {
		return nil
	}
	lines := wrap(clean(n.text), a.w-2)
	most := 3
	switch {
	case a.h >= 20:
		most = 5
	case a.h >= 12: // what to press comes at the end, and in 40 columns that is the fourth line
		most = 4
	}
	if len(lines) > most {
		lines = lines[:most]
		lines[most-1] = strings.TrimSuffix(cut(lines[most-1], a.w-3), "…") + " …"
	}
	for i, l := range lines {
		lines[i] = " " + a.theme.tone(n.tone).Render(l)
	}
	return lines
}

// layout gives the page what is left between the head and the foot.
func (a *App) layout() {
	if a.w <= 0 || a.small() {
		return
	}
	rest := a.h - 3 - len(a.noteLines())
	if a.roomy() {
		rest -= 3
	}
	a.current.resize(a.w, max(rest, 1))
}

func (a *App) View() tea.View {
	v := tea.NewView(a.compose())
	v.AltScreen = true
	v.WindowTitle = "untildone"
	return v
}

func (a *App) compose() string {
	if a.w <= 0 || a.h <= 0 {
		return ""
	}
	if a.small() {
		return strings.Join(limit(wrap("Please make this window larger.", a.w), a.w, a.h), "\n")
	}
	head := []string{
		spread(" "+a.theme.accent.Render(a.current.title()), a.theme.dim.Render("untildone "), a.w),
		" " + a.status(a.w-2),
	}
	foot := a.noteLines()
	if a.roomy() {
		head = append(head, "")
		foot = append(append([]string{""}, foot...), "")
	}
	a.help.SetWidth(a.w - 2)
	foot = append(foot, " "+a.help.ShortHelpView(a.shownKeys()))
	body := limit(strings.Split(a.current.view(), "\n"), a.w, a.h-len(head)-len(foot))
	return strings.Join(append(append(head, body...), foot...), "\n")
}

// limit makes exactly h lines, none wider than w.
func limit(lines []string, w, h int) []string {
	out := make([]string, max(h, 0))
	for i := range min(len(lines), len(out)) {
		out[i] = lines[i]
		if width(out[i]) > w { // libraries fill up with spaces and may count joined characters differently
			out[i] = cut(strings.TrimRight(out[i], " "), w)
		}
	}
	return out
}

// status is the line about the queue, the server and the model.
func (a *App) status(w int) string {
	t := a.theme
	if !a.loaded {
		return t.dim.Render(cut("Reading the queue …", w))
	}
	var parts []string
	if age := a.now().Sub(a.reading.ok); age > stale {
		parts = append(parts, t.warn.Render("! Read "+span(age)+" ago"))
	}
	switch {
	case a.running:
		parts = append(parts, t.good.Render("▶ Queue running"))
	case a.doing == startingQueue:
		parts = append(parts, t.good.Render("▶ Queue starting"))
	default:
		parts = append(parts, t.dim.Render("· Queue stopped"))
	}
	switch {
	case !a.known():
		parts = append(parts, t.dim.Render("· Looking for server"))
	case a.server.Up:
		if a.emptyServer() {
			parts = append(parts, t.warn.Render("! Server up, but it has no model"))
		} else if a.serverFails() {
			parts = append(parts, t.warn.Render("! Server has a problem"))
		} else {
			parts = append(parts, t.good.Render("✓ Server up"))
		}
	default:
		parts = append(parts, t.warn.Render("! No server"))
	}
	if m := a.model(); m != "" {
		if a.lacksModel() {
			parts = append(parts, t.warn.Render("! No model "+m))
		} else {
			parts = append(parts, t.dim.Render("Model "+m))
		}
	}
	out := cut(parts[0], w)
	for _, p := range parts[1:] {
		if width(out)+3+width(p) > w {
			break
		}
		out += "   " + p
	}
	return out
}

// model is the one that will do the work: the chosen one, or else the server's first.
func (a *App) model() string {
	if a.settings.Model != "" {
		return oneLine(a.settings.Model)
	}
	if a.known() && a.server.Up && len(a.server.Models) > 0 {
		return a.server.Models[0]
	}
	return ""
}

// serverFails: it says which models it has, and a task that is worked on cannot get an answer from it. "Server up" stood in green above a
// task that said "the model server keeps failing".
func (a *App) serverFails() bool {
	return a.known() && a.server.Up && slices.ContainsFunc(a.tasks, func(t engine.Task) bool {
		return (t.Status == engine.Running || workedOnAlone(&t)) && t.Project.Alive && onServer(t.Project.Now)
	})
}

const serverFails = "The model server answers, but it fails when it is asked to work. untildone waits and tries again by itself; if it goes on, restart the server."

// emptyServer: it is new and has no model at all. Others than Ollama may only not say what they have.
func (a *App) emptyServer() bool {
	return a.known() && a.server.Up && len(a.server.Models) == 0 && (a.settings.Model == "" || strings.Contains(a.settings.URL, ":11434"))
}

func (a *App) lacksModel() bool {
	if a.settings.Model == "" || !a.known() || !a.server.Up || len(a.server.Models) == 0 {
		return false
	}
	for _, m := range a.server.Models {
		if m == a.settings.Model || m == a.settings.Model+":latest" {
			return false
		}
	}
	return true
}

const (
	fromList  = "press o"
	fromOther = "press esc, then o"
)

// noServerYet is for somebody who has never started one; the help opens at that topic then.
const noServerYet = " No server yet? Press ? for how to get one."

const noModel = "The server answers, but it has no model yet. With Ollama: ollama pull qwen3:1.7b"

// how says the keys that lead to the settings from where the person is: o is a key of the list of tasks alone.
func noServer(url string, server engine.Server, how string) string {
	if server.WantsKey {
		return server.Error
	}
	if strings.HasPrefix(server.Error, "Something answers") { // so it is there, and starting it does not help
		return server.Error + " Change the address in Settings (" + how + ")."
	}
	who := "No model server answers"
	if strings.Contains(url, ":11434") {
		who = "Ollama does not answer"
	}
	return who + " at " + oneLine(url) + ". Start it, or change the address in Settings (" + how + ")."
}

const (
	startingQueue  = "Starting the queue"
	queueRuns      = "The queue is running. You may close this screen: the work goes on."
	queueIsStopped = "The queue is stopped. Nothing is lost: started again, it goes on where it was."
)

// offerStart says that something is in line, and asks whether the queue is to start when it is stopped. "Press s to start" was one more key
// to find, and after "it is right" nothing seemed to happen. Whoever says no reads on the page how to start later.
func (a *App) offerStart(said string) {
	_, onTask := a.current.(*taskPage)
	// The answer of the engine can come late, when the person is at something else: over a field the question took the keys that were
	// typed, and a "y" or an "s" of a sentence started the queue. It is asked only where s is the key of the queue.
	if here := (onTask || a.current == screen(a.home)) && !a.current.typing(); a.running || a.missing != "" || !here {
		a.say(good, said)
		return
	}
	a.notice = note{}
	a.ask = &question{text: said + " The queue is stopped. Start it now?", yes: "start", also: "s", do: func() tea.Cmd {
		if a.running { // started from somewhere else while the question stood there: the same key would stop it
			a.say(good, queueRuns)
			return nil
		}
		return a.toggle()
	}}
}

// toggle starts or stops the queue.
func (a *App) toggle() tea.Cmd {
	e, s := a.engine, a.settings
	if a.running {
		return a.act("Stopping the queue; the task saves its work first", func() (string, error) {
			return queueIsStopped, e.StopQueue()
		})
	}
	if a.missing != "" {
		a.say(bad, a.missing)
		return nil
	}
	how := fromOther
	if a.current == screen(a.home) {
		how = fromList
	}
	return a.act(startingQueue, func() (string, error) {
		// what is on the screen can be older than the line: right after "it is right" its task still looked finished
		list, err := e.Tasks()
		if at := slices.IndexFunc(list, engine.Task.Orphan); err == nil && at >= 0 {
			return "", alone(list[at].ID)
		}
		if err == nil && !slices.ContainsFunc(list, func(t engine.Task) bool { return t.Status == engine.Waiting || t.Status == engine.Running }) {
			return nothingWaits, nil
		}
		if s.ServerCmd == "" {
			ctx, stop := context.WithTimeout(context.Background(), probeLimit)
			defer stop()
			if server := e.Probe(ctx, s.URL); !server.Up {
				return "", errors.New(noServer(s.URL, server, how))
			}
		}
		return queueRuns, e.StartQueue()
	})
}

// alone is a task that works on although its queue was killed.
type alone int

func (id alone) Error() string { return fmt.Sprintf("task %d is still being worked on", int(id)) }

const nothingWaits = "Nothing waits in line. Press n to hand in a task."

// sentence makes an error a line for people.
func sentence(err error) string {
	s := strings.TrimSpace(clean(err.Error()))
	if s == "" {
		return "Something went wrong, and there is no message about it."
	}
	if r, n := utf8.DecodeRuneInString(s); !strings.HasPrefix(s, "untildone") && !strings.HasPrefix(s, "http") {
		s = string(unicode.ToUpper(r)) + s[n:]
	}
	last, _ := utf8.DecodeLastRuneInString(s)
	if words := strings.Fields(s); !strings.ContainsRune(".!?…)", last) && !strings.Contains(words[len(words)-1], "/") { // a path or address is copied
		s += "."
	}
	return s
}

// Close ends the draft or the check that the screen waited for, once the screen is gone: nobody will read it, and a draft went on
// asking the model for minutes, beside the queue.
func (a *App) Close() {
	if a.create != nil {
		a.create.cancel()
	}
	ended := make(chan struct{})
	go func() { a.jobs.Wait(); close(ended) }()
	select {
	case <-ended:
	case <-time.After(5 * time.Second): // it was asked to end, and is killed after 3 seconds
	}
}

// Farewell is what stays on the terminal after the screen is closed.
func (a *App) Farewell() string {
	waiting := a.count(engine.Waiting)
	switch {
	case a.running:
		return "The queue goes on working. Look again at any time with: untildone ui"
	case waiting > 0:
		return "The queue is stopped; " + engine.Plural(waiting, "task") + " in line. Open untildone ui and press s to go on."
	}
	return ""
}

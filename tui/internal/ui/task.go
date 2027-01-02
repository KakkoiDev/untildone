package ui

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

const (
	steps = iota
	activity
	talk
	result
)

var tabNames = []string{"Steps", "Activity", "Conversation", "Result"}

type taskPage struct {
	app  *App
	task engine.Task
	gone bool // not in the queue any more
	tab  int
	w, h int

	steps, result pager
	events        feed[engine.Event]
	talk          feed[engine.Exchange]

	report    string
	reporting poll
	painted   int // the width of steps and result

	search    textinput.Model
	searching bool
}

type reportMsg struct {
	created time.Time
	text    string
}

func newTaskPage(a *App, t engine.Task) *taskPage {
	p := &taskPage{app: a, task: t}
	dir := t.Dir
	p.events = feed[engine.Event]{page: p, now: a.now, paint: eventLines, size: eventSize, fetch: func(after int64) ([]engine.Event, int64, error) {
		return a.engine.Events(dir, after)
	}}
	p.talk = feed[engine.Exchange]{page: p, now: a.now, paint: talkLines, size: talkSize, fetch: func(after int64) ([]engine.Exchange, int64, error) {
		return a.engine.Exchanges(dir, after)
	}}
	p.events.pager.live, p.events.pager.follow = true, true
	p.talk.pager.live, p.talk.pager.follow = true, true
	p.search = textinput.New()
	p.search.Prompt = ""
	return p
}

func (p *taskPage) title() string { return fmt.Sprintf("Task %d", p.task.ID) }
func (p *taskPage) typing() bool  { return p.searching }
func (p *taskPage) working() bool { return false }

func (p *taskPage) over() bool {
	return p.task.Status == engine.Finished || p.task.Status == engine.Failed
}

func (p *taskPage) open() tea.Cmd {
	p.sync()
	return p.tick()
}

// sync takes over what the last look at the queue says. Whose record is in the folder is known to the engine: Project is empty
// when it belongs to another task, and then nothing of it is shown here.
func (p *taskPage) sync() {
	t := p.app.find(p.task.ID)
	p.gone = t == nil
	if t == nil || reflect.DeepEqual(*t, p.task) {
		return
	}
	if !t.Project.Created.Equal(p.task.Project.Created) {
		p.events.reset()
		p.talk.reset()
		p.report = ""
	}
	if !t.Project.Ended.Equal(p.task.Project.Ended) || t.Project.Status != p.task.Project.Status { // a rework has written another report, or none
		p.report = ""
	}
	p.task, p.painted = *t, 0
}

func (p *taskPage) tick() tea.Cmd {
	if !p.task.Project.Exists {
		return nil
	}
	switch p.tab {
	case activity:
		return p.events.read()
	case talk:
		return p.talk.read()
	case result:
		if p.over() && p.report == "" && p.reporting.start(false) {
			e, dir, created := p.app.engine, p.task.Dir, p.task.Project.Created
			return to(p, func() tea.Msg { return reportMsg{created, strings.TrimSpace(clean(e.Report(dir)))} })
		}
	}
	return nil
}

func (p *taskPage) pager() *pager {
	return []*pager{&p.steps, &p.events.pager, &p.talk.pager, &p.result}[p.tab]
}

func (p *taskPage) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case snapshotMsg:
		p.sync()
		return nil
	case readMsg[engine.Event], laidMsg[engine.Event], hitsMsg[engine.Event]:
		return p.events.update(msg)
	case readMsg[engine.Exchange], laidMsg[engine.Exchange], hitsMsg[engine.Exchange]:
		return p.talk.update(msg)
	case reportMsg:
		p.reporting.done(p.app.now())
		if msg.created.Equal(p.task.Project.Created) {
			p.report, p.painted = msg.text, 0
		}
		return nil
	case tea.KeyPressMsg:
		return p.key(msg)
	}
	if p.searching {
		var cmd tea.Cmd
		p.search, cmd = p.search.Update(msg)
		return cmd
	}
	return nil
}

func (p *taskPage) find(query string) tea.Cmd {
	if p.tab == activity {
		return p.events.search(query)
	}
	return p.talk.search(query)
}

func (p *taskPage) key(msg tea.KeyPressMsg) tea.Cmd {
	a := p.app
	k := msg.String()
	if p.searching {
		switch k {
		case "enter":
			p.searching = false
			return p.find(strings.TrimSpace(p.search.Value()))
		case "esc":
			p.searching = false
			return nil
		}
		var cmd tea.Cmd
		p.search, cmd = p.search.Update(msg)
		return cmd
	}
	at := p.pager()
	switch k {
	case "esc", "backspace":
		if at.query != "" {
			return p.find("")
		}
		if !p.gone { // a later task can get its number, and would draw the cursor away
			a.home.want = p.task.ID
			a.home.fill()
		}
		return a.goTo(a.home)
	case "tab", "right", "l":
		return p.show((p.tab + 1) % len(tabNames))
	case "shift+tab", "left", "h":
		return p.show((p.tab + len(tabNames) - 1) % len(tabNames))
	case "1", "2", "3", "4":
		return p.show(int(k[0] - '1'))
	case "s":
		return a.toggle()
	case "r":
		return a.rework(p.task)
	case "a":
		return a.accept(p.task)
	case "f":
		return a.goTo(newFiles(a, p))
	case "x", "delete":
		return a.remove(p.task, p)
	case "/":
		if p.tab == activity || p.tab == talk {
			p.searching = true
			p.search.SetValue("")
			return p.search.Focus()
		}
	case "n":
		at.nextHit(1)
	case "N":
		at.nextHit(-1)
	default:
		at.key(msg)
	}
	return nil
}

func (p *taskPage) show(tab int) tea.Cmd {
	p.tab = tab
	return p.tick()
}

// after lays out what came in, or everything again when the window has another width.
func (p *taskPage) after() tea.Cmd {
	switch p.tab {
	case activity:
		return p.events.lay()
	case talk:
		return p.talk.lay()
	}
	return nil
}

func (p *taskPage) resize(w, h int) {
	head := 3
	if h >= 10 {
		head = 4
	}
	p.w, p.h = w, h
	body := max(1, h-head)
	for _, at := range []*pager{&p.steps, &p.events.pager, &p.talk.pager, &p.result} {
		at.resize(w, body)
	}
	if p.painted != w {
		p.painted = w
		p.steps.set(p.stepLines(w))
		p.result.set(p.resultLines(w))
	}
}

func (p *taskPage) view() string {
	t, a := &p.task, p.app
	s := a.state(t)
	room := p.w - 4
	add := func(more string) {
		if width(s.words+more) <= room {
			s.words = strings.TrimSuffix(s.words, ".") + more
		}
	}
	if p.gone {
		add(", no longer in the list")
	}
	if n := atStep(t.Project.Steps); n > 0 && (t.Status == engine.Running || workedOnAlone(t)) {
		add(fmt.Sprintf(", step %d of %d", n, len(t.Project.Steps)))
	}
	if d := howLong(t, a.now()); d != "" && p.over() {
		add(", took " + d)
	} else if d != "" && t.Status != engine.Waiting { // that is the time of an earlier run, not of the wait
		add(", for " + d)
	}
	th := a.theme
	words := cut(s.words, room)
	second := "   " + th.tone(s.tone).Render(words)
	if left := room - width(words) - 3; left >= 12 {
		second += th.dim.Render("   " + shortPath(t.Dir, a.opt.Home, left))
	}
	lines := []string{" " + th.tone(s.tone).Render(s.mark) + " " + th.bold.Render(cut(t.Goal, room)), second, " " + p.tabs()}
	if p.h >= 10 {
		lines = append(lines, "")
	}
	at := p.pager()
	if len(at.lines) == 0 {
		for _, l := range wrap(p.empty(), p.w-2) {
			lines = append(lines, " "+th.dim.Render(l))
		}
	} else {
		lines = append(lines, at.view(th))
	}
	return strings.Join(lines, "\n")
}

func (p *taskPage) tabs() string {
	var out []string
	for i, name := range tabNames {
		if i == p.tab {
			out = append(out, p.app.theme.accent.Render("["+name+"]"))
		} else {
			out = append(out, p.app.theme.dim.Render(name))
		}
	}
	sep := "   "
	if p.w < 60 {
		sep = " "
	}
	if line := strings.Join(out, sep); width(line) <= p.w-1 {
		return line
	}
	return out[p.tab] + p.app.theme.dim.Render(fmt.Sprintf(" %d of %d", p.tab+1, len(tabNames)))
}

// before is what to say while there is no record yet.
func (p *taskPage) before() string {
	if p.task.Status == engine.Running {
		return "The work is just beginning."
	}
	return "Nothing has happened yet: the task waits for its turn."
}

func (p *taskPage) empty() string {
	loaded, err := p.events.loaded, p.events.err
	if p.tab == talk {
		loaded, err = p.talk.loaded, p.talk.err
	}
	switch {
	case p.task.Unread:
		return "Reading …"
	case p.task.Status == engine.Failed && !p.task.Project.Exists:
		return "It could not even begin, so there is no record of it. The reason is at the end of ~/.untildone/queue.log. Often the model is not on the server, or the folder cannot be written. To try again, press r."
	case !p.task.Project.Exists && p.over():
		return "There is no record of this task in its folder. A later task in the same folder moved it to .untildone/previous-…, or somebody removed it."
	case !p.task.Project.Exists:
		return p.before()
	case err != "":
		return "This could not be read: " + err
	case !loaded:
		return "Reading …"
	case p.over() && (p.tab == talk && len(p.talk.items) == 0 || p.tab == activity && len(p.events.items) == 0):
		return "Nothing was written down for this task."
	case p.tab == talk && len(p.talk.items) == 0:
		if p.task.Project.Alive && onServer(p.task.Project.Now) {
			return "The model has not answered yet: the task waits for the model server."
		}
		if p.task.Project.Alive {
			return "The model is being asked. Its first answer appears here."
		}
		return "The model has not been asked anything yet."
	case p.tab == activity && len(p.events.items) == 0:
		return "Nothing has happened yet."
	}
	return "Reading …"
}

func (p *taskPage) note() note {
	at := p.pager()
	switch {
	case p.searching:
		return note{plain, "Search for: " + p.search.Value() + "▏"}
	case p.app.readErr != "":
		return note{bad, "The queue could not be read: " + p.app.readErr}
	case at.query != "" && at.hits != nil && len(at.hits) == 0:
		return note{warn, "“" + at.query + "” is not in here."}
	case at.query != "" && len(at.hits) > 0:
		return note{plain, fmt.Sprintf("“%s”: %d of %d.", at.query, at.hit+1, len(at.hits))}
	case p.tab == activity && p.events.err != "" && len(at.lines) > 0:
		return note{bad, "New lines could not be read: " + p.events.err}
	case p.tab == talk && p.talk.err != "" && len(at.lines) > 0:
		return note{bad, "New lines could not be read: " + p.talk.err}
	case p.task.Status == engine.Waiting && !p.app.running:
		return note{plain, "The queue is stopped. Press s to start."}
	case p.task.Project.Alive && onServer(p.task.Project.Now) && p.app.known() && !p.app.server.Up:
		return note{warn, noServer(p.app.settings.URL, p.app.server, fromOther)}
	case p.task.Project.Alive && onServer(p.task.Project.Now) && p.app.serverFails():
		return note{warn, serverFails}
	case (p.tab == activity || p.tab == talk) && len(at.lines) > at.h:
		if at.follow && p.task.Status == engine.Running {
			return note{dim, "New lines appear by themselves."}
		} else if !at.follow {
			return note{dim, fmt.Sprintf("Line %d of %d. Press G for the newest.", at.top+at.h, len(at.lines))}
		}
	case p.over() && p.tab == steps && p.task.Project.Exists:
		if p.task.Project.Verdict == "UNPROVEN" && onlyCases(p.task.Project.Steps) && canRework(&p.task) {
			return note{plain, "Only a case of the model fails (last step). If the case is right, press r and leave the box empty. If it is wrong, do nothing."}
		}
		if canAccept(&p.task) {
			return note{plain, "Only you can say whether it is right. Look at the files (f), then press a for yes, or r to say what is wrong."}
		}
		return note{dim, "Press 4 for the result, f for the files, r when something is wrong."}
	}
	return note{}
}

func (p *taskPage) keys() []key.Binding {
	if p.searching {
		return []key.Binding{bind("enter", "search", "enter"), bind("esc", "cancel", "esc")}
	}
	at := p.pager()
	back := bind("esc", "back", "esc")
	if at.query != "" {
		return []key.Binding{bind("n", "next", "n"), bind("N", "previous", "N"), bind("esc", "end the search", "esc")}
	}
	// What a newcomer needs comes first: in 80 columns the line ends after six or seven keys, and the help was not among them.
	keys := []key.Binding{bind("tab", "next tab", "tab"), back, bind("f", "files", "f"), bind("?", "help", "?")}
	if len(at.lines) > at.h {
		keys = append(keys, bind("↑↓", "scroll", "up", "down"))
	}
	if p.tab == activity || p.tab == talk {
		keys = append(keys, bind("/", "search", "/"))
	}
	if p.app.running {
		keys = append(keys, bind("s", "stop the queue", "s"))
	} else if p.task.Status == engine.Waiting {
		keys = append(keys, bind("s", "start the queue", "s"))
	}
	if canRework(&p.task) {
		keys = slices.Insert(keys, 1, bind("r", "repair", "r"))
	}
	if canAccept(&p.task) {
		keys = slices.Insert(keys, 1, bind("a", "it is right", "a"))
	}
	return append(keys, bind("x", "remove", "x"), bind("q", "quit", "q"))
}

// painter collects wrapped lines.
type painter struct {
	w   int
	out []line
}

func (b *painter) add(lead string, leadTone tone, text string, k tone) {
	n := width(lead)
	for i, l := range wrap(text, b.w-n-1) {
		if i > 0 {
			lead = strings.Repeat(" ", n)
		}
		b.out = append(b.out, line{lead: lead, leadTone: leadTone, text: l, tone: k, cont: i > 0})
	}
}

func (b *painter) gap() { b.out = append(b.out, line{}) }

func (p *taskPage) stepLines(w int) []line {
	pr := &p.task.Project
	if !pr.Exists {
		if p.over() || p.task.Unread {
			return nil
		}
		b := painter{w: w}
		b.add(" ", plain, p.before(), plain)
		if source := strings.TrimSpace(clean(p.task.Source)); source != "" && source != p.task.Goal {
			b.gap()
			b.add(" ", plain, "What you handed in:", dim)
			b.add("   ", plain, source, plain)
		}
		return b.out
	}
	b := painter{w: min(w, wide)}
	if pr.Verdict != "" && p.over() { // the line above is cut to the window; the whole reason is here
		s := taskState(&p.task)
		b.add(" "+s.mark+" ", s.tone, s.words, s.tone)
		b.gap()
	}
	if _, more, _ := strings.Cut(strings.TrimSpace(clean(pr.Goal)), "\n"); strings.TrimSpace(more) != "" {
		b.add("   ", plain, strings.TrimSpace(more), dim)
		b.gap()
	}
	if len(pr.Steps) == 0 {
		none := "There are no steps yet: the model plans them first."
		if p.over() && !pr.Alive { // the time was up before there was a plan, or the record cannot be read
			none = "No steps are written down for this task."
		}
		b.add("   ", plain, none, plain)
	}
	for i, s := range pr.Steps {
		if i > 0 {
			b.gap()
		}
		st := stepState(s)
		if s.Status == "active" && !pr.Alive && p.task.Status != engine.Running { // also when the queue was stopped
			st = state{"~", warn, "not finished: the work stopped here"}
		}
		textTone := plain
		if s.Status == "active" {
			textTone = bold
		}
		b.add(" "+st.mark+" ", st.tone, fmt.Sprintf("%d. %s", s.ID, strings.TrimSpace(clean(s.Text))), textTone)
		words := st.words
		if s.Attempts > 1 && s.Status != "todo" {
			words += " (" + engine.Plural(s.Attempts, "attempt") + ", " + engine.Plural(s.Turns, "turn") + ")"
		}
		b.add("   ", plain, words, st.tone)
		switch check := oneLine(s.Check); {
		case check == "" && s.Status == "todo":
			b.add("   ", plain, "no check yet: the model will propose one", dim)
		case check == "":
		case s.CheckFrom == "model":
			b.add("   ", plain, "check, written by the model: "+check, dim)
		default:
			b.add("   ", plain, "check: "+check, dim)
		}
		if s.Status == "done" {
			for _, why := range s.Weak {
				b.add("   ", plain, "weak: "+oneLine(clean(why)), warn)
			}
		}
		if out := strings.TrimSpace(clean(s.LastCheck)); out != "" && s.Status != "done" {
			b.add("   ", plain, "what the check said last:", dim)
			last := strings.Split(out, "\n")
			if len(last) > 8 {
				last = append([]string{"…"}, last[len(last)-8:]...)
			}
			for _, l := range last {
				b.add("   │ ", dim, l, plain)
			}
		}
	}
	return b.out
}

func (p *taskPage) resultLines(w int) []line {
	t := &p.task
	b := painter{w: min(w, wide)}
	if p.task.Unread {
		return nil
	}
	if !p.over() {
		b.add(" ", plain, "There is no result yet.", plain)
		b.gap()
		b.add(" ", plain, "Every task ends by itself: each step is done, or given up and reported as such.", dim)
		return b.out
	}
	if !t.Project.Exists {
		return nil
	}
	s := taskState(t)
	b.add(" "+s.mark+" ", s.tone, s.words, s.tone)
	pr := &t.Project
	facts := []string{}
	if d := howLong(t, p.app.now()); d != "" {
		facts = append(facts, "took "+d)
	}
	if pr.Turns > 0 {
		facts = append(facts, engine.Plural(pr.Turns, "turn")+" of the model "+oneLine(pr.Model))
	}
	if pr.Rescues > 0 {
		facts = append(facts, "untildone stepped in "+engine.Plural(pr.Rescues, "time"))
	}
	if len(facts) > 0 {
		b.add("   ", plain, strings.Join(facts, ", "), dim)
	}
	b.gap()
	home := p.app.opt.Home
	record := filepath.Join(t.Dir, ".untildone")
	// What the person can do now comes before where things are: in a window of 24 lines "Is it right?" was the last line, below three paths.
	if canRework(t) {
		if canAccept(t) {
			b.add("   ", plain, "Is it right?", bold)
			b.add("   ", plain, "Look at the files (f), then press a. Until then it stays unproven.", plain)
		}
		b.add("   ", plain, "Something is wrong or missing?", bold)
		b.add("   ", plain, "Press r and say what: the model repairs it.", plain)
	}
	b.add("   ", plain, "Your folder", bold)
	b.add("   ", plain, shortPath(t.Dir, home, 0), plain)
	b.add("   ", plain, "Your files as they were before", bold)
	b.add("   ", plain, shortPath(filepath.Join(record, "original", "files"), home, 0), plain)
	b.add("   ", plain, "Every prompt, answer and action", bold)
	b.add("   ", plain, shortPath(record, home, 0), plain)
	if p.report != "" {
		b.gap()
		b.add("   ", plain, "Report", bold)
		report := p.report
		if strings.Contains(report, "untildone r") { // "take that line out of TASK.md, then: untildone run --dir ..." is the way of the command line
			b.add("   ", plain, forCommandLine, dim)
		}
		if first, rest, _ := strings.Cut(report, "\n"); pr.Verdict != "" && strings.HasPrefix(first, pr.Verdict+": ") {
			report = strings.TrimLeft(rest, "\n") // the verdict stands above already
		}
		for _, l := range strings.Split(report, "\n") {
			// A command is there to be copied: ~ keeps it short, and it leaves its label when both do not fit on one line.
			if home != "" && home != "/" {
				l = strings.ReplaceAll(l, " --dir "+home+"/", " --dir ~/")
				l = strings.ReplaceAll(l, " --dir '"+home+"/", " --dir ~/'") // in quotes a shell would not know what ~ is
			}
			if at := strings.Index(l, "untildone r"); at > 0 && width(l) > b.w-4 {
				b.add("   ", plain, strings.TrimRight(l[:at], " "), plain)
				l = l[at:]
			}
			b.add("   ", plain, l, plain)
		}
	}
	return b.out
}

const forCommandLine = "It is written for the command line. Where it names a command, the keys r and a do the same here."

const lineSize = 100 // of a line on the screen, besides its text

func eventSize(e *engine.Event) int { return 2*len(e.Text) + 100 + lineSize }

func talkSize(x *engine.Exchange) int {
	n := 200
	add := func(s string) { n += 2*len(s) + (strings.Count(s, "\n")+2)*lineSize }
	add(x.Thinking)
	add(x.Reply)
	for _, m := range x.New {
		add(m.Content)
	}
	return n
}

func eventLines(items []engine.Event, before *engine.Event, w int) []line {
	b := painter{w: min(w, wide), out: make([]line, 0, len(items))}
	clock := "15:04:05"
	if w < 60 {
		clock = "15:04"
	}
	day := ""
	if before != nil {
		day = before.Time.Local().Format(time.DateOnly)
	}
	for _, e := range items {
		at := e.Time.Local()
		if d := at.Format(time.DateOnly); d != day && !e.Time.IsZero() {
			if day != "" {
				b.gap()
			}
			day = d
			b.add(" ", plain, at.Format("Monday 2 January"), bold)
		}
		mark, k := " ", plain
		switch {
		case e.Rescue:
			mark, k = "↻", warn
		case e.Bad:
			mark, k = "!", bad
		}
		stamp := at.Format(clock)
		if e.Time.IsZero() {
			stamp = strings.Repeat(" ", len(clock))
		}
		b.add(" "+stamp+" "+mark+" ", dim, oneLine(e.Text), k)
	}
	return b.out
}

func talkLines(items []engine.Exchange, before *engine.Exchange, w int) []line {
	b := painter{w: w}
	for i, x := range items {
		if i > 0 || before != nil {
			b.gap()
		}
		if x.Left != "" {
			b.add(" ", plain, clean(x.Left), dim)
			b.gap()
		}
		if len(x.New) == 1 && x.New[0].Role == "note" { // from the screen itself: nobody asked the model that
			b.add(" ", plain, clean(x.New[0].Content), dim)
			continue
		}
		head := "── " + x.Time.Local().Format("Mon 2 Jan 15:04:05") + " "
		b.out = append(b.out, line{text: " " + head + strings.Repeat("─", max(0, w-2-width(head))), tone: dim})
		for n, m := range x.New {
			who := "To the model"
			switch {
			case m.Role == "system":
				who = "The task and the rules"
			case m.Role == "assistant" && n == len(x.New)-1: // nobody said this to the model: its answer goes on from here
				who = "The answer was begun for the model with"
			case m.Role == "assistant":
				who = "The model had answered before"
			}
			b.add(" ", plain, who, bold)
			b.add("   ", plain, strings.TrimRight(clean(m.Content), "\n"), dim)
		}
		if thought := strings.TrimSpace(clean(x.Thinking)); thought != "" {
			b.add(" ", plain, "The model thinks", bold)
			b.add("   ", plain, thought, dim)
		}
		b.add(" ", plain, "The model answers", accent)
		b.add("   ", plain, or(strings.TrimRight(clean(x.Reply), "\n"), "(nothing)"), plain)
		if x.Cut != "" {
			b.add(" ! ", warn, "The answer was cut off: "+oneLine(x.Cut), warn)
		}
	}
	return b.out
}

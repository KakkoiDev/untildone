package ui

import (
	"fmt"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

// helpPage is a menu of topics; each one is a page of its own.
type helpPage struct {
	app     *App
	back    screen
	at      int // the topic the cursor is on
	reading bool
	pager   pager
	w       int
}

type topic struct {
	name, about string
	text        func(b *painter)
}

const (
	helpStart = iota
	helpTask
	helpResult
	helpRepair
	helpChecks
	helpQueue
	helpServer
	helpKeys
)

var topics = []topic{
	helpStart:  {"First steps", "from a wish to a result", startHelp},
	helpTask:   {"A new task", "three ways to hand one in", taskHelp},
	helpResult: {"What the results mean", "SUCCESS, UNPROVEN, FAILED, and the marks", resultHelp},
	helpRepair: {"When something is wrong", "repair, try again, say that it is right", repairHelp},
	helpChecks: {"Good checks", "how the work is proven", checksHelp},
	helpQueue:  {"The queue", "order, start, stop, leave", queueHelp},
	helpServer: {"Model and server", "what has to run on your machine", serverHelp},
	helpKeys:   {"All keys", "", keysHelp},
}

// newHelp puts the cursor on the topic of the page one comes from.
func newHelp(a *App, back screen) *helpPage {
	p := &helpPage{app: a, back: back}
	switch from := back.(type) {
	case *taskPage:
		p.at = helpResult
	case *rework:
		p.at = helpRepair
	case *create:
		p.at = helpTask
		if from.stage == editing || from.stage == placing {
			p.at = helpChecks
		}
	case *setup:
		p.at = helpServer
	case *home:
		if a.known() && (!a.server.Up || a.emptyServer()) { // nothing can work: that is what somebody asks about now
			p.at = helpServer
		}
	}
	return p
}

func (p *helpPage) title() string {
	if p.reading {
		return "Help  " + topics[p.at].name
	}
	return "Help"
}
func (p *helpPage) open() tea.Cmd { return nil }
func (p *helpPage) tick() tea.Cmd { return nil }
func (p *helpPage) typing() bool  { return false }
func (p *helpPage) working() bool { return false }

func (p *helpPage) show(n int) {
	p.at, p.reading = n, true
	p.lay()
	p.pager.goTo(0)
}

func (p *helpPage) update(msg tea.Msg) tea.Cmd {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return nil
	}
	s := k.String()
	if s == "?" || s == "ctrl+g" || s == "f1" {
		return p.app.goTo(p.back)
	}
	if len(s) == 1 && s[0] >= '1' && int(s[0]-'1') < len(topics) {
		p.show(int(s[0] - '1'))
		return nil
	}
	if p.reading {
		switch s {
		case "esc", "enter", "backspace", "left", "h":
			p.reading = false
			p.lay()
		case "tab", "right", "l":
			p.show((p.at + 1) % len(topics))
		default:
			p.pager.key(k)
		}
		return nil
	}
	switch s {
	case "esc", "backspace", "left", "h":
		return p.app.goTo(p.back)
	case "enter", "right", "l":
		p.show(p.at)
	case "up", "k", "shift+tab":
		p.at = (p.at + len(topics) - 1) % len(topics)
		p.lay()
	case "down", "j", "tab":
		p.at = (p.at + 1) % len(topics)
		p.lay()
	}
	return nil
}

func (p *helpPage) lay() {
	b := &painter{w: min(p.w, wide)}
	if p.reading {
		topics[p.at].text(b)
		for len(b.out) > 0 && b.out[len(b.out)-1].text == "" && b.out[len(b.out)-1].lead == "" {
			b.out = b.out[:len(b.out)-1]
		}
		p.pager.set(b.out)
		return
	}
	first, last := 0, 0
	for i, t := range topics {
		lead, k := fmt.Sprintf("   %d  ", i+1), plain
		if i == p.at {
			lead, k, first = fmt.Sprintf(" ▌ %d  ", i+1), bold, len(b.out)
		}
		text := t.name
		if t.about != "" && p.w >= 70 {
			text = fit(t.name, 26) + t.about
		}
		b.add(lead, accent, text, k)
		if i == p.at {
			last = len(b.out)
		}
	}
	p.pager.set(b.out)
	if first < p.pager.top {
		p.pager.goTo(first)
	} else if last > p.pager.top+p.pager.h {
		p.pager.goTo(last - p.pager.h)
	}
}

func (p *helpPage) resize(w, h int) {
	again := w != p.w || h != p.pager.h
	p.w = w
	p.pager.resize(w, h)
	if again {
		top := p.pager.top
		p.lay()
		if p.reading {
			p.pager.goTo(top)
		}
	}
}

func (p *helpPage) view() string { return p.pager.view(p.app.theme) }

func (p *helpPage) note() note {
	if len(p.pager.lines) > p.pager.h && p.pager.top < p.pager.bottom() {
		return note{dim, "There is more below."}
	}
	return note{}
}

func (p *helpPage) keys() []key.Binding {
	if p.reading {
		return []key.Binding{bind("esc", "all topics", "esc"), bind("tab", "next topic", "tab"), bind("↑↓", "scroll", "up", "down"), bind("?", "close", "?")}
	}
	return []key.Binding{bind("enter", "read", "enter"), bind("↑↓", "choose", "up", "down"), bind("esc", "close", "esc"), bind("q", "quit", "q")}
}

func (b *painter) say(paragraphs ...string) {
	for _, text := range paragraphs {
		b.add(" ", plain, text, plain)
		b.gap()
	}
}

// part is a heading with rows: a key or a mark, and what it means.
func (b *painter) part(name string, rows [][2]string, k ...tone) {
	b.add(" ", plain, name, bold)
	column := 11
	for _, r := range rows { // a longer one is not cut: "python3 x.…" said nothing
		column = max(column, min(width(r[0])+2, 16))
	}
	for i, r := range rows {
		color := accent
		if k != nil {
			color = k[i]
		}
		b.add("   "+fit(r[0], column), color, r[1], plain)
	}
	b.gap()
}

func startHelp(b *painter) {
	b.say("You say what you want. A model on your own machine works on it in small steps, and a command checks every step. It ends by itself and says honestly how it went.")
	b.part("The way", [][2]string{
		{"1. n", "say what you want, and in which folder"},
		{"2. ctrl+s", "look at the steps that the model proposes, and go on"},
		{"3. enter", "put it in line"},
		{"4. s", "start the queue. You can close the screen now: the work goes on"},
		{"5. enter", "later: open the task and read how it went; f shows the files"},
		{"6. a or r", "say that it is right, or what is wrong"},
	})
	b.say("A task can take minutes or a whole night. Small tasks with one clear example work best.")
}

func taskHelp(b *painter) {
	b.say("Press n. Your own words are enough, but an example helps most: “sum.py adds up the second column of sales.csv; for a,1 and b,2 it prints 3”.")
	b.part("Who writes the steps?", [][2]string{
		{"The model", "the quick way. You see them before anything happens"},
		{"Together", "the model asks, you answer and give examples. It takes longer, and the result can be trusted most"},
		{"You", "you write each step, and a command that proves it if you know one. The page says how"},
	})
	b.say("If you have a TASK.md already, type its path where the wish is asked.",
		"Take a folder of its own for each task. The model runs commands there; your files in it are copied to .untildone/original before anything changes them.")
}

func resultHelp(b *painter) {
	b.part("How a task ends", [][2]string{
		{"SUCCESS", "every check passes, and somebody other than the model stands behind them: you, or your example"},
		{"UNPROVEN", "everything was made, and nothing proves that it is right. Look at the files (f), then press a for “it is right”, or r"},
		{"FAILED", "a check does not pass. The best version was kept; the task says what is wrong. Press r to have it repaired"},
		{"no start", "the work did not begin, for example without a server. Press r to try again"},
	}, good, warn, warn, bad)
	b.part("Marks", [][2]string{
		{"✓", "done, and its check passes"},
		{"?", "finished, but not proven: look at it yourself"},
		{"~", "finished, but a check does not pass"},
		{"!", "given up, or it could not run"},
		{"▶", "being worked on"},
		{"·", "waiting"},
		{"↻", "untildone stepped in, so that the work went on"},
	}, good, warn, warn, bad, good, dim, warn)
}

func repairHelp(b *painter) {
	b.part("Press", [][2]string{
		{"r", "repair. Say in your own words what is wrong; the best is an example: “for a,1 and b,2 it prints 12, it must print 3”. Without words, what did not pass is tried again"},
		{"a", "it is right. For a task that is UNPROVEN only because the model wrote its checks: you have looked, and they count as yours. They run once more, and it is a SUCCESS"},
		{"f", "the files that were made"},
		{"2, 3", "what happened, and every word of the model"},
	})
	b.say("The files stay as they are, and the task goes back in line. Press s when the queue is stopped.",
		"Your files as they were before the work are in .untildone/original/files, in the folder of the task.")
}

func checksHelp(b *painter) {
	b.say("A check is a command that succeeds when the step is done. It decides, not the model: a check that lets bad work through gives a bad result.")
	b.part("Good: this goes in, that comes out", [][2]string{
		{"text", "python3 sum.py sales.csv | grep -qx 18"},
		{"a page", "grep -q '<h1>My shop</h1>' index.html"},
	})
	b.part("Weak: passes for almost anything", [][2]string{
		{"test -s", "only says that the file is not empty"},
		{"python3 x.py", "only says that it does not crash"},
	}, warn, warn)
	b.say("If you cannot tell whether a check is good, say so on the last page of a new task. The work is done all the same, and you judge the result afterwards.")
}

func queueHelp(b *painter) {
	b.say("Tasks are worked on one after the other. The list says of each waiting one where it stands: next in line, 2nd, 3rd. You can add and move them while it runs.")
	b.part("In the list", [][2]string{
		{"s", "start or stop. Stopping loses nothing: started again, it goes on where it was"},
		{"K J", "move a waiting task up or down; shift+↑↓ too"},
		{"F L", "make a waiting task the first or the last one"},
		{"x", "remove a task from the list; its folder and files stay"},
		{"/", "show only tasks that contain a word"},
		{"q", "close the screen; the queue goes on"},
	})
}

func serverHelp(b *painter) {
	b.say("The model runs in a server on your machine, for example Ollama or llama.cpp. The line at the top says whether it answers.")
	b.part("You have no server yet?", [][2]string{
		{"1. Ollama", "get it from ollama.com and start it. It is free, and the model stays on your machine"},
		{"2. A model", "in a terminal, once: ollama pull qwen3:1.7b"},
		{"3. Here", "the line at the top says “Server up” a few seconds later. If not, press o and look at the address"},
	})
	b.part("Press o for the settings", [][2]string{
		{"Server", "its address; for Ollama http://127.0.0.1:11434/v1"},
		{"Model", "one that the server has"},
		{"Web", "while you plan with the model, it can look things up. It needs no account, and No switches it off"},
		{"Hours", "after this time without an answer, the next task has its turn"},
		{"Command", "starts the server by itself, and again when it dies. Leave it empty when you start it yourself"},
	})
	b.say("When the server goes away in the middle of the work, untildone waits for it and goes on.")
}

func keysHelp(b *painter) {
	b.part("Everywhere", [][2]string{
		{"↑↓ or j k", "move"},
		{"enter", "open, or the next field"},
		{"esc", "back"},
		{"? or ctrl+g", "help; ctrl+g also while you type, and f1"},
		{"q", "quit; the queue goes on"},
		{"ctrl+c", "quit, also while you type"},
	})
	b.part("Tasks", [][2]string{
		{"n", "new task"},
		{"s", "start or stop the queue"},
		{"r", "repair, or try again"},
		{"a", "the result is right"},
		{"f", "the files of the task"},
		{"x", "remove from the list; the files stay"},
		{"K J", "move up or down; shift+↑↓ too"},
		{"F L", "the first or the last one"},
		{"/", "show only some tasks"},
		{"o", "settings"},
	})
	b.part("A task", [][2]string{
		{"tab, 1-4", "Steps, Activity, Conversation, Result"},
		{"r a f x s", "as in the list"},
		{"/", "search in Activity and Conversation"},
		{"n N", "next and previous find"},
		{"g G", "top, and end (new lines appear by themselves)"},
	})
	b.part("New task, repair, settings", [][2]string{
		{"shift+tab", "the field before"},
		{"ctrl+s", "go on from the steps, or save the settings"},
		{"ctrl+o", "pick a folder"},
		{"ctrl+j", "a new line in a text"},
		{"ctrl+t", "try the address of the server"},
	})
}

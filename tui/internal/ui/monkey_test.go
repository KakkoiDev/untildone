package ui

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

var nasty = []string{
	"", " ", "\n", "日本語のテキスト、全角文字。", "👩‍👩‍👧‍👦 🇯🇵 ✌🏽 é", "\x1b[31mred\x1b[0m \x1b]0;title\x07 \x1b[2J", "\x1b]8;;http://x", "a\tb\rc\x00d\x7f\u0085",
	"\u202eevil\u202c", "\xff\xfe broken", strings.Repeat("long", 200), strings.Repeat("語", 300), strings.Repeat("x\n", 60), "İstanbul ẞ", "%s %d {}", "﷽ ௵",
}

func monkeyWorld(r *rand.Rand, f *engine.Fake) {
	word := func() string { return nasty[r.IntN(len(nasty))] }
	f.Update(func(f *engine.Fake) {
		dirs := []string{engine.FakeWorking, engine.FakeDone, engine.FakePartly, engine.FakeWaiting, "/x/" + word()}
		dir := dirs[r.IntN(len(dirs))]
		switch r.IntN(12) {
		case 0:
			if len(f.TaskList) > 0 {
				at := r.IntN(len(f.TaskList))
				f.TaskList = append(append([]engine.Task{}, f.TaskList[:at]...), f.TaskList[at+1:]...)
			}
		case 1, 2:
			status := []engine.Status{engine.Waiting, engine.Running, engine.Finished, engine.Failed, "strange"}[r.IntN(5)]
			f.TaskList = append(append([]engine.Task{}, f.TaskList...), engine.Task{ID: r.IntN(30), Goal: word(), Source: word(), Dir: dir, Status: status, Result: word()})
		case 3:
			f.Running = !f.Running
		case 4:
			delete(f.Projects, dir)
		case 5:
			p := engine.Project{Exists: true, Goal: word() + "\n" + word(), Status: word(), Model: word(), Now: word(), Turns: r.IntN(9), Created: noon.Add(-time.Duration(r.IntN(1e6)) * time.Second)}
			for i := range r.IntN(12) {
				p.Steps = append(p.Steps, engine.Step{ID: i, Text: word(), Check: word(), CheckFrom: word(), Status: []string{"todo", "active", "done", "settled", "?"}[r.IntN(5)], Empty: r.IntN(2) == 0, LastCheck: word()})
			}
			f.Projects[dir] = p
		case 6:
			for range r.IntN(200) {
				f.EventLog[dir] = append(f.EventLog[dir], engine.Event{Time: noon.Add(time.Duration(r.IntN(1e6)) * time.Second), Text: word(), Rescue: r.IntN(3) == 0, Bad: r.IntN(3) == 0})
			}
		case 7:
			f.EventLog[dir], f.Talk[dir] = f.EventLog[dir][:len(f.EventLog[dir])/2:len(f.EventLog[dir])/2], nil
		case 8:
			for range r.IntN(20) {
				f.Talk[dir] = append(f.Talk[dir], engine.Exchange{New: []engine.Message{{Role: word(), Content: word()}}, Thinking: word(), Reply: word(), Cut: word()})
			}
		case 9:
			f.Reports[dir] = word()
		case 10:
			f.Config = engine.Settings{URL: []string{ollama, "", word()}[r.IntN(3)], Model: word(), Hours: r.Float64()}
		case 11:
			f.Servers[ollama] = engine.Server{Up: r.IntN(2) == 0, Models: []string{word(), word()}, Error: word()}
		}
	})
	methods := []string{"Tasks", "Report", "Events", "Exchanges", "Draft", "Check", "SaveTask", "Add", "Remove", "Move", "StartQueue", "StopQueue", "Save", "Probe", "Version"}
	m := methods[r.IntN(len(methods))]
	switch r.IntN(4) {
	case 0:
		f.SetError(m, errors.New(word()))
	case 1:
		f.SetError(m, nil)
	case 2:
		f.SetDelay(m, time.Duration(r.IntN(15))*time.Millisecond)
	case 3:
		f.SetDelay(m, 0)
	}
}

var monkeyKeys = strings.Fields("enter enter enter esc esc tab tab shift+tab up down down left right pgup pgdown home end backspace delete space ctrl+s ctrl+s ctrl+o ctrl+t ctrl+u ctrl+c " +
	"ctrl+j n n s s o x y / / ? 1 2 2 3 3 4 j k l h g G N J K F L shift+up shift+down q a é 語 ctrl+a ctrl+k ctrl+v ctrl+e ctrl+w ctrl+n ctrl+p ctrl+d ctrl+z")

// TestMonkey presses random keys while the world changes at random. It looks for panics, lines that do not fit, engine calls on the
// event loop, and pages that nobody can leave.
func TestMonkey(t *testing.T) {
	seeds, steps := 12, 1500
	if raceOn {
		seeds, steps = 4, 500
	}
	if n, err := strconv.Atoi(os.Getenv("MONKEY")); err == nil {
		seeds = n
	}
	for seed := range seeds {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			r := rand.New(rand.NewPCG(uint64(seed), 7))
			f := fakeAt()
			s := newSim(t, f, 80, 24)
			var last []string
			defer func() {
				if p := recover(); p != nil {
					t.Errorf("last keys: %v", last)
					panic(p)
				}
			}()
			for range steps {
				var msg tea.Msg
				switch n := r.IntN(100); {
				case n < 70:
					k := monkeyKeys[r.IntN(len(monkeyKeys))]
					last = append(last, k)
					msg = press(k)
				case n < 73:
					msg = tea.PasteMsg{Content: nasty[r.IntN(len(nasty))]}
				case n < 79:
					size := tea.WindowSizeMsg{Width: r.IntN(150), Height: r.IntN(50)}
					last = append(last, fmt.Sprintf("%dx%d", size.Width, size.Height))
					msg = size
				case n < 80:
					msg = tea.WindowSizeMsg{Width: 80, Height: 24}
				case n < 88:
					s.clock.add(time.Duration(r.IntN(5000)) * time.Millisecond)
					s.tick()
				case n < 96:
					monkeyWorld(r, f)
				default:
					s.settle(time.Millisecond)
				}
				last = last[max(0, len(last)-25):]
				s.send(msg)
				for more := true; more && r.IntN(3) > 0; {
					select {
					case m := <-s.msgs:
						s.send(m)
					default:
						more = false
					}
				}
				if s.quit { // start again
					s.quit = false
					s.a.create = nil
					s.a.goTo(s.a.home)
					s.a.layout()
				}
				fits(t, s.a, last)
			}
			for _, m := range []string{"Tasks", "Report", "Events", "Exchanges", "Draft", "Check", "SaveTask", "Add", "Remove", "Move", "StartQueue", "StopQueue", "Save", "Probe", "Version"} {
				f.SetDelay(m, 0)
				f.SetError(m, nil)
			}
			s.send(tea.WindowSizeMsg{Width: 80, Height: 24})
			s.settle(100 * time.Millisecond)
			for range 12 {
				if s.a.ask != nil {
					s.press("y")
				} else if s.a.current != screen(s.a.home) || s.a.home.typing() {
					s.press("esc")
				}
				s.settle(20 * time.Millisecond)
			}
			// Since 3 January 2027 the answer to the last "y" can be one more question ("Start it now?"), and on a busy machine it came
			// after the twelve rounds: the "?" below was the answer to it (seen once, in seed 9). A no to it, and the test is as before.
			if s.settle(100 * time.Millisecond); s.a.ask != nil {
				s.press("n")
			}
			if s.a.current != screen(s.a.home) || s.a.doing != "" {
				t.Fatalf("esc does not lead home; last keys %v; doing %q\n%s", last, s.a.doing, s.a.compose())
			}
			s.press("?")
			if s.a.current.title() != "Help" {
				t.Fatalf("no answer to a key\n%s", s.a.compose())
			}
			t.Log("longest answer:", s.slow)
		})
	}
}

func fits(t *testing.T, a *App, last []string) {
	t.Helper()
	if a.w <= 0 || a.h <= 0 {
		return
	}
	lines := strings.Split(a.compose(), "\n")
	if len(lines) != a.h {
		t.Fatalf("%d lines in a window of %d; last keys %v", len(lines), a.h, last)
	}
	if !a.small() { // compose cuts what is too wide, so look at the page itself
		page := strings.Split(a.current.view(), "\n")
		if !a.current.typing() { // the input fields of the library count joined characters as one
			lines = append(lines, page...)
		}
	}
	for _, l := range lines {
		if width(strings.TrimRight(l, " ")) > a.w {
			t.Fatalf("page %q has a line of %d cells in a window of %d; last keys %v\n%q", a.current.title(), width(l), a.w, last, l)
		}
	}
}

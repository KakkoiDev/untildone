package ui

import (
	"bytes"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/charmbracelet/x/vt"
)

func TestMain(m *testing.M) {
	os.Setenv("TERM", "xterm-256color") // the drawing library picks its control sequences by it, and not every machine that runs tests has one
	os.Unsetenv("COLORTERM")
	time.Local = time.UTC
	os.Exit(m.Run())
}

// noon is the time on every screen in the tests.
var noon = time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)

const ollama = "http://127.0.0.1:11434/v1"

// fakeAt is engine.NewFake with its times moved to noon.
func fakeAt() *engine.Fake {
	f := engine.NewFake()
	by := noon.Sub(time.Now().Truncate(time.Second))
	move := func(t *time.Time) {
		if !t.IsZero() {
			*t = t.Add(by).Round(time.Minute)
		}
	}
	for dir, p := range f.Projects {
		move(&p.Created)
		move(&p.Ended)
		f.Projects[dir] = p
	}
	for _, list := range f.EventLog {
		for i := range list {
			move(&list[i].Time)
		}
	}
	for _, list := range f.Talk {
		for i := range list {
			move(&list[i].Time)
		}
	}
	return f
}

func emptyFake() *engine.Fake {
	f := fakeAt()
	return &engine.Fake{Config: f.Config, Servers: f.Servers, Release: f.Release}
}

// clock can be moved by a test.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// terminal runs the real program and shows its output on an emulated terminal, so a test sees what a person sees.
type terminal struct {
	t     testing.TB
	model *teatest.TestModel
	emu   *vt.SafeEmulator
	bytes int
	clock *clock
}

var options = Options{Home: "/home/ada", Dir: "/home/ada/projects/garden", Calm: true}

func start(t testing.TB, e engine.Engine, w, h int, more ...tea.ProgramOption) *terminal {
	t.Helper()
	c := &clock{t: noon}
	opt := options
	opt.Now = c.now
	x := &terminal{t: t, emu: vt.NewSafeEmulator(w, h), clock: c}
	go io.Copy(io.Discard, x.emu) // its answers to questions of the program
	x.model = teatest.NewTestModel(t, New(e, opt), teatest.WithInitialTermSize(w, h), teatest.WithProgramOptions(more...))
	t.Cleanup(func() { // teatest keeps the program for ever, so it must not hold on to anything big
		x.model.Quit()
		x.model.WaitFinished(t, teatest.WithFinalTimeout(10*time.Second))
		io.Copy(io.Discard, x.model.Output())
		x.emu.Close()
		x.emu = nil
	})
	return x
}

func (x *terminal) pump() (n int) {
	b, _ := io.ReadAll(x.model.Output())
	x.emu.Write(bytes.ReplaceAll(b, []byte("\n"), []byte("\r\n"))) // what a terminal does while it is not in raw mode
	x.bytes += len(b)
	return len(b)
}

func (x *terminal) screen() string {
	x.pump()
	lines := strings.Split(x.emu.String(), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \r")
	}
	return strings.Join(lines, "\n")
}

func (x *terminal) see(want ...string) string {
	x.t.Helper()
	return x.until(strings.Join(want, " + "), func(s string) bool {
		s = strings.Join(strings.Fields(s), " ")
		for _, w := range want {
			if !strings.Contains(s, w) {
				return false
			}
		}
		return true
	})
}

func (x *terminal) gone(text string) string {
	x.t.Helper()
	return x.until("no "+text, func(s string) bool { return !strings.Contains(s, text) })
}

func (x *terminal) until(what string, ok func(string) bool) string {
	x.t.Helper()
	end := time.Now().Add(8 * time.Second)
	for {
		s := x.screen()
		if ok(s) {
			return s
		}
		if time.Now().After(end) {
			x.t.Fatalf("waited for: %s\nthe screen is:\n%s", what, s)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// still waits until nothing is drawn any more.
func (x *terminal) still() string {
	last := time.Now()
	for time.Since(last) < 120*time.Millisecond {
		if x.pump() > 0 {
			last = time.Now()
		}
		time.Sleep(10 * time.Millisecond)
	}
	return x.screen()
}

func (x *terminal) press(keys ...string) *terminal {
	for _, k := range keys {
		x.model.Send(press(k))
	}
	return x
}

func (x *terminal) write(s string) *terminal {
	x.model.Type(s)
	return x
}

func press(name string) tea.KeyPressMsg {
	codes := map[string]rune{"enter": tea.KeyEnter, "esc": tea.KeyEscape, "tab": tea.KeyTab, "up": tea.KeyUp, "down": tea.KeyDown, "left": tea.KeyLeft,
		"right": tea.KeyRight, "pgup": tea.KeyPgUp, "pgdown": tea.KeyPgDown, "home": tea.KeyHome, "end": tea.KeyEnd, "backspace": tea.KeyBackspace, "delete": tea.KeyDelete, "space": tea.KeySpace}
	k := tea.Key{}
	for {
		if rest, ok := strings.CutPrefix(name, "ctrl+"); ok {
			k.Mod |= tea.ModCtrl
			name = rest
		} else if rest, ok := strings.CutPrefix(name, "shift+"); ok {
			k.Mod |= tea.ModShift
			name = rest
		} else {
			break
		}
	}
	if c, ok := codes[name]; ok {
		k.Code = c
		if c == tea.KeySpace {
			k.Text = " "
		}
		return tea.KeyPressMsg(k)
	}
	k.Code = []rune(name)[0]
	if k.Mod == 0 {
		k.Text = name
	}
	return tea.KeyPressMsg(k)
}

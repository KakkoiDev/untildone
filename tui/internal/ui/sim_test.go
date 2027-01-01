package ui

import (
	"context"
	"reflect"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
	"github.com/charmbracelet/x/ansi"
)

// sim runs the App without a terminal: messages are handled one after the other here, commands run beside it.
type sim struct {
	t     testing.TB
	a     *App
	clock *clock
	msgs  chan tea.Msg
	end   chan struct{}
	quit  bool
	slow  time.Duration // the longest time for one message
}

func newSim(t testing.TB, e engine.Engine, w, h int) *sim {
	s := &sim{t: t, clock: &clock{t: noon}, msgs: make(chan tea.Msg, 4096), end: make(chan struct{})}
	opt := options
	opt.Now = s.clock.now
	s.a = New(&guard{e, loop()}, opt)
	t.Cleanup(func() {
		close(s.end)
		if name := onLoop.Swap(""); name != nil && name != "" {
			t.Errorf("%v was called on the event loop", name)
		}
	})
	s.run(s.a.Init())
	s.send(tea.WindowSizeMsg{Width: w, Height: h})
	return s
}

func (s *sim) run(cmd tea.Cmd) {
	if cmd != nil {
		go s.do(cmd)
	}
}

func (s *sim) do(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	msg := cmd()
	if list, ok := msg.(tea.BatchMsg); ok {
		for _, c := range list {
			s.run(c)
		}
		return
	}
	if v := reflect.ValueOf(msg); v.IsValid() && v.Kind() == reflect.Slice && v.Type().Elem() == reflect.TypeFor[tea.Cmd]() { // tea.Sequence
		for i := range v.Len() {
			s.do(v.Index(i).Interface().(tea.Cmd))
		}
		return
	}
	select {
	case s.msgs <- msg:
	case <-s.end:
	}
}

func (s *sim) send(msg tea.Msg) {
	if _, ok := msg.(tea.QuitMsg); ok {
		s.quit = true
		return
	}
	if msg == nil {
		return
	}
	began := time.Now()
	_, cmd := s.a.Update(msg)
	s.a.View()
	s.slow = max(s.slow, time.Since(began))
	s.run(cmd)
}

// settle handles what the commands send until they are silent for a while.
func (s *sim) settle(silence time.Duration) {
	s.t.Helper()
	for end := time.Now().Add(10 * time.Second); ; {
		if time.Now().After(end) {
			s.t.Fatalf("the messages never stop\n%s", s.a.compose())
		}
		select {
		case m := <-s.msgs:
			s.send(m)
		case <-time.After(silence):
			return
		}
	}
}

func (s *sim) until(what string, ok func() bool) {
	s.t.Helper()
	end := time.After(10 * time.Second)
	for !ok() {
		select {
		case m := <-s.msgs:
			s.send(m)
		case <-end:
			s.t.Fatalf("waited for %s\n%s", what, s.a.compose())
		}
	}
}

// tick does what the clock does, without starting a second clock.
func (s *sim) tick() {
	s.run(s.a.poll())
	s.send(struct{}{})
}

func (s *sim) text() string { return strings.Join(strings.Fields(ansi.Strip(s.a.compose())), " ") }

func (s *sim) see(want ...string) {
	s.t.Helper()
	for _, w := range want {
		s.until("“"+w+"”", func() bool { return strings.Contains(s.text(), w) })
	}
}

func (s *sim) not(want ...string) {
	s.t.Helper()
	for _, w := range want {
		if strings.Contains(s.text(), w) {
			s.t.Fatalf("“%s” is on the screen\n%s", w, s.a.compose())
		}
	}
}

func (s *sim) write(text string) {
	for _, r := range text {
		s.send(press(string(r)))
	}
}

func (s *sim) press(keys ...string) {
	for _, k := range keys {
		s.send(press(k))
	}
}

func loop() string {
	b := make([]byte, 64)
	b = b[:runtime.Stack(b, false)]
	return strings.Fields(string(b))[1]
}

var onLoop atomic.Value // the name of an engine method that was called where it holds up the keys

// guard notices engine calls on the event loop.
type guard struct {
	engine.Engine
	loop string
}

func (g *guard) look(name string) {
	if loop() == g.loop {
		onLoop.Store(name)
	}
}

func (g *guard) Tasks() ([]engine.Task, error) { g.look("Tasks"); return g.Engine.Tasks() }
func (g *guard) QueueRunning() bool            { g.look("QueueRunning"); return g.Engine.QueueRunning() }
func (g *guard) Project(d string) (engine.Project, error) {
	g.look("Project")
	return g.Engine.Project(d)
}
func (g *guard) Report(d string) string { g.look("Report"); return g.Engine.Report(d) }
func (g *guard) Events(d string, a int64) ([]engine.Event, int64, error) {
	g.look("Events")
	return g.Engine.Events(d, a)
}
func (g *guard) Exchanges(d string, a int64) ([]engine.Exchange, int64, error) {
	g.look("Exchanges")
	return g.Engine.Exchanges(d, a)
}
func (g *guard) Draft(c context.Context, a, b string) (string, error) {
	g.look("Draft")
	return g.Engine.Draft(c, a, b)
}
func (g *guard) Check(c context.Context, a, b string) ([]engine.CheckResult, error) {
	g.look("Check")
	return g.Engine.Check(c, a, b)
}
func (g *guard) SaveTask(a, b string) (string, error) {
	g.look("SaveTask")
	return g.Engine.SaveTask(a, b)
}
func (g *guard) Rework(id int, said string, step int, check string) error {
	g.look("Rework")
	return g.Engine.Rework(id, said, step, check)
}
func (g *guard) Accept(id int) error                  { g.look("Accept"); return g.Engine.Accept(id) }
func (g *guard) Add(a, b string, f bool) (int, error) { g.look("Add"); return g.Engine.Add(a, b, f) }
func (g *guard) Remove(id int) error                  { g.look("Remove"); return g.Engine.Remove(id) }
func (g *guard) Move(id int, p string) error          { g.look("Move"); return g.Engine.Move(id, p) }
func (g *guard) StartQueue() error                    { g.look("StartQueue"); return g.Engine.StartQueue() }
func (g *guard) StopQueue() error                     { g.look("StopQueue"); return g.Engine.StopQueue() }
func (g *guard) Settings() engine.Settings            { g.look("Settings"); return g.Engine.Settings() }
func (g *guard) Save(s engine.Settings) error         { g.look("Save"); return g.Engine.Save(s) }
func (g *guard) Probe(c context.Context, u string) engine.Server {
	g.look("Probe")
	return g.Engine.Probe(c, u)
}
func (g *guard) Version() (string, error) { g.look("Version"); return g.Engine.Version() }

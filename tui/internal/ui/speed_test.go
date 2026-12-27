package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

// big has 500 tasks, and 100,000 lines each of journal and conversation for the one at work.
func big() *engine.Fake {
	f := fakeAt()
	at := f.Projects[engine.FakeWorking]
	f.TaskList = []engine.Task{{ID: 1, Goal: "Count words", Dir: engine.FakeWorking, Status: engine.Running}}
	for i := 2; i <= 500; i++ {
		dir := fmt.Sprintf("/home/ada/many/%03d", i)
		f.Projects[dir] = at
		f.TaskList = append(f.TaskList, engine.Task{ID: i, Goal: fmt.Sprintf("Task %d 日本語 with a goal of some length", i), Dir: dir, Status: engine.Finished, Result: "done, every check passed"})
	}
	events := make([]engine.Event, 100_000)
	for i := range events {
		events[i] = engine.Event{Time: noon.Add(time.Duration(i) * 100 * time.Millisecond), Text: fmt.Sprintf("write_file part%d.txt 語", i), Rescue: i%50 == 0}
	}
	f.EventLog[engine.FakeWorking] = events
	var talk []engine.Exchange
	for i := range 1000 {
		talk = append(talk, engine.Exchange{Time: noon, Reply: strings.Repeat(fmt.Sprintf("line %d of the answer 日本語\n", i), 100)})
	}
	f.Talk[engine.FakeWorking] = talk
	return f
}

func bigPage(t testing.TB, key string) *sim {
	s := newSim(t, big(), 120, 40)
	s.see("Server up")
	s.press("enter", key)
	s.until("100,000 lines", func() bool { return len(s.a.current.(*taskPage).pager().lines) >= 100_000 })
	s.settle(50 * time.Millisecond)
	return s
}

func benchKeys(b *testing.B, s *sim, keys ...string) {
	var msgs []tea.Msg
	for _, k := range keys {
		msgs = append(msgs, press(k))
	}
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		s.a.Update(msgs[i%len(msgs)])
		s.a.View()
	}
}

func BenchmarkKeyIn500Tasks(b *testing.B) {
	s := newSim(b, big(), 120, 40)
	s.see("Server up")
	benchKeys(b, s, "down", "down", "pgdown", "up")
}

func BenchmarkKeyIn100000Events(b *testing.B) {
	benchKeys(b, bigPage(b, "2"), "up", "pgup", "down", "g", "G")
}

func BenchmarkKeyIn100000LinesOfTalk(b *testing.B) {
	benchKeys(b, bigPage(b, "3"), "up", "pgup", "down", "g", "G")
}

func BenchmarkView100000Lines(b *testing.B) {
	s := bigPage(b, "3")
	for b.Loop() {
		s.a.View()
	}
}

// BenchmarkSnapshot500Tasks is the work once a second.
func BenchmarkSnapshot500Tasks(b *testing.B) {
	f := big()
	s := newSim(b, f, 120, 40)
	s.see("Server up")
	tasks, _ := f.Tasks()
	m := snapshotMsg{tasks: tasks, running: true, settings: s.a.settings}
	for b.Loop() {
		s.a.reading.busy = true
		s.a.Update(m)
		s.a.View()
	}
}

func BenchmarkFirstScreen(b *testing.B) {
	f := fakeAt()
	for b.Loop() {
		a := New(f, options)
		a.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
		a.Update(a.read(false)())
		a.View()
	}
}

// BenchmarkLayout100000Events runs beside the event loop.
func BenchmarkLayout100000Events(b *testing.B) {
	events := big().EventLog[engine.FakeWorking]
	for b.Loop() {
		eventLines(events, nil, 120)
	}
}

func BenchmarkSearch100000Lines(b *testing.B) {
	lines := eventLines(big().EventLog[engine.FakeWorking], nil, 120)
	for b.Loop() {
		find(lines, "part99999")
	}
}

// TestSpeedKeysStayFast is generous, for busy machines: the goal is 50 ms on a slow one. It takes the middle one
// of many, because any single one may be held up by other programs.
func TestSpeedKeysStayFast(t *testing.T) {
	withoutRace(t)
	for name, s := range map[string]*sim{"tasks": newSim(t, big(), 120, 40), "events": bigPage(t, "2"), "talk": bigPage(t, "3")} {
		s.settle(30 * time.Millisecond)
		var took []time.Duration
		for i := range 101 {
			began := time.Now()
			s.a.Update(press([]string{"up", "pgup", "down", "G", "g"}[i%5]))
			s.a.View()
			took = append(took, time.Since(began))
		}
		if m := median(took); m > 25*time.Millisecond {
			t.Errorf("%s: a key takes %v", name, m)
		}
	}
}

func median(d []time.Duration) time.Duration {
	for i := range d {
		for j := i; j > 0 && d[j] < d[j-1]; j-- {
			d[j], d[j-1] = d[j-1], d[j]
		}
	}
	return d[len(d)/2]
}

// TestNothingIsDrawnWhenNothingChanges: polling goes on, the terminal hears nothing.
func TestNothingIsDrawnWhenNothingChanges(t *testing.T) {
	f := fakeAt()
	x := start(t, f, 80, 24)
	x.see("Server up")
	x.still()
	drawn, reads := x.bytes, f.Count("Tasks")
	for end := time.Now().Add(4500 * time.Millisecond); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		x.pump()
	}
	if f.Count("Tasks") == reads {
		t.Fatal("it does not poll")
	}
	if n := x.bytes - drawn; n != 0 {
		t.Fatalf("%d bytes were drawn", n)
	}
}

func TestSpinnerOnlyWhileSomethingGoesOn(t *testing.T) {
	f := fakeAt()
	f.SetDelay("StopQueue", 300*time.Millisecond)
	s := newSim(t, f, 80, 24)
	s.see("Server up")
	if s.a.turns {
		t.Fatal("it turns while nothing is awaited")
	}
	s.press("s")
	if !s.a.turns {
		t.Fatal("it does not turn")
	}
	s.see("Queue stopped")
	s.until("the end of the spinner", func() bool { return !s.a.turns })
}

// TestAPageBehindTheLastOne: the list library slices the items of its page without looking.
func TestAPageBehindTheLastOne(t *testing.T) {
	s := newSim(t, big(), 120, 40)
	s.see("Server up")
	list := &s.a.home.list
	list.Paginator.Page = len(list.VisibleItems())/list.Paginator.PerPage + 3
	s.a.View() // was: panic: slice bounds out of range
	if at := list.Index(); at != len(list.VisibleItems())-1 {
		t.Errorf("the list is at %d of %d", at, len(list.VisibleItems()))
	}
}

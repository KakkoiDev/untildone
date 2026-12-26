package ui

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

// withoutRace is for tests of speed and memory. Their names contain Speed: CI runs those once more without the race detector.
func withoutRace(t *testing.T) {
	if raceOn {
		t.Skip("with the race detector everything is slow and big")
	}
}

func heapMB() float64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return float64(m.HeapAlloc) / (1 << 20)
}

// quiet waits until no read and no layout is under way.
func (s *sim) quiet() {
	s.t.Helper()
	s.until("quiet", func() bool {
		a := s.a
		if a.reading.busy || a.probing.busy || a.version.busy || a.doing != "" {
			return false
		}
		p, ok := a.current.(*taskPage)
		return !ok || !(p.events.reading.busy || p.events.laying || p.talk.reading.busy || p.talk.laying || p.reporting.busy)
	})
}

// growing is an engine at work for hours: it keeps nothing of what it hands out, so the heap is the screen's.
type growing struct {
	*engine.Fake
	clock *clock
	turn  int64
}

func (g *growing) Events(dir string, after int64) ([]engine.Event, int64, error) {
	var out []engine.Event
	for ; after < g.turn*3; after++ {
		out = append(out, engine.Event{Time: g.clock.now(), Text: fmt.Sprintf("The model wrote part%d.txt. The check passes.", after), Raw: strings.Repeat("r", 200)})
	}
	return out, after, nil
}

func (g *growing) Exchanges(dir string, after int64) ([]engine.Exchange, int64, error) {
	var out []engine.Exchange
	for ; after < g.turn; after++ {
		out = append(out, engine.Exchange{Time: g.clock.now(), New: []engine.Message{{Role: "user", Content: strings.Repeat(fmt.Sprintf("line of prompt %d\n", after), 100)}},
			Reply: strings.Repeat(fmt.Sprintf("line of code %d\n", after), 100)})
	}
	return out, after, nil
}

// TestSpeedMemoryAfterANight: 12 hours of polling with a turn every 15 seconds, thousands of resizes and changes of the tab.
func TestSpeedMemoryAfterANight(t *testing.T) {
	withoutRace(t)
	g := &growing{Fake: fakeAt()}
	s := newSim(t, g, 80, 24)
	g.clock = s.clock
	s.see("Server up")
	s.press("enter")
	s.quiet()
	before, routines := heapMB(), runtime.NumGoroutine()
	most := 0.0
	for i := range 12 * 3600 / 15 {
		s.clock.add(15 * time.Second)
		g.turn++
		s.tick()
		s.quiet()
		s.press("tab")
		if i%10 == 0 {
			for k := range 10 {
				s.send(tea.WindowSizeMsg{Width: 40 + (i+k*7)%100, Height: 12 + (i+k)%30})
			}
		}
		s.quiet()
		if i%480 == 479 {
			mb := heapMB()
			most = max(most, mb)
			t.Logf("after %v: heap %.1f MB, %d goroutines", time.Duration(i+1)*15*time.Second, mb, runtime.NumGoroutine())
		}
	}
	if most-before > 40 { // earlier tests in this process leave something too, so only the growth counts
		t.Errorf("the heap grew from %.1f to %.1f MB", before, most)
	}
	if n := runtime.NumGoroutine(); n > routines+20 {
		t.Errorf("%d goroutines, %d at the start: something multiplies", n, routines)
	}
	s.press("3", "g")
	s.see(leftOut[:30])
}

func TestSpeedOldEntriesGoWithoutMovingTheReader(t *testing.T) {
	withoutRace(t)
	g := &growing{Fake: fakeAt()}
	s := newSim(t, g, 80, 24)
	g.clock = s.clock
	s.see("Server up")
	s.press("enter", "3")
	p := s.a.current.(*taskPage)
	for p.talk.sizes < feedLimit*8/10 {
		g.turn += 20
		s.tick()
		s.quiet()
	}
	s.press("pgup", "pgup", "pgup")
	reading := p.talk.pager.view(s.a.theme)
	for p.talk.gone == 0 {
		g.turn += 20
		s.tick()
		s.quiet()
		if now := p.talk.pager.view(s.a.theme); now != reading {
			t.Fatalf("the reader was moved\n%s\n--- was\n%s", now, reading)
		}
	}
	if p.talk.laid != len(p.talk.items) || p.talk.sizes > feedLimit {
		t.Fatal(p.talk.laid, len(p.talk.items), p.talk.sizes)
	}
}

// TestSpeedTerminalsAreFreed looks at the harness itself: the memory of a test that is over must be free for the next one.
func TestSpeedTerminalsAreFreed(t *testing.T) {
	withoutRace(t)
	round := func() {
		for range 20 {
			t.Run("one", func(t *testing.T) { start(t, fakeAt(), 120, 40).see("Server up") })
		}
	}
	round()
	before := heapMB()
	round()
	if grown := heapMB() - before; grown > 25 { // teatest itself keeps the last picture, 0.8 MB
		t.Errorf("20 terminals leave %.1f MB behind", grown)
	}
}

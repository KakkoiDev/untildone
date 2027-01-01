package task

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestThePauseBetweenTwoRunsIsNoWork(t *testing.T) {
	dir := t.TempDir()
	s := &Store{Dir: dir, State: &State{Created: 1000}}
	near := func(want float64) {
		t.Helper()
		if got := s.State.Worked; got < want-0.01 || got > want+0.01 {
			t.Errorf("%v, want %v", got, want)
		}
	}
	s.BeginRun()
	near(0)
	s.State.RunBegan, s.State.Ended = 2000, 2060
	s.BeginRun()
	near(60)
	s.State.RunBegan = 5000 // killed: the end is from the run before
	beat := filepath.Join(dir, "heartbeat.json")
	if err := os.WriteFile(beat, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(beat, time.Unix(5030, 0), time.Unix(5030, 0)); err != nil {
		t.Fatal(err)
	}
	s.BeginRun()
	near(90)
}

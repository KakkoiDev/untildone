package task

import (
	"os"
	"path/filepath"
)

// BeginRun keeps the time of the run before, and begins the one of now. A task that was repaired the next day had "worked" the whole night.
func (s *Store) BeginRun() {
	state := s.State
	began, ended := state.RunBegan, state.Ended
	if began == 0 { // a new task, or a record of an older version
		began = state.Created
	}
	if ended < began { // it was killed: its last sign of life
		if info, err := os.Stat(filepath.Join(s.Dir, "heartbeat.json")); err == nil {
			ended = float64(info.ModTime().UnixMilli()) / 1000
		}
	}
	state.Worked += max(0, ended-began)
	state.RunBegan = Now()
}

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
	// A look at the rules that was interrupted twice is given up, as the worker may die of it. A person who stopped the run twice was told to run it
	// again for that look, and it was never taken again. So each run counts from the beginning. rules_began itself stays until the look goes on: it
	// says that the last worker has left something behind that is still to be taken away.
	state.RulesAnew = state.RulesBegan > 0
}

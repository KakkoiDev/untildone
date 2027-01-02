package workspace

import (
	"strings"
	"testing"
	"time"
)

// A laptop was closed while a check ran. The clock of a command stands still meanwhile, the time of the run does not: hours after its limit the
// check still had all the seconds that were left when it began.
func TestACommandEndsWithTheRunAlsoWhenTheMachineSlept(t *testing.T) {
	s, started := newSpace(t, ""), time.Now()
	s.Left = func() float64 {
		if time.Since(started) > 1500*time.Millisecond { // it wakes up
			return -3600
		}
		return 1000
	}
	if code, text := s.Run("echo begun; sleep 30", 300, false); code != TimedOut || !strings.Contains(text, "[stopped after 2s") && !strings.Contains(text, "[stopped after 1s") || time.Since(started) > 15*time.Second {
		t.Errorf("exit %d after %v: %s", code, time.Since(started), text)
	}
	if code, text := s.Run("sleep 3 && echo whole", 300, false); code != 0 || text != "whole" { // one that begins after the limit has its ten seconds
		t.Errorf("exit %d: %s", code, text)
	}
}

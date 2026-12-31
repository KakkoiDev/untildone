package bench

import (
	"strings"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/proc"
)

// A finished program can multiply or eat the memory on an input that only the hidden check has. In a run it would be ended; here it had five minutes, and it takes the whole machine down in less.
func TestAProgramThatRunsAwayInTheHiddenCheckIsEnded(t *testing.T) {
	defer func(old func() uint64) { proc.Memory = old }(proc.Memory)
	proc.Memory = func() uint64 { return 200_000_000 }
	for command, says := range map[string]string{
		`python3 -c 'import time; x = b"a" * 300_000_000; time.sleep(20)'`:          "half of the memory",
		`(python3 -c 'import time; x = b"a" * 300_000_000; time.sleep(20)' & wait)`: "half of the memory",
	} {
		begin := time.Now()
		c := &Case{Dir: t.TempDir(), Lines: []line{{1, command}}}
		v := c.check(t.TempDir(), 20, nil)
		if took := time.Since(begin); took > 12*time.Second || len(v.failed) != 1 || v.late != 0 || !strings.Contains(v.said, says) {
			t.Errorf("%s: %v, failed %v, late %d, said %q", command, took, v.failed, v.late, v.said)
		}
	}
}

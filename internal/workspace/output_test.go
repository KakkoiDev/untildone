package workspace

import (
	"strings"
	"testing"
	"time"
)

// The output went to a file, and on Linux a program that opens /dev/stderr opens that file again and empties it: what was printed before
// was lost, and NUL bytes stood where it had been.
func TestOpeningStderrAgainLosesNothing(t *testing.T) {
	s := New(t.TempDir(), nil, 20)
	for command, want := range map[string]string{
		"echo a; echo b >/dev/stderr; echo c":                     "a\nb\nc",
		"echo a; echo b >/dev/stdout; echo c":                     "a\nb\nc",
		"echo before; echo x | tee /dev/stderr | cat; echo after": "before\nx\nx\nafter",
	} {
		code, out := s.Run(command, 0, false)
		if code != 0 || strings.Contains(out, "\x00") || out != want && !strings.Contains(command, "tee") {
			t.Errorf("%q: %d %q, want %q", command, code, out, want)
		}
		if strings.Contains(command, "tee") && (!strings.HasPrefix(out, "before\n") || !strings.HasSuffix(out, "\nafter") || strings.Count(out, "x") != 2) {
			t.Errorf("%q: %q", command, out)
		}
	}
}

// What holds the output and cannot be found (its environment is cleared and it left the group) is not waited for.
func TestAnEscapedHolderOfTheOutputIsNotWaitedFor(t *testing.T) {
	s := New(t.TempDir(), nil, 20)
	start := time.Now()
	code, out := s.Run("env -i $(command -v python3) -c 'import os, time; os.setsid(); time.sleep(30)' & sleep 1; echo ok", 0, false)
	if code != 0 || out != "ok" || time.Since(start) > 10*time.Second {
		t.Errorf("%d %q after %s", code, out, time.Since(start))
	}
}

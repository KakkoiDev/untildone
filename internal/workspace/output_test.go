package workspace

import (
	"fmt"
	"path/filepath"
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

// What a command prints was kept in a file in the temporary folder. When that was full, the output was lost without a word, and a right program that
// printed more than once was killed by it.
func TestTheOutputNeedsNoRoomOnTheDisk(t *testing.T) {
	s := newSpace(t, "true")
	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "not there"))
	for command, want := range map[string]string{
		"echo 1; echo 2": "1\n2",
		"printf '%020000d' 1; printf '%020000d' 2": fmt.Sprintf("%020000d%020000d", 1, 2),
		"printf '%030000d' 1; printf '%030000d' 2": fmt.Sprintf("%020000d\n...\n%020000d", 0, 2),
	} {
		if code, output := s.Run(command, 20, false); code != 0 || output != want {
			t.Errorf("%s: %d, %d characters", command, code, len(output))
		}
	}
}

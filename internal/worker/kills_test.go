package worker

import "testing"

// A kill at the end of a check of a server decided its outcome: it passed for a server that answered something else.
func TestAKillAtTheEndIsTakenOff(t *testing.T) {
	const asked = "server & curl -s URL | grep -q hello"
	for _, ending := range []string{"; kill $!", "; kill %1", "; kill -9 $! 2>/dev/null", `; kill "$PID" 2>&1`, "; kill $!; wait $!", "; kill %1 2>/dev/null; wait;", "\nkill $!\n"} {
		if got := ownStatus(asked + ending); got != asked {
			t.Errorf("%q: %q", ending, got)
		}
	}
	// Where the kill does not have the last word, or is what the check is about, nothing is taken off.
	for _, ending := range []string{"; r=$?; kill $!; exit $r", " && kill $!", "; kill $!; test -f log", "; wait $!", "; kill -0 $(cat pid)"} {
		if got := ownStatus(asked + ending); got != asked+ending {
			t.Errorf("%q: %q", ending, got)
		}
	}
}

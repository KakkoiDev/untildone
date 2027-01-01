package workspace

import "testing"

// egrep and fgrep end at the first match as grep does: a right program that went on printing died of the closed pipe, and pipefail made that a
// failed check.
func TestAProgramMayGoOnPrintingAfterTheMatch(t *testing.T) {
	s := newSpace(t, "true")
	for _, search := range []string{"grep -q 6", "egrep -q '^(6|7)$'", "fgrep -q 6", "head -n 1"} {
		program := `python3 -c "import time; print(6, flush=True); time.sleep(0.3); print('end', flush=True)" | `
		if code, output := s.Prove(program+search, 20, false); code != 0 {
			t.Errorf("%s: %d %s", search, code, output)
		}
	}
	for _, search := range []string{"egrep -q '^(8|9)$'", "fgrep -q 9"} {
		if code, _ := s.Prove("echo 6 | "+search, 20, false); code != 1 {
			t.Errorf("%s: %d", search, code)
		}
	}
}

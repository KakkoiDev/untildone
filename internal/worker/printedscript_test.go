package worker

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
)

// Real: a right library was worked on for 32 turns because of a case that only printed its own script.
func TestAScriptThatACaseOnlyPrintsIsRun(t *testing.T) {
	w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
	start := []string{"python3", "library.py"}
	steps := func(words ...any) string {
		return strings.Join(w.caseSteps(py.NewObject("files", []any{}, "commands", []any{words}), start), "\n")
	}
	script := "rm -f case.db\nlib() { python3 library.py case.db \"$@\"; }\nlib add-member anna\nlib add-member anna\n"
	for _, words := range [][]any{{"printf", "%s", script}, {"printf", "'%s\\n'", "'" + script + "'"}, {"echo", script}} {
		if got := steps(words...); got != strings.TrimSpace(script) {
			t.Errorf("%q: %q", words[0], got)
		}
	}
	if got := steps("echo", "set -e\npython3 library.py case.db add-member anna"); got != "true" {
		t.Errorf("a script that cannot be taken apart: %q", got)
	}
	if got := steps("printf", "%s", script, ">", "case.sh"); !strings.Contains(got, "> case.sh") {
		t.Errorf("a file: %q", got)
	}
	if got := steps("echo", "---"); got != "echo ---" {
		t.Errorf("a line between two outputs: %q", got)
	}
	// As it was: the script and the answer were printed, and the program was started beside them.
	real := py.NewObject("files", []any{}, "commands", []any{[]any{"printf", "%s", script}, []any{"printf", "%s", "member 1\nerror: anna is a member already\n"},
		[]any{"rm", "-f", "case.db"}, []any{"python3", "library.py", "lib", "add-member", "anna"}})
	if got := strings.Join(w.caseSteps(real, start), "\n"); got != "rm -f case.db\npython3 library.py lib add-member anna" {
		t.Errorf("the program is started: %q", got)
	}
}

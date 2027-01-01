package worker

import (
	"reflect"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func TestTheCommandOfAPipeThatFailedIsNamed(t *testing.T) {
	for check, want := range map[string]string{
		"bash a.sh | diff - a.out":                            "`bash a.sh` ended with exit code 3",
		"true && bash a.sh | sed 's/|/|/' | cat >b.x":         "`bash a.sh` ended with exit code 3",
		"bash a.sh | grep -q right":                           "`bash a.sh` ended with exit code 3",
		"{ bash a.sh && echo; } | sed '/^$/d' | diff - a.out": "`{ bash a.sh && echo; }` ended with exit code 3",
		"bash a.sh | grep -q wrong":                           "", // the last one failed as well
		"bash a.sh | diff -q - b.out >/dev/null":              "",
		"grep -q wrong a.out":                                 "",
		"bash a.sh >/dev/null":                                "",
	} {
		w, _ := idle(t, []task.Item{{Text: "Make a.sh", Check: check}}, nil)
		putFiles(t, w, map[string]string{"a.sh": "echo right\nexit 3\n", "a.out": "right\n", "b.out": "other\n"})
		step := w.state.Steps[0]
		if w.check(step) {
			t.Fatal("the check passes: " + check)
		}
		if got := strings.Contains(step.LastCheck, "found nothing wrong"); got != (want != "" && !strings.Contains(check, "cat >")) || !strings.Contains(step.LastCheck, want) {
			t.Errorf("%s\n%s", check, step.LastCheck)
		}
		if want != "" && strings.Contains(step.LastCheck, "In words") {
			t.Errorf("%s\n%s", check, step.LastCheck)
		}
	}
}

// The end of a part is found wherever the check ends, and never said of a check whose last command failed.
func TestWhichPartOfAPipeEndedBadly(t *testing.T) {
	for check, want := range map[string]string{
		"sh -c 'exit 3' | cat":           "3",
		"sh -c 'exit 3' | false":         "",
		"true | false":                   "",
		"test -f nope":                   "",
		"trap 'true' EXIT; false | true": "",
		"for x in 1 2; do sh -c 'exit 1' | cat || exit 1; done": "1",
		"for x in 1 2; do sh -c 'exit 3' | cat || exit 1; done": "3",
	} {
		w, _ := idle(t, []task.Item{{Text: "Make a.sh", Check: check}}, nil)
		if step := w.state.Steps[0]; w.check(step) || strings.Contains(step.LastCheck, " ended with exit code ") != (want != "") || !strings.Contains(step.LastCheck, want) {
			t.Errorf("%s, want %q:\n%s", check, want, step.LastCheck)
		}
	}
}

// What a program says of its own end is kept, also when the check has no pipe and is not run once more.
func TestTheEndOfAProgramIsStillToldWithoutAPipe(t *testing.T) {
	for _, check := range []string{"python3 a.py", "python3 a.py | cat"} {
		w, _ := idle(t, []task.Item{{Text: "Make a.py", Check: check}}, nil)
		putFiles(t, w, map[string]string{"a.py": "import sys\nsys.exit(3)\n"})
		step := w.state.Steps[0]
		if w.check(step) || strings.Count(step.LastCheck, "called sys.exit(3)") != 1 {
			t.Errorf("%s\n%s", check, step.LastCheck)
		}
	}
}

func TestThePipesOfACheck(t *testing.T) {
	got := pipes(`a '|' | b "x || y" && { c | d; } | e || f; g $(h | i) | j`)
	want := [][]string{{"a '|'", `b "x || y"`}, {"{ c | d; }", "e"}, {"f"}, {"g $(h | i)", "j"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%q", got)
	}
}

package worker

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// Real: the last words of an attempt named the mistake, and the next attempt knew only the line of the error.
func TestTheNextAttemptIsToldWhatWasSaidLast(t *testing.T) {
	const cause = "The mistake is in a.py: else is a name for the lexer"
	for _, c := range []struct {
		off   string
		think int
		told  bool
	}{{"", -1, true}, {"last-words", -1, false}, {"", 0, false}} {
		t.Setenv("UNTILDONE_WITHOUT", c.off)
		told := false
		s := oneStep("Make a.py print 2", "python3 a.py | grep -qx 2", 2, 2, func(n int, q *asked) answer {
			told = told || strings.Contains(py.Dumps(q.body, false), "your last words in it, which nobody has proven: "+cause)
			return answer{text: `{"thought":"` + cause + `","tool":"run","command":"echo ` + strings.Repeat("x", n+1) + `"}`}
		})
		s.files, s.cfg.Think = map[string]string{"a.py": "print(1)\n"}, c.think
		if got := play(t, s, 2); told != c.told {
			t.Errorf("without %q, thinking %d: told %v\n%s", c.off, c.think, told, strings.Join(got.journal, "\n"))
		}
	}
}

func TestACommandThatEndsAtAQuoteIsNotRun(t *testing.T) {
	for command, want := range map[string]bool{"cd x; grep -n ": true, "python3 -c ": true, "ls": false, "": false, "  ": false, `cat a\ `: false, "ls; ": false, "ls\n ": false, "grep -n 'x' a.py": false} {
		if got := cutAtQuote(command); got != want {
			t.Errorf("%q: %v", command, got)
		}
	}
	t.Setenv("UNTILDONE_WITHOUT", "cut-at-quote")
	if cutAtQuote("grep -n ") {
		t.Error("it cannot be switched off")
	}
}

// Real: mini.py was written again, because "it has to be added to mini.py", and the mistake was in tree.py.
func TestAStepThatTriesAndRepairsAddsNothing(t *testing.T) {
	for text, want := range map[string]bool{
		"Run a.py on all examples, and repair what is not right.": false, "Try a.py and fix what fails": false, "Repair a.py": false,
		"Add the command late to a.py": true, "Add a repair shop to a.py": true, "Make a.py print the word fix": true,
	} {
		w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
		write(under(w.space.Root, "a.py"), "print(1)\n")
		made := &task.Step{ID: 1, Text: "Write a.py.", Check: "python3 a.py | grep -q 1", Status: "done"}
		step := &task.Step{ID: 2, Text: text, Check: "python3 a.py | grep -q 2", Creates: []string{"a.py"}, Status: "active", Saved: 2}
		w.state.Steps = []*task.Step{made, step}
		must(w.space.Save(w.snapshot(step, "")))
		if got := w.notYet(step, "a.py"); got != want {
			t.Errorf("%s: %v", text, got)
		}
	}
}

// Real: an interpreter of 21,000 characters, and room for 19,000. lexer.py, where the mistake could be seen, was left out without a word.
func TestAStepOfAPersonSeesTheWholeProgram(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Write lexer.py, tree.py and mini.py", Check: "true"}, {Text: "Run mini.py on all examples, and repair what is not right", Check: "python3 mini.py"}},
		func(int, *asked) answer { return answer{} })
	s := w.state.Steps
	s[0].Status, s[0].Creates = "done", []string{"lexer.py", "tree.py", "mini.py"}
	files := map[string]string{"lexer.py": strings.Repeat("l", 2500), "tree.py": strings.Repeat("t", 2500), "mini.py": strings.Repeat("m", 2500)}
	for _, name := range []string{"a.txt", "b.txt", "c.txt", "d.txt"} {
		files[name] = strings.Repeat("x", 600)
	}
	putFiles(t, w, files)
	shows := func(said string) (n int) {
		for _, name := range []string{"lexer.py", "tree.py", "mini.py"} {
			if strings.Contains(said, "--- "+name+"\n") {
				n++
			}
		}
		return n
	}
	said := w.brief(s[1], "named")(nil, 18000)
	if shows(said) != 3 || !strings.Contains(said, "there was no room to show them: ") {
		t.Errorf("%d of 3 programs are shown, and what is left out should be named\n%s", shows(said), said)
	}
	t.Setenv("UNTILDONE_WITHOUT", "all-in-sight")
	if said := w.brief(s[1], "named")(nil, 18000); shows(said) != 1 || strings.Contains(said, "no room to show them") {
		t.Errorf("without the rule %d are shown", shows(said))
	}
}

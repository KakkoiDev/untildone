package worker

import (
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

func TestACaseStartsTheProgramAndHasItsFiles(t *testing.T) {
	w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
	write(under(w.space.Root, "there.csv"), "x\n")
	start := []string{"python3", "app.py"}
	none, with := py.NewObject(), py.NewObject("files", []any{py.NewObject("name", "try.sh", "content", "python3 app.py\n")})
	for _, c := range []struct {
		commands string
		found    *py.Object
		want     bool
	}{
		{"python3 app.py a", none, true},
		{"printf '%s' 'x\n' > in.txt; python3 app.py in.txt", none, true},
		{"printf '%s' 'python3 app.py\n' > try.sh; bash try.sh", with, true},
		{"bash -c 'python3 app.py a'", none, true},
		{"cat in.txt | python3 ./app.py", none, true},
		{"printf '%s' 'python3 app.py\n' > try.sh; printf %s 'import sqlite3\nprint(1)\n'", with, false}, // real: it only prints a text
		{"echo 'python3 app.py'", none, false},
		{"cat in.txt", none, false},
	} {
		if got := w.startsIt(c.commands, start, c.found); got != c.want {
			t.Errorf("%q: %v", c.commands, got)
		}
	}
	for _, c := range []struct{ commands, printed, must, want string }{
		{"python3 app.py a.db import bad.csv", "error: cannot open bad.csv", "error: line 2", "bad.csv"}, // real
		{"python3 app.py bad.csv", "error: cannot open bad.csv", "error: no file bad.csv", ""},           // the case is about that
		{"printf '%s' 'x' > bad.csv; python3 app.py bad.csv", "bad.csv: 1 line", "1", ""},
		{"python3 app.py there.csv", "there.csv: 1 line", "1", ""},
		{"printf '%s' 'x\n' > in.csv; python3 app.py in.csv bad.csv", "cannot open bad.csv", "1", "bad.csv"},   // beside a file that is there
		{"printf '%s' 'see; python3 app.py bad.csv\n' > in.csv; python3 app.py in.csv", "no bad.csv", "1", ""}, // in the text of a file
		{"python3 app.py a", "see help.txt", "1", ""},                                                          // the program speaks of a file, the case does not
	} {
		if got := w.neverMade(c.commands, c.printed, c.must); got != c.want {
			t.Errorf("%q: %q", c.commands, got)
		}
	}
	t.Setenv("UNTILDONE_WITHOUT", "case-complete")
	if !w.startsIt("echo 'python3 app.py'", start, none) || w.neverMade("python3 app.py bad.csv", "bad.csv", "1") != "" {
		t.Error("the rule cannot be switched off")
	}
}

// P759, with the texts of a real run and some that must stay doubted.
func TestWhatTheTaskHasAnAnswerForIsNotRuledOut(t *testing.T) {
	line := "When a line has copies that are not a whole number above 0, nothing at all is added and it prints `error: line N`, with the number of the first such line"
	goal := line + ". All questions are in small letters. When there is no such member: `error: no member NAME`. It prints `added N`."
	for _, c := range []struct {
		name, sentence, printed, must string
		want                          bool
	}{
		{"the real one", line, "added 1", "error: line 2", true},
		{"quoted without the marks", "nothing at all is added and it prints error: line N, with the number", "added 1", "error: line 2", true},
		{"after other lines", line, "book 1\nadded 1", "book 1\nerror: line 12", true},
		{"a sentence that only rules out", "All questions are in small letters", "added 1", "error: line 2", false},
		{"the answer of another sentence", line, "added 1", "error: no member Zed", false},
		{"no error is expected", line, "added 1", "added 2", false},
		{"the program says it already", line, "error: line 2\nadded 1", "error: line 2", false},
		{"only a part of the line", line, "added 1", "fatal error: line 2", false},
	} {
		w := &Worker{state: &task.State{Goal: goal}}
		if got := w.hasAnswer(c.sentence, c.printed, c.must); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

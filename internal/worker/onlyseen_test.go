package worker

import (
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// What a check says of the program that a step made: nothing (its own word), or something.
func TestOnlySeen(t *testing.T) {
	for _, one := range []struct {
		check       string
		model, user bool // nobody has tested the program
	}{
		{"python3 -m py_compile app.py", true, true},
		{"test -s app.py", true, true},
		{"[ -f 'app.py' ] && python3 -m py_compile app.py > /dev/null 2>&1", true, true},
		{"node --check app.js && test -s app.js", true, true},
		{"bash -n app.sh && grep -q echo app.sh", true, false},
		{"grep -q 'def subtract(a, b)' calc.py", true, true}, // a look for words in the text of a program: it is none of the person either (words-in-source)
		{`grep -q "a | b && c" calc.py`, true, true},
		{"test -s app.py && python3 app.py", true, false},
		{"python3 app.py in.txt > /dev/null", true, false},
		{"./app.sh", true, false},
		{`python3 -c "import app"`, true, true},
		{`python3 -c "import app; assert app.add(1, 2) == 3"`, false, false},
		{"python3 app.py | grep -q 42", false, false},
		{"python3 app.py > out.txt && grep -q 42 out.txt", false, false},
		{"python3 make.py && grep -q '<h1>' index.html", false, false},
		{`test "$(python3 app.py)" = 42`, false, false},
		{"python3 app.py bad.txt; test $? -eq 1", false, false},
		{"! python3 app.py bad.txt", false, false},
		{"python3 test_app.py", false, false},
		{"bash check.sh app.py", false, false},
		{"python3 -m pytest -q test_app.py", false, false},
		{"python3 -m unittest", false, false},
		{"make test", false, false},
		{"test -s hello.txt", false, false}, // a text: what is in it is for the person
		{"grep -q hello.py README.md", false, false},
		{"diff a.py b.py", false, false},
	} {
		for from, want := range map[string]bool{"model": one.model, "user": one.user} {
			if got := Unproven(&task.Step{Status: "done", Check: one.check, CheckFrom: from}); got != want {
				t.Errorf("%s, from the %s: unproven %v, want %v", one.check, from, got, want)
			}
		}
	}
}

// A part that the person only looks for is proven by the whole, and one of the model when the proof names it.
func TestSeenHereAndProvenElsewhere(t *testing.T) {
	unproven := func(from, whole string) int {
		found, _ := Untested(&task.State{Steps: []*task.Step{
			{ID: 1, Text: "Write part.py", Check: "test -s part.py", CheckFrom: from, Status: "done"},
			{ID: 2, Text: "Write main.py", Check: whole, CheckFrom: "user", Status: "done"}}})
		return len(found)
	}
	for _, one := range []struct {
		from, whole string
		want        int
	}{{"user", "python3 main.py | grep -q 42", 0}, {"user", "test -s main.py", 2}, {"model", "python3 main.py | grep -q 42", 1}, {"model", "python3 -m pytest test_part.py", 0}} {
		if got := unproven(one.from, one.whole); got != one.want {
			t.Errorf("%v: %d unproven", one, got)
		}
	}
}

// As `untildone plan` writes a task when the person has no example: the look for the README is no test of the program before it.
func TestALookForAFileProvesNoPart(t *testing.T) {
	for _, one := range []struct {
		text, check string
		want        int
	}{{"Write README.md", "test -s README.md", 1}, {"Write notes.txt", "true", 1}, {"Write out.txt", "[ -f out.txt ]", 1},
		{"Write README.md", "grep -q part.py README.md", 0}, {"Write out.txt", "python3 part.py > out.txt && grep -q 42 out.txt", 0}} {
		found, _ := Untested(&task.State{Steps: []*task.Step{
			{ID: 1, Text: "Write part.py", Check: "test -s part.py", CheckFrom: "user", Status: "done"},
			{ID: 2, Text: one.text, Check: one.check, CheckFrom: "user", Status: "done"}}})
		if len(found) != one.want || one.want == 1 && found[0].ID != 1 {
			t.Errorf("%s: unproven %v, want %d", one.check, found, one.want)
		}
	}
}

// What a person missed in a finished program is not proven by the check that it had passed before.
func TestAnEarlierProofSaysNothingOfWhatCameLater(t *testing.T) {
	found, _ := Untested(&task.State{Steps: []*task.Step{
		{ID: 1, Text: "Write part.py", Check: "python3 part.py | grep -q 42", CheckFrom: "user", Status: "done"},
		{ID: 2, Text: "part.py must refuse a line with three words", Check: "grep -q error part.py", CheckFrom: "model", Status: "done"}}})
	if len(found) != 1 || found[0].ID != 2 {
		t.Errorf("unproven: %v", found)
	}
}

// wget was not curl: a server that was started and asked with it, with nobody looking at the answer, counted as proof.
func TestAnAnswerThatNobodyLooksAtIsNoProofWithWget(t *testing.T) {
	for _, check := range []string{
		"python3 server.py & sleep 1; wget -qO- http://127.0.0.1:8000/",
		"python3 server.py 8000 & sleep 1 && wget -q -O /dev/null http://127.0.0.1:8000/ > /dev/null 2>&1",
	} {
		if !onlySeen(&task.Step{Check: check, CheckFrom: "model"}) {
			t.Errorf("proof: %s", check)
		}
	}
	if onlySeen(&task.Step{Check: "python3 server.py & sleep 1; wget -qO- http://127.0.0.1:8000/ | grep -q hello", CheckFrom: "model"}) {
		t.Error("an answer that is looked at is a proof")
	}
}

// Real, with a stand-in for the model: "Delete old.txt." after a run, old.txt was deleted, and the run was UNPROVEN with the advice to say what proves it.
func TestThatAFileIsGoneProvesAStepThatOnlyDeletesIt(t *testing.T) {
	for _, one := range []struct {
		text, check, from string
		unproven          bool
	}{
		{"Delete old.txt.", "test ! -e old.txt", "file", false},
		{"Please delete old.txt and notes.txt", "test ! -e old.txt && test ! -e notes.txt", "file", false},
		{"Delete old.txt and notes.txt.", "test ! -e old.txt", "file", true},          // nothing looks whether notes.txt is gone
		{"Delete old.txt and make add.py faster.", "test ! -e old.txt", "file", true}, // it says more than to delete
		{"Delete old.txt.", "test -s old.txt", "file", true},                          // not the look that it is gone
		{"Write old.txt.", "test -s old.txt", "file", true},                           // as ever
		{"Delete old.txt.", "", "none", true},                                         // nothing looked at all
		{"Delete old.txt when the sum is 0.", "test ! -e old.txt", "file", true},      // what a program does
	} {
		if got := Unproven(&task.Step{Status: "done", Text: one.text, Check: one.check, CheckFrom: one.from}); got != one.unproven {
			t.Errorf("%s, with %q: unproven %v, want %v", one.text, one.check, got, one.unproven)
		}
	}
	t.Setenv("UNTILDONE_WITHOUT", "only-gone")
	if !Unproven(&task.Step{Status: "done", Text: "Delete old.txt.", Check: "test ! -e old.txt", CheckFrom: "file"}) {
		t.Error("without the rule it is as before")
	}
}

// As `untildone plan` writes a task when the program is there already and the person has nothing to compare: a word in a remark made any program a
// SUCCESS. A look for words in the text of a program, with nothing run, proves as little as the look whether it is there, whoever typed it.
func TestWordsInTheTextOfAProgramProveNothing(t *testing.T) {
	for check, want := range map[string]bool{
		"grep -qF -- enumerate number.py": true, "grep -q 'def add' calc.py": true, "test -s number.py && grep -qi ENUMERATE ./number.py": true, "egrep -c 'a|b' main.rs": true,
		"python3 -c 'import page' && grep -q page up.py": false, "python3 -m py_compile number.py && grep -q enumerate number.py": false, // not these shapes: as before
		"grep -qF -- number.py README.md": false, "grep -q ok out.txt": false, "grep -q enumerate number.py && python3 number.py n.txt | grep -qx 1": false,
		"python3 number.py n.txt | grep -q 1": false, "! grep -q TODO number.py": false, "grep -q enumerate number.py && grep -q ok out.txt": false,
		"grep -q test_add test_calc.py": false, // a file of tests is no program that a test has to prove
	} {
		step := &task.Step{ID: 1, Text: "Write it", Check: check, CheckFrom: "user", Status: "done"}
		if onlySeen(step) != want || OnlyWords(step) != want {
			t.Errorf("%s: only seen %v, only words %v, want %v", check, onlySeen(step), OnlyWords(step), want)
		}
	}
	step := &task.Step{ID: 1, Text: "Write it", Check: "grep -qF -- enumerate number.py", CheckFrom: "user", Status: "done"}
	if t.Setenv("UNTILDONE_WITHOUT", "words-in-source"); onlySeen(step) {
		t.Error("without the rule the look of the person is their proof")
	}
	if step.CheckFrom = "model"; !onlySeen(step) {
		t.Error("the same look by the model never was a proof")
	}
	t.Setenv("UNTILDONE_WITHOUT", "")
	for name, typed := range map[string]*task.Step{"--step N --check": {OwnCheck: true}, "words and --check": {Added: true}, "the --check of run": {Typed: true}} {
		if typed.Check, typed.CheckFrom, typed.Status = step.Check, "user", "done"; onlySeen(typed) {
			t.Errorf("a check given with %s is known to be typed by somebody, and what they look for is their decision", name)
		}
	}
}

// The verdict does not depend on the order of the steps: a helper that the person only looks for, and that the tested program never loads, is
// not proven by the example of that program. With words.py as `garbage = 1` the run was a SUCCESS; the other way round it was UNPROVEN.
func TestAProgramThatNothingLoadsIsNotProvenByALaterTest(t *testing.T) {
	loads, alone := "import sys\nfrom words import numbered\nprint(numbered(sys.argv[1]))\n", "import sys\nprint(sys.argv[1])\n"
	example := "python3 number.py names.txt | diff - names.out"
	for name, one := range map[string]struct {
		number, helper, later, off string
		unproven                   bool
	}{
		"the program loads it":             {loads, "test -s words.py", example, "", false},
		"the program never loads it":       {alone, "test -s words.py", example, "", true},
		"looked for by its words":          {alone, "grep -qF -- numbered words.py", example, "", true},
		"the later check names it":         {alone, "test -s words.py", "python3 -c 'import words; assert words.numbered' && " + example, "", false},
		"a later look at a text":           {alone, "test -s words.py", "grep -q ann names.txt", "", true},
		"without the rule":                 {alone, "test -s words.py", example, "loaded-later", false},
		"a later look whether it is there": {loads, "test -s words.py", "test -s number.py", "", true},
	} {
		t.Setenv("UNTILDONE_WITHOUT", one.off)
		w, _ := idle(t, []task.Item{{Text: "Write words.py", Check: one.helper}, {Text: "Write number.py", Check: one.later}}, nil)
		putFiles(t, w, map[string]string{"words.py": "def numbered(a):\n    return a\n", "number.py": one.number, "names.txt": "ann\n", "names.out": "ann\n"})
		for _, s := range w.state.Steps {
			s.Status = "done"
		}
		w.notLoaded()
		if found, _ := Untested(w.state); (len(found) > 0) != one.unproven {
			t.Errorf("%s: unproven %v, want %v (unused: %v)", name, len(found) > 0, one.unproven, w.state.Steps[0].Unused)
		}
	}
}

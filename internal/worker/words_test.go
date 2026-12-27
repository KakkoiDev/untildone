package worker

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// Which words will be in a finished file is a guess of the model. Here is what such guesses did in recorded runs, and what a step gets
// in their place.

// onlyWords plans with these files and words, and answers every other question for a check with words, or with a search for one.
func onlyWords(file, do string, words ...any) func(int, *asked) answer {
	return func(_ int, q *asked) answer {
		switch {
		case strings.Contains(q.schema, `"steps"`):
			return answer{text: py.Dumps(py.NewObject("steps", []any{py.NewObject("asked", "it", "file", file, "do", do, "contains", words)}), false)}
		case strings.Contains(q.schema, `"contains"`):
			return answer{text: py.Dumps(py.NewObject("file", file, "contains", words), false)}
		case strings.Contains(q.schema, `"check"`):
			return answer{text: py.Dumps(py.NewObject("file", file, "check", "grep -q "+py.Quote(words[0].(string))+" "+py.Quote(file)), false)}
		case strings.Contains(q.schema, `"answer"`):
			return answer{text: `{"answer":"change"}`}
		}
		return answer{}
	}
}

// TestAGuessedWordIsNoCheck: each of these is the plan of a real run of an 8B model (or a 1.7B one), and a right file fails its words.
func TestAGuessedWordIsNoCheck(t *testing.T) {
	for _, c := range []struct {
		file, do    string
		words       []any
		check, from string // what the step gets now
		before      string // what it got
	}{
		{"stats.txt", "python3 logstats.py > stats.txt", []any{"python3", "logstats.py"}, "test -s stats.txt", "file", "grep -qiF -- python3 stats.txt && grep -qiF -- logstats.py stats.txt"},
		{"total.txt", "Write the sum of the amounts", []any{"total", "sales"}, "test -s total.txt", "file", "grep -qiF -- total total.txt && grep -qiF -- sales total.txt"},
		{"README.md", "Explain the program", []any{"must be written"}, "test -s README.md", "file", "grep -qiF -- 'must be written' README.md"},
		{"my notes.txt", "one line about cats >> my notes.txt", []any{"heading"}, "test -s 'my notes.txt'", "file", "grep -qiF -- heading 'my notes.txt'"},
		{"done.log", "Create an empty file done.log", []any{"empty"}, "test -e done.log", "file", "grep -qiF -- empty done.log"}, // nothing has to be in it
		{"old.txt", "echo '' > old.txt, it must be empty", []any{"empty"}, "test -e old.txt", "file", "grep -qiF -- empty old.txt"},
		// two names in one: a file that is called "a.csv, b.json" is nothing to wait for
		{"a.csv, b.json", "a.csv, b.json hold the same", []any{"id"}, "grep -q id 'a.csv, b.json'", "model", "grep -qiF -- id 'a.csv, b.json'"},
	} {
		for _, off := range []bool{false, true} {
			check, from := c.check, c.from
			t.Setenv("UNTILDONE_WITHOUT", "")
			if off {
				t.Setenv("UNTILDONE_WITHOUT", "honest-words")
				check, from = c.before, "model"
			}
			w, _ := idle(t, nil, onlyWords(c.file, c.do, c.words...))
			w.state.Goal = "Do it"
			w.Plan(true)
			step := w.state.Steps[0]
			if step.Check == "" {
				w.MakeCheck(step)
			}
			if step.Check != check || step.CheckFrom != from {
				t.Errorf("%s, rule off: %v: %q from %q, want %q from %q", c.file, off, step.Check, step.CheckFrom, check, from)
			}
		}
	}
}

// TestAStepWithoutACheckIsNotAskedForWords: the steps of the user, without a plan.
func TestAStepWithoutACheckIsNotAskedForWords(t *testing.T) {
	for _, c := range []struct {
		name, text, file, check, from string
		words                         bool // the rule is off: words again
		questions                     int
	}{
		// a real run: the number was right and "total", "sales" were not in it
		{"a text", "Write total.txt with the sum of the amounts", "total.txt", "test -s total.txt", "file", false, 0},
		{"two texts", "Write a.txt and b.txt", "a.txt", "test -s a.txt && test -s b.txt", "file", false, 0},
		{"tests that cannot run yet", "Write test_two.py", "test_two.py", "test -s test_two.py && python3 -m py_compile test_two.py", "file", false, 0},
		// a change in a file that is there: that a new text is in it says at least that something was done
		{"a change", "Say new in page.txt", "page.txt", "grep -q new page.txt", "model", false, 1},
		{"a text, rule off", "Write total.txt with the sum of the amounts", "total.txt", "test -s total.txt && grep -qiF -- new total.txt", "model", true, 1},
	} {
		if t.Setenv("UNTILDONE_WITHOUT", ""); c.words {
			t.Setenv("UNTILDONE_WITHOUT", "honest-words")
		}
		w, model := idle(t, []task.Item{{Text: c.text}, {Text: "Write two.py"}}, onlyWords(c.file, "", "new"))
		fill(t, w, map[string]string{"page.txt": "old\n"})
		step := w.state.Steps[0]
		w.MakeCheck(step)
		want := c.check
		if c.words {
			want = "grep -qiF -- new total.txt" // it names the file: that it is there is not asked twice
		}
		if step.Check != want || step.CheckFrom != c.from || len(model.requests) != c.questions {
			t.Errorf("%s: %q from %q after %d questions, want %q from %q after %d", c.name, step.Check, step.CheckFrom, len(model.requests), want, c.from, c.questions)
		}
		for _, request := range model.requests {
			if !c.words && strings.Contains(request, "which one or two short words") {
				t.Errorf("%s: asked for words", c.name)
			}
		}
	}
}

// TestARightFileIsLeftAsItIs, a whole run: the counts of a log were right in stats.txt, and the check wanted "access.log" in it. untildone
// asked for "a line that contains access.log", put it in, and the step was done, with a spoiled result.
func TestARightFileIsLeftAsItIs(t *testing.T) {
	const right = "200 5\n404 2"
	for _, off := range []bool{false, true} {
		t.Setenv("UNTILDONE_WITHOUT", "")
		if off {
			t.Setenv("UNTILDONE_WITHOUT", "honest-words")
		}
		plans := onlyWords("stats.txt", "Save what it prints", "access.log")
		writes := turnsAndTexts(func(int) string { return "stats.txt" }, func(int) string { return right })
		s := scene{goal: "Count the codes in access.log and save them in stats.txt", files: map[string]string{"access.log": "x 200\n"}, cfg: settings(), window: 8192}
		s.cfg.MaxAttempts = 2
		s.script = func(n int, q *asked) answer {
			if strings.Contains(q.last, "One line is missing in") {
				return answer{text: "access.log\n```"}
			}
			if a := plans(n, q); a.text != "" {
				return a
			}
			return writes(n, q)
		}
		got := play(t, s, 1)
		spoiled := !strings.Contains(got.files, "== stats.txt\n"+right+"\n==") && !strings.HasSuffix(strings.TrimSpace(got.files), right)
		if spoiled != off || got.status != "done" {
			t.Errorf("rule off: %v, spoiled: %v, %s\n%s\n%s", off, spoiled, got.status, got.files, strings.Join(got.journal, "\n"))
		}
	}
}

// TestOnlyTheUserSaysWhatMustBeInAFile: a text that the check of the user looks for has to be put in. One that the model's check looks
// for is a guess: untildone neither puts it in nor tells the model to.
func TestOnlyTheUserSaysWhatMustBeInAFile(t *testing.T) {
	for _, c := range []struct{ from, off, file string }{
		{"user", "", "page.txt"},
		{"model", "", ""},
		{"model", "honest-words", "page.txt"},
	} {
		t.Setenv("UNTILDONE_WITHOUT", c.off)
		w, model := idle(t, []task.Item{{Text: "Say new in page.txt", Check: "grep -q new page.txt"}}, func(int, *asked) answer { return answer{text: "new\n```"} })
		fill(t, w, map[string]string{"page.txt": "old\nlines\n"})
		step := w.state.Steps[0]
		step.CheckFrom = c.from
		if w.check(step) || step.Aim.File != c.file {
			t.Errorf("%s %s: %+v, want the file %q", c.from, c.off, step.Aim, c.file)
		}
		if !strings.Contains(step.LastCheck, `the file page.txt must contain the text "new"`) { // what the check looks at stays known
			t.Errorf("%s: %s", c.from, step.LastCheck)
		}
		w.version(step, "", "", "page.txt", -4)
		if asked := strings.Contains(strings.Join(model.requests, "\n"), "One line is missing in page.txt"); asked != (c.file != "") {
			t.Errorf("%s %s: a line for the word was asked for: %v", c.from, c.off, asked)
		}
		if ordered := lacks(step, "page.txt") != "" || strings.Contains(w.diagnose(step, 0, 1), "It must be put in"); ordered != (c.file != "") {
			t.Errorf("%s %s: told to put it in: %v", c.from, c.off, ordered)
		}
	}
	// a file that must go is another matter: that the step asks for it was seen before the check was taken
	w, _ := idle(t, []task.Item{{Text: "Delete old.txt", Check: "test ! -e old.txt"}}, nil)
	fill(t, w, map[string]string{"old.txt": "x"})
	step := w.state.Steps[0]
	if step.CheckFrom = "model"; w.check(step) || step.Aim.Gone != "old.txt" {
		t.Errorf("%+v in %s", step.Aim, filepath.Base(w.space.Root))
	}
}

// TestThatAProgramCanBeReadIsNoCheckOfItsContent: an 8B model proposed nothing usable for twins.sh, so `bash -n twins.sh` was all
// that was looked at. That counted as a check of the model, and a script that printed nothing right ended the run with exit code
// 0: "every check passed". It is the harness's own least rule, so nobody has checked the content, and the run says so (exit code 4).
func TestThatAProgramCanBeReadIsNoCheckOfItsContent(t *testing.T) {
	for off, from := range map[string]string{"": "file", "compiles-is-weak": "model"} {
		t.Setenv("UNTILDONE_WITHOUT", off)
		w, _ := idle(t, []task.Item{{Text: "Write twins.sh that finds equal files"}}, func(int, *asked) answer { return answer{text: `{"file":"twins.sh","check":"true"}`} })
		step := w.state.Steps[0]
		w.MakeCheck(step)
		if step.Check != "test -s twins.sh && bash -n twins.sh" || step.CheckFrom != from {
			t.Errorf("without %q: %q from %q, want from %q", off, step.Check, step.CheckFrom, from)
		}
	}
}

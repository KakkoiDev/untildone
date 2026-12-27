package worker

import (
	"os"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// wrongFile is the case that led to the rule: the check looks into prices.in, which is not there, and the model writes columns.py,
// each time a little different. An 8B model was asked for 31 other versions of columns.py and for 11 diagnoses, in a quarter of an hour.
func wrongFile(t *testing.T) (played, map[string]int) {
	t.Helper()
	s := scene{goal: "Line up the columns of a table", cfg: settings(), window: 8192, files: map[string]string{"columns.py": "print('a table')\n"},
		steps: []task.Item{{Text: "Write prices.in: Read the input file from standard input, split each line by commas.", Check: "grep -qiF -- prices.out prices.in"}}}
	s.cfg.MaxAttempts = 2
	body := 0
	s.script = func(_ int, q *asked) answer {
		switch {
		case strings.HasPrefix(q.system, "You find mistakes"):
			return answer{text: "The line that splits the cells in columns.py is wrong."}
		case strings.HasPrefix(q.system, "You edit files one line"):
			return answer{text: "print('another line')\n```"}
		case strings.HasPrefix(q.system, "You are a worker") && !strings.HasSuffix(q.last, "one ``` code block and nothing else."):
			return answer{text: `{"thought":"The program must split the cells.","tool":"write_file","path":"columns.py"}`}
		}
		body++
		return answer{text: "print('table " + strings.Repeat("x", body) + "')\n```"}
	}
	got := play(t, s, 1)
	spent := map[string]int{"requests": len(got.requests)}
	for _, request := range got.requests {
		switch q := read(request); {
		case strings.HasPrefix(q.system, "You find mistakes"):
			spent["diagnoses"]++
		case strings.HasPrefix(q.system, "You edit files one line"):
			spent["lines"]++
		}
	}
	journal := strings.Join(got.journal, "\n")
	spent["versions"] = strings.Count(journal, `"event": "version"`)
	spent["turns"] = strings.Count(journal, `"event": "turn"`)
	return got, spent
}

// TestNoOtherVersionsOfAFileThatTheCheckDoesNotRead: none of them could pass.
func TestNoOtherVersionsOfAFileThatTheCheckDoesNotRead(t *testing.T) {
	got, spent := wrongFile(t)
	t.Logf("spent: %v", spent)
	if spent["versions"] != 0 || spent["lines"] != 0 || spent["diagnoses"] != 0 {
		t.Errorf("spent on a file that the check does not read: %v\n%s", spent, strings.Join(got.journal, "\n"))
	}
	told := strings.Join(got.requests, "\n")
	for _, want := range []string{"The check does not read columns.py", "The check reads prices.in. That file is not there."} {
		if !strings.Contains(told, want) {
			t.Errorf("not told: %s", want)
		}
	}
}

// TestWithoutTheRuleTheRoundsAreBack: the switch gives exactly what was there before, so that the rule can be measured.
func TestWithoutTheRuleTheRoundsAreBack(t *testing.T) {
	_, with := wrongFile(t)
	t.Setenv("UNTILDONE_WITHOUT", "right-file,no-theory") // no-theory came later: without it too, the model is asked what is wrong, as it was then
	got, without := wrongFile(t)
	if without["versions"] == 0 || without["diagnoses"] == 0 || strings.Contains(strings.Join(got.requests, "\n"), "The check does not read") {
		t.Errorf("without the rule: %v", without)
	}
	if with["requests"]*2 > without["requests"] {
		t.Errorf("%d requests with the rule, %d without", with["requests"], without["requests"])
	}
}

// TestAStepWhoseCheckReadsAnotherFileStillEnds, after fewer requests than with the versions: a round that is left out is a try too.
func TestAStepWhoseCheckReadsAnotherFileStillEnds(t *testing.T) {
	s := scene{goal: "x", cfg: settings(), window: 8192, files: map[string]string{},
		steps: []task.Item{{Text: "Write prices.in: Read the input file.", Check: "grep -qiF -- prices.out prices.in"}}}
	s.cfg.Effort, s.cfg.StallTurns = 6, 100
	count := func() int {
		s.script = turnsAndTexts(func(int) string { return "notes.txt" }, func(n int) string { return strings.Repeat("a\n", n) })
		got := play(t, s, 1)
		if !strings.Contains(got.state, `"status": "settled"`) {
			t.Errorf("the step did not end:\n%s", strings.Join(got.journal, "\n"))
		}
		return len(got.requests)
	}
	with := count()
	t.Setenv("UNTILDONE_WITHOUT", "right-file,no-theory") // no-theory came later: without it too, the model is asked what is wrong, as it was then
	if without := count(); with > without {
		t.Errorf("%d requests with the rule, %d without", with, without)
	}
}

func TestWhichChecksOnlyRead(t *testing.T) {
	for check, want := range map[string]string{ // the words, "" when the check does more
		"grep -qiF -- prices.out prices.in":                            "grep -qiF -- prices.out prices.in",
		"grep -q 'a b' x.txt && ! grep -q c y.txt":                     "grep -q a b x.txt ! grep -q c y.txt",
		"test $(grep -c ERROR errors.txt) -eq 3":                       "test grep -c ERROR errors.txt  -eq 3",
		`test -n "$(ls backup)"`:                                       "test -n ls backup ",
		"[ -s a.txt ] || (cat b.txt | wc -l)":                          "[ -s a.txt ] cat b.txt wc -l",
		"diff -wB <(sort a.txt) b.txt":                                 "diff -wB sort a.txt b.txt",
		"grep -q x a.txt 2>/dev/null":                                  "grep -q x a.txt 2 /dev/null",
		"grep -q x a.py && python3 -m py_compile a.py && bash -n b.sh": "grep -q x a.py python3 -m py_compile a.py bash -n b.sh",
		"grep -qiF -- 'find '\"'\"'x' FILES":                           "grep -qiF -- find 'x FILES",
		"python3 show.py | grep -q 4":                                  "", // the program may open anything
		"python3 -m pytest -q test_a.py":                               "",
		"python3 -c 'print(1)'":                                        "",
		"bash -n a.sh; bash a.sh":                                      "",
		"bash -c 'cat a'":                                              "",
		"grep -rq x":                                                   "", // everywhere
		"grep -q x *.txt":                                              "",
		"grep -q x [ab].txt":                                           "",
		"grep -q x a.txt b?":                                           "",
		"f=a.txt; grep -q x $f":                                        "",
		`grep -q "$HOME" a`:                                            "",
		"test -n \"$(find . -name 'a*')\"":                             "",
		"ls | grep -q a":                                               "",
		"cd sub && grep -q x a.txt":                                    "",
		"cat a.txt | xargs cat":                                        "",
		"rgrep x a.txt":                                                "",
		"make test":                                                    "",
		"for f in a b; do test -s $f; done":                            "",
		"grep -q 'x a.txt":                                             "", // a quote is left open
		"grep -q x a.txt )":                                            "",
		"wc -w --files0-from=list.txt":                                 "",
		"grep -q x `cat list`":                                         "",
		"PATH=. grep x a":                                              "",
	} {
		words, only := onlyReads(check)
		if got := strings.Join(words, " "); only != (want != "") || got != want {
			t.Errorf("%s\n got %q %v\nwant %q", check, got, only, want)
		}
	}
}

// TestWhatCannotChangeACheck: a wrong "yes" would take away versions that could have passed, so in every doubt the answer is no.
func TestWhatCannotChangeACheck(t *testing.T) {
	w, _ := idle(t, nil, nil)
	fill(t, w, map[string]string{"columns.py": "x\n", "docs/a.md": "x\n", "docs/deep/b.md": "x\n", "config.json": "{}\n", "tokenize.py": "x\n"})
	must(os.Symlink("docs", under(w.space.Root, "link")))
	must(os.Symlink("columns.py", under(w.space.Root, "same")))
	for _, c := range []struct {
		check, file string
		want        bool
	}{
		{"grep -qiF -- prices.out prices.in", "columns.py", true},
		{"grep -qiF -- prices.out prices.in", "./columns.py", true},
		{"grep -q x columns.py", "columns.py", false},
		{"grep -q x ./columns.py", "columns.py", false},
		{"grep -q columns.py README.md", "columns.py", false}, // only the text that is looked for: no matter
		{"cat same | grep -q x", "columns.py", false},
		{"diff -r docs other", "docs/deep/b.md", false},
		{"diff -r docs other", "columns.py", true},
		{"diff -r link other", "docs/a.md", false},
		{"diff -r . /tmp", "columns.py", false},
		{"test -n \"$(ls backup)\"", "docs/a.md", true},
		{"python3 show.py | grep -q 4", "config.json", false}, // show.py reads it: an 8B model's change of one line in it passed
		{"grep -q x a.md && python3 -m py_compile a.py", "tokenize.py", false},
		{"grep -q x a.md", "not-there.py", false},
		{"", "columns.py", false},
	} {
		step := &task.Step{ID: 1, Text: "Write it", Check: c.check, LastCheck: "exit 1\n"}
		if strings.Contains(c.check, "py_compile") { // a file with the name of a part of Python; the output says so
			step.LastCheck = "exit 1\nTraceback\n  File \"/x/tokenize.py\", line 1"
		}
		if got := w.cannotMatter(step, c.file); got != c.want {
			t.Errorf("%s, %s: %v, want %v", c.check, c.file, got, c.want)
		}
	}
}

// TestAFileThatIsNotThereNeedsNoDiagnosis: the output of the check names it.
func TestAFileThatIsNotThereNeedsNoDiagnosis(t *testing.T) {
	w, _ := idle(t, nil, nil)
	fill(t, w, map[string]string{"a.md": "x\n"})
	for _, c := range [][3]string{
		{"grep -q x prices.in", "exit 2\ngrep: prices.in: No such file or directory", "The check reads prices.in. That file is not there. "},
		{"ls out", "exit 2\nls: cannot access 'out': No such file or directory", "The check reads out. That file is not there. "},
		{"cat p.in q.in | grep -q x", "exit 1\ncat: p.in: No such file or directory\ncat: q.in: No such file or directory", "The check reads p.in, q.in. These files are not there. "},
		{"cat a.md | grep -q x", "exit 1\ncat: a.md: No such file or directory", ""}, // by now it is there
		{"python3 a.py | grep -q x", "exit 1\ncat: b.md: No such file or directory", ""},
		{"grep -q x a.md", "exit 1\nIn words: the file a.md must contain the text x", ""},
	} {
		if got := w.absence(&task.Step{Check: c[0], LastCheck: c[1]}); c[2] == "" && got != "" || !strings.HasPrefix(got, c[2]) {
			t.Errorf("%s: %q", c[0], got)
		}
	}
}

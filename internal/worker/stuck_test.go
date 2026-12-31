package worker

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/actions"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// TestAFailureWithANewNameEachTimeIsTheSameFailure: the message holds the name of a temporary file. An 8B model wrote the same wrong
// program for 16 turns, and no other version was ever drawn, because each message looked new.
func TestAFailureWithANewNameEachTimeIsTheSameFailure(t *testing.T) {
	s := scene{goal: "x", files: map[string]string{}, cfg: settings(), window: 8192, steps: []task.Item{{Text: "Write two.py", Check: "python3 -c 'import two; two.start()'"}}}
	s.cfg.AttemptTurns, s.cfg.MaxAttempts = 2, 1
	wrong, right := "import tempfile\n\ndef start():\n    raise ValueError(tempfile.mktemp())", "def start():\n    pass"
	s.script = turnsAndTexts(func(int) string { return "two.py" }, func(n int) string { // in its turns the same twice; asked afresh, the right one
		if n <= 2 {
			return wrong
		}
		return right
	})
	got := play(t, s, 1)
	if !strings.Contains(got.files, "== two.py\n"+right) || !strings.Contains(got.state, `"status": "done"`) {
		t.Errorf("no other version was drawn\n%s\n%s", got.files, strings.Join(got.journal, "\n"))
	}
}

func TestWhatTwoOutputsHaveInCommon(t *testing.T) {
	for _, c := range [][3]string{
		{"exit 1\nno file /tmp/tmpab.png here", "exit 1\nno file /tmp/tmpxy.png here", "exit 1 no file # here"},
		{"exit 1\nsame", "exit 1\nsame", "exit 1\nsame"},
		{"a\nb\nc d", "c d\na", "a\nc d"}, // another number of words: the lines that are in both
		{"a", "", ""},
	} {
		if got := common(c[0], c[1]); got != c[2] {
			t.Errorf("common(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

// TestLookingAroundEndsWhenAFileIsToBeWritten: after three turns that changed nothing, commands are not offered until a file changes.
func TestLookingAroundEndsWhenAFileIsToBeWritten(t *testing.T) {
	t.Setenv("UNTILDONE_WITHOUT", "straight-to-file") // the model begins with looks, before there is any file
	s := scene{goal: "x", cfg: settings(), window: 8192, steps: []task.Item{{Text: "Write one.txt", Check: "false"}}}
	s.cfg.AttemptTurns, s.cfg.MaxAttempts, s.cfg.Versions = 5, 1, 0
	calls := []string{"", "echo 1", "echo 2", "echo 3", "one.txt", "echo 5"}
	s.script = turnsAndTexts(func(n int) string { return calls[min(n, len(calls)-1)] }, func(int) string { return "text" })
	var offered []bool
	for _, request := range play(t, s, 1).requests {
		q := read(request)
		if !strings.HasPrefix(q.system, "You are a worker") {
			continue
		}
		run := false
		for _, one := range q.body.Get("response_format").(*py.Object).Get("json_schema").(*py.Object).Get("schema").(*py.Object).Get("anyOf").([]any) {
			run = run || one.(*py.Object).Get("properties").(*py.Object).Get("tool").(*py.Object).String("const") == "run"
		}
		offered = append(offered, run)
	}
	if want := []bool{true, true, true, false, true}; len(offered) != len(want) || offered[3] != want[3] || !offered[0] || !offered[4] {
		t.Errorf("run offered: %v, want %v", offered, want)
	}
}

// ---- a step that stayed stuck, replayed: a program that hands an empty file to a tool, by a model that never sees why ----

const stuckReader = "import subprocess\nimport tempfile\nimport os\n\ndef read(text):\n    with tempfile.NamedTemporaryFile(suffix='.txt', delete=False) as tmp:\n        temp_path = tmp.name\n" +
	"    try:\n        result = subprocess.run(\n            ['sh', 'tool.sh', temp_path],\n            capture_output=True,\n            text=True,\n            check=True\n        )\n        return result.stdout\n    finally:\n        os.unlink(temp_path)\n"

// stuckModel writes the same program whenever it is asked for the file, looks for the tool with a new command each time, and blames a flag.
func stuckModel() func(int, *asked) answer {
	looks := 0
	return func(_ int, q *asked) answer {
		switch {
		case strings.HasPrefix(q.system, "You find mistakes"):
			return answer{text: "The line `['sh', 'tool.sh', temp_path]` is missing the required `--oem` flag."}
		case strings.HasPrefix(q.system, "You edit files one line"):
			return answer{text: "            ['sh', 'tool.sh', temp_path],\n```"}
		case strings.HasPrefix(q.system, "You write one file"), strings.HasSuffix(q.last, "one ``` code block and nothing else."):
			return answer{text: stuckReader + "```"}
		}
		if !strings.Contains(q.schema, `"run"`) || strings.Contains(q.last, "YOUR STEP NOW") && !strings.Contains(q.last, "DONE SO FAR") || strings.Contains(q.last, "Now act on that") {
			return answer{text: `{"thought":"The tool is not found, I fix the path.","tool":"write_file","path":"reader.py"}`}
		}
		looks++
		return answer{text: fmt.Sprintf(`{"thought":"Is the tool there?","tool":"run","command":"which sh; echo look %d"}`, looks)}
	}
}

func stuckScene() scene {
	s := scene{goal: "A program that reads text with a tool", cfg: settings(), window: 8192, files: map[string]string{
		"tool.sh":  "#!/bin/sh\n[ -s \"$1\" ] || { echo \"tool: cannot read $1: the file is empty\" >&2; exit 1; }\ncat \"$1\"\n",
		"want.txt": "hello\n",
	}, steps: []task.Item{{Text: "Write reader.py with a function `read(text)`. It saves the text in a temporary file, runs `sh tool.sh FILE` with subprocess and returns the output.",
		Check: `python3 -c "import reader; print(reader.read('hello'))" | diff -wB - want.txt`}}}
	s.script = stuckModel()
	s.cfg.MaxAttempts = 4
	return s
}

// TestWhatAStuckModelIsTold, in each of the places where it was told too little.
func TestWhatAStuckModelIsTold(t *testing.T) {
	got := play(t, stuckScene(), 1)
	writers, withThought, differ, unchanged, withVerdict, said, workers, mayWrite, kept := 0, 0, 0, 0, 0, 0, 0, 0, ""
	for _, request := range got.requests {
		q := read(request)
		whole := ""
		for _, one := range q.body.Get("messages").([]any) {
			whole += one.(*py.Object).String("content") + "\n"
		}
		if strings.HasPrefix(q.system, "You write one file") {
			writers++
			if strings.Contains(whole, "THE CHANGE TO MAKE: The tool is not found, I fix the path.") {
				withThought++
			}
			if strings.Contains(whole, "your answer must differ from it") {
				differ++
			}
		}
		if strings.HasPrefix(q.last, "RESULT: wrote") && strings.Contains(q.last, "NOTHING CHANGED") {
			unchanged++
			if strings.Contains(q.last, "FAILS the check") && strings.Contains(q.last, "CHECK STILL FAILS") {
				withVerdict++
			}
		}
		if strings.Contains(whole, "A command that the program started failed: sh tool.sh") && strings.Contains(whole, "the file is empty") {
			said++
		}
		if strings.HasPrefix(q.system, "You are a worker") {
			if workers++; strings.Contains(q.schema, `"write_file"`) {
				mayWrite++
			}
			if at := strings.Index(whole, "EARLIER ATTEMPTS THAT DID NOT WORK"); at >= 0 {
				kept = py.Head(whole[at:], 900)
			}
		}
	}
	if withThought == 0 || differ < withThought { // a version drawn by the harness has no thought, and one from an empty page nothing to differ from
		t.Errorf("of %d prompts for the file, %d hold the change that was decided and %d say that it must differ", writers, withThought, differ)
	}
	if withVerdict != unchanged {
		t.Errorf("%d of %d writes that changed nothing were told that the check fails", withVerdict, unchanged)
	}
	if said == 0 {
		t.Errorf("what the tool said is in no prompt")
	}
	if mayWrite*10 < workers*8 { // not in the turns after the same write was refused
		t.Errorf("in %d of %d turns a file could be written, though the step is to write a program", mayWrite, workers)
	}
	if !strings.Contains(kept, "Error") || strings.Contains(kept, "> hello") {
		t.Errorf("what the next attempt is told of the last one:\n%s", kept)
	}
	if versions := strings.Count(strings.Join(got.journal, "\n"), `"event": "version"`); versions == 0 {
		t.Errorf("no other version was drawn\n%s", strings.Join(got.journal, "\n"))
	}
}

// TestACheckThatPassesEverySecondTime has passed when it passed, also when that was the second look at a failure.
func TestACheckThatPassesEverySecondTime(t *testing.T) {
	s := scene{goal: "x", cfg: settings(), window: 8192, files: map[string]string{},
		steps: []task.Item{{Text: "Write out.txt", Check: "n=$(cat .untildone/n 2>/dev/null || echo 0); echo $((n+1)) > .untildone/n; echo try $RANDOM$RANDOM; test $((n%2)) = 1"}}}
	s.cfg.MaxAttempts = 1
	s.script = turnsAndTexts(func(n int) string { return "out.txt" }, func(n int) string { return fmt.Sprintf("text %d", n) })
	got := play(t, s, 1)
	// (at the end it fails again, as such a check does; what is tried here is that the pass was seen)
	if journal := strings.Join(got.journal, "\n"); !strings.Contains(journal, `"event": "step_done", "step": 1, "how": "check", "attempts": 1, "turns": 1`) {
		t.Errorf("%s", journal)
	}
}

// TestACommandAfterThreeLooks is still run when the step is not to write a file; a fourth look is not.
func TestACommandAfterThreeLooks(t *testing.T) {
	for _, last := range []string{"chmod +x tool.sh", "ls -l tool.sh"} {
		s := scene{goal: "x", cfg: settings(), window: 8192, files: map[string]string{"tool.sh": "#!/bin/sh\necho hi\n"},
			steps: []task.Item{{Text: "Make tool.sh executable", Check: "test -x tool.sh"}}}
		s.cfg.MaxAttempts, s.cfg.AttemptTurns, s.cfg.StallTurns = 1, 5, 20
		n := 0
		s.script = func(_ int, q *asked) answer {
			if !strings.HasPrefix(q.system, "You are a worker") {
				return answer{text: "The file tool.sh is not executable."}
			}
			n++
			return answer{text: fmt.Sprintf(`{"thought":"look","tool":"run","command":"%s"}`, []string{"ls -l", "cat tool.sh", "ls -la .", last}[min(n-1, 3)])}
		}
		got := play(t, s, 1)
		journal := strings.Join(got.journal, "\n")
		if done := strings.Contains(got.state, `"status": "done"`); done != (last == "chmod +x tool.sh") {
			t.Errorf("%s: done %v\n%s", last, done, journal)
		}
		if refused := strings.Contains(strings.Join(got.requests, "\n"), "you have looked enough, and looking changes nothing"); refused != (last == "ls -l tool.sh") {
			t.Errorf("%s: refused %v\n%s", last, refused, journal)
		}
	}
}

func TestWhatOnlyLooks(t *testing.T) {
	for command, want := range map[string]bool{
		"ls -la": true, "which tesseract || echo 'not found'": true, "find /usr -name x 2>/dev/null | head -5": true, "blood guide 2>&1 | head": true, "blood guide > g.txt": false, "blood guide std; blood run a.blood": false, "ls 2>errors.txt": false,
		"blood map --sig std/sys.blood 2>&1 | head -9": true, "make 2>/dev/null": false, "find /usr -name x | head -5 && ls": true,
		"cat a.txt | grep b": true, "pip list": true, "python3 --version": true, "ls | xargs rm": true, // what it pipes into is not looked at: it had three turns
		"chmod +x tool.sh": false, "echo hi > a.txt": false, "python3 app.py": false, "ls && make": false, "pip install x": false, "cat $(which x)": false, "": true,
	} {
		if got := looksOnly(actions.New("run", "", "command", command)); got != want {
			t.Errorf("%q: %v, want %v", command, got, want)
		}
	}
	if !looksOnly(actions.New("read_file", "", "path", "a")) || looksOnly(actions.New("write_file", "", "path", "a")) {
		t.Error("read_file looks, write_file does not")
	}
}

// TestWhereTheAnswerWent: the program writes its answer to a file and prints nothing.
func TestWhereTheAnswerWent(t *testing.T) {
	s := scene{goal: "x", cfg: settings(), window: 8192, files: map[string]string{"want.txt": "hello\n"},
		steps: []task.Item{{Text: "Write say.py that prints hello", Check: "python3 say.py | diff -wB - want.txt"}}}
	s.cfg.MaxAttempts, s.cfg.AttemptTurns, s.cfg.Versions = 1, 2, 0
	s.script = turnsAndTexts(func(int) string { return "say.py" }, func(int) string { return "open('out.txt', 'w').write('hello\\n')" })
	told := strings.Join(play(t, s, 1).requests, "\n")
	for _, want := range []string{"In words: NOTHING was printed. The lines marked > must be printed.", "While the check ran, new files appeared here: out.txt", "out.txt starts with: hello"} {
		if !strings.Contains(told, want) {
			t.Errorf("not told: %s", want)
		}
	}
}

func TestADiffInWords(t *testing.T) {
	for _, c := range [][3]string{
		{"p | diff - a", "1c1\n< \n---\n> hello", "NOTHING was printed"},
		{"p | diff - a", "0a1\n> hello", "NOTHING was printed"},
		{"p | diff - a", "20a21,22\n> hello\n> you", "lines are missing"}, // twenty were printed, and are right
		{"p | diff - a", "0a1\n> hello\n3a5\n> you", "lines are missing"},
		{"p | diff - a", "2c2\n< \n---\n> hello", "lines are missing"},
		{"p | diff - a", "1c1\n< hi\n---\n> hello", "are wrong"},
		{"p | diff - a", "2d1\n< more", "are too much"},
		{"p | diff - a", "Traceback", ""},
		{"test -f a", "< x", ""},
	} {
		if got := inWords(c[0], c[1]); c[2] == "" && got != "" || !strings.Contains(got, c[2]) {
			t.Errorf("%q, %q: %q", c[0], c[1], got)
		}
	}
}

// TestAVersionFromAnEmptyPage: every second whole version of a file that the step creates is asked for without showing the file.
func TestAVersionFromAnEmptyPage(t *testing.T) {
	s := scene{goal: "x", files: map[string]string{}, cfg: settings(), window: 8192, steps: []task.Item{{Text: "Write two.py", Check: "python3 -c 'import two; two.start()'"}}}
	s.cfg.AttemptTurns, s.cfg.MaxAttempts = 2, 1
	wrong := "def start():\n    raise ValueError('the same wrong idea')"
	n := 0
	s.script = turnsAndTexts(func(int) string { return "two.py" }, func(int) string { n++; return fmt.Sprintf("# %d\n%s", n, wrong) })
	shown, empty := 0, 0
	for _, request := range play(t, s, 1).requests {
		if q := read(request); strings.HasPrefix(q.system, "You write one file") {
			if strings.Contains(q.last, "the same wrong idea") {
				shown++
			} else if strings.Contains(q.last, "It is right when this command succeeds") && !strings.Contains(q.last, "Now it fails") {
				empty++
			}
		}
	}
	if shown == 0 || empty == 0 {
		t.Errorf("%d prompts showed the wrong file, %d started from an empty page", shown, empty)
	}
}

func TestTheOrderOfVersions(t *testing.T) {
	for _, c := range []struct {
		small, whole int
		want         string
	}{
		{12, 3, "[1 -12 -11 -10 -9 0 -8 -7 -6 -5 2 -4 -3 -2 -1]"}, {4, 3, "[1 -4 -3 -2 -1 0 2]"}, {0, 3, "[1 0 2]"}, {4, 0, "[-4 -3 -2 -1]"}, {0, 1, "[0]"}, {0, 0, "[]"},
	} {
		if got := fmt.Sprint(drawOrder(c.small, c.whole)); got != c.want {
			t.Errorf("%d, %d: %s, want %s", c.small, c.whole, got, c.want)
		}
	}
}

// TestTheLineThatTheErrorNames is rewritten first, and lines may be added before it: an 8B model had a file that lacked one line
// before the line that failed, said so itself, and wrote the whole file anew in another way, and worse.
func TestTheLineThatTheErrorNames(t *testing.T) {
	wrong := "def total(rows):\n    n = 0\n    for row in rows:\n        n += float(row)\n    return n"
	s := scene{goal: "x", files: map[string]string{}, cfg: settings(), window: 8192,
		steps: []task.Item{{Text: "Write sum.py with total(rows)", Check: `python3 -c "import sum; assert sum.total(['conf', '1', '2']) == 3"`}}}
	s.cfg.AttemptTurns, s.cfg.MaxAttempts = 2, 1
	question, whole := "", 0
	s.script = func(_ int, q *asked) answer {
		switch {
		case strings.HasPrefix(q.system, "You edit files one line"):
			question = q.last
			return answer{text: "if row == 'conf':\n            continue\n        n += float(row)\n    return n\n```"} // and it goes on with the next line
		case strings.HasPrefix(q.system, "You write one file"), strings.HasSuffix(q.last, "one ``` code block and nothing else."):
			if whole++; whole > 1 {
				return answer{text: wrong + "  # again\n```"}
			}
			return answer{text: wrong + "\n```"}
		case strings.HasPrefix(q.system, "You are a worker"):
			return answer{text: `{"thought":"","tool":"write_file","path":"sum.py"}`}
		}
		return answer{}
	}
	got := play(t, s, 1)
	want := "def total(rows):\n    n = 0\n    for row in rows:\n        if row == 'conf':\n            continue\n        n += float(row)\n    return n\n"
	if !strings.Contains(got.files, "== sum.py\n"+want) || !strings.Contains(got.state, `"status": "done"`) {
		t.Errorf("the file:\n%s", got.files)
	}
	for _, part := range []string{"The error is at line 4:\n        n += float(row)", "VALUES at sum.py line 4", "row = 'conf'", "up to 8 lines"} {
		if !strings.Contains(question, part) {
			t.Errorf("the question lacks %q:\n%s", part, question)
		}
	}
}

func TestTheConditionUnderWhichAProgramEndedItself(t *testing.T) {
	lines := strings.Split("import sys\ndef f(p):\n    if not ok(p):\n        sys.stderr.write('no')\n        sys.exit(1)\n    return p\nsys.exit(2)", "\n")
	for output, want := range map[string]int{
		"The program ended itself: a.py line 5, in f, called sys.exit(1).":     3,
		"The program ended itself: src/a.py line 7, in f, called sys.exit(2).": 7,
		"The program ended itself: b.py line 5, in f, called sys.exit(1).":     0,
		"The program ended itself: a.py line 50, in f, called sys.exit(1).":    0,
		"exit 1": 0,
	} {
		if got := leftAt(output, "a.py", lines); got != want {
			t.Errorf("%q: line %d, want %d", output, got, want)
		}
	}
}

// TestAnExitWhoseReasonIsElsewhereNamesNoLine: the guard of a program is never the mistake, and neither is the exit of a helper.
func TestAnExitWhoseReasonIsElsewhereNamesNoLine(t *testing.T) {
	lines := strings.Split("import sys\ndef fail(m):\n    print(m)\n    sys.exit(1)\ndef main():\n    return 1\nif __name__ == '__main__':\n    sys.exit(main())\n    sys.exit(2)\nsys.exit(main())", "\n")
	for line, want := range map[int]int{4: 0, 8: 0, 9: 9, 10: 0} {
		if got := leftAt(fmt.Sprintf("The program ended itself: a.py line %d, in x, called sys.exit(1).", line), "a.py", lines); got != want {
			t.Errorf("exit at line %d: line %d, want %d", line, got, want)
		}
	}
}

func TestWhereTheOutputSaysItFailed(t *testing.T) {
	for output, want := range map[string]int{
		"Traceback\n  File \"a.py\", line 3, in f\n  File \"/x/y/b.py\", line 22, in g\nValueError": 22,
		"  File \"b.py\", line 5, in g\n  File \"b.py\", line 9, in h\n":                            9,
		"  File \"ab.py\", line 5\n": 0, "b.py line 5": 0, "": 0,
	} {
		if got := failedAt(output, "src/b.py"); got != want {
			t.Errorf("%q: line %d, want %d", output, got, want)
		}
	}
}

// TestWhatIsKnownBeforeTheDiagnosis: the files of finished steps have passed their checks, and what was said before did not help.
func TestWhatIsKnownBeforeTheDiagnosis(t *testing.T) {
	s := scene{goal: "x", files: map[string]string{}, cfg: settings(), window: 8192, steps: []task.Item{
		{Text: "Write part.py with f()", Check: `python3 -c "import part; assert part.f() == 1"`},
		{Text: "Write main.py that prints part.f()", Check: `test "$(python3 main.py)" = 1`}}}
	s.cfg.AttemptTurns, s.cfg.MaxAttempts = 1, 3
	var questions []string
	s.script = func(_ int, q *asked) answer {
		switch {
		case strings.HasPrefix(q.system, "You find mistakes"):
			questions = append(questions, q.last)
			return answer{text: "The function f in part.py lacks a return."}
		case strings.HasPrefix(q.system, "You write one file"), strings.HasSuffix(q.last, "one ``` code block and nothing else."):
			if strings.Contains(q.last, "content of part.py") {
				return answer{text: "def f():\n    return 1\n```"}
			}
			return answer{text: "import part\npart.f()\n```"}
		case strings.HasPrefix(q.system, "You are a worker"):
			if strings.Contains(q.last, "Write main.py") {
				return answer{text: `{"thought":"","tool":"write_file","path":"main.py"}`}
			}
			return answer{text: `{"thought":"","tool":"write_file","path":"part.py"}`}
		}
		return answer{}
	}
	play(t, s, 1)
	if len(questions) < 2 {
		t.Fatalf("%d questions", len(questions))
	}
	first, later := questions[0], questions[len(questions)-1]
	if want := "part.py passed the checks of finished steps: the mistake is not there. Look for it in main.py.\n"; !strings.Contains(first, want) || strings.Contains(first, "said before") {
		t.Errorf("the first question:\n%s", first)
	}
	if want := "This was said before, it was tried, and the check still fails:\n- The function f in part.py lacks a return.\nIt is something else.\nWhich line is wrong"; !strings.Contains(later, want) {
		t.Errorf("a later question:\n%s", later)
	}
}

// TestAProgramThatCannotPrint is told so, when its check got nothing.
func TestAProgramThatCannotPrint(t *testing.T) {
	for program, want := range map[string]bool{
		"import sys\ndef f(x):\n    return x\nf(sys.argv[1])\n":          true,
		"import sys\ndef f(x):\n    return x\nprint(f(sys.argv[1]))\n":   false,
		"import sys\nif len(sys.argv) > 5:\n    sys.stdout.write('x')\n": false,
	} {
		s := scene{goal: "x", files: map[string]string{"want.txt": "a\n"}, cfg: settings(), window: 8192,
			steps: []task.Item{{Text: "Write say.py: it prints its argument", Check: "python3 say.py a | diff - want.txt"}}}
		s.cfg.AttemptTurns, s.cfg.MaxAttempts, s.cfg.Versions = 1, 1, 0
		s.script = turnsAndTexts(func(int) string { return "say.py" }, func(int) string { return program })
		got := play(t, s, 1)
		if has := strings.Contains(got.state, "say.py has no print(...) in it: nothing in it can print."); has != want {
			t.Errorf("%q: told %v\n%s", program, has, got.state)
		}
	}
}

// TestAProgramThatCannotPrintIsNamedOnce, also when the check runs it on several examples: 47 messages said it three times.
func TestAProgramThatCannotPrintIsNamedOnce(t *testing.T) {
	w := planner(t, "")
	fill(t, w, map[string]string{"x.py": "a = 1\n", "y.py": "b = 1\n"})
	if got := w.cannotPrint("python3 x.py a | diff - a.out && python3 x.py b | diff - b.out && python3 y.py | diff - c.out"); strings.Count(got, "x.py has no") != 1 || strings.Count(got, "y.py has no") != 1 {
		t.Error(got)
	}
}

// TestAProgramWhosePartPrints is not told that nothing in it can print: a main program often only calls the part that does.
func TestAProgramWhosePartPrints(t *testing.T) {
	for part, want := range map[string]bool{"def show(x):\n    if x:\n        print(x)\n": false, "def show(x):\n    return x\n": true} {
		s := scene{goal: "x", files: map[string]string{"want.txt": "a\n", "report.py": part, "command.py": "from report import show\n\ndef main():\n    show('')\n"}, cfg: settings(), window: 8192,
			steps: []task.Item{{Text: "Write say.py: it calls command.py", Check: "python3 say.py a | diff - want.txt"}}}
		s.cfg.AttemptTurns, s.cfg.MaxAttempts, s.cfg.Versions = 1, 1, 0
		s.script = turnsAndTexts(func(int) string { return "say.py" }, func(int) string { return "import command\ncommand.main()\n" })
		got := play(t, s, 1)
		if has := strings.Contains(got.state, "nothing in it can print."); has != want {
			t.Errorf("%q: told %v\n%s", part, has, got.state)
		}
	}
}

// TestTheCommandOfTheCheckThatFailed is shown when the check has several and printed something.
func TestTheCommandOfTheCheckThatFailed(t *testing.T) {
	s := scene{goal: "x", files: map[string]string{"want.txt": "a\n"}, cfg: settings(), window: 8192,
		steps: []task.Item{{Text: "Write say.py: it prints its argument, or the names in a folder", Check: "python3 say.py a | diff - want.txt && d=$(mktemp -d) && python3 say.py $d"}}}
	s.cfg.AttemptTurns, s.cfg.MaxAttempts, s.cfg.Versions = 1, 1, 0
	s.script = turnsAndTexts(func(int) string { return "say.py" }, func(int) string {
		return "import os, sys\nif os.path.isdir(sys.argv[1]):\n    sys.exit('no such file')\nprint(sys.argv[1])"
	})
	got := play(t, s, 1)
	for _, want := range []string{"no such file", "the last one is the one that failed:", "++ mktemp -d", "+ python3 say.py /", " is a FOLDER. In it: nothing",
		"The program ended itself: say.py line 3, in <module>, called sys.exit('no such file')."} {
		if !strings.Contains(got.state, want) {
			t.Errorf("no %q in\n%s", want, got.state)
		}
	}
	if got := failedCommand("one command", "only output\n+ one command\n"); got != "" {
		t.Errorf("one command: %q", got)
	}
}

// TestAStepThatWasGivenUpIsTakenUpAgain when the others have ended and the time limit leaves room, and only then.
func TestAStepThatWasGivenUpIsTakenUpAgain(t *testing.T) {
	for _, limited := range []bool{true, false} {
		s := scene{goal: "x", files: map[string]string{}, cfg: settings(), window: 8192, steps: []task.Item{
			{Text: "Write a.txt with the word right", Check: "grep -q right a.txt"}, {Text: "Write b.txt with the word fine", Check: "grep -q fine b.txt"}}}
		s.cfg.Effort, s.cfg.Versions, s.cfg.AttemptTurns = 4, 0, 2
		if limited {
			s.cfg.Rework = 2
		}
		first := 0
		s.script = func(_ int, q *asked) answer {
			second := strings.Contains(q.last, "Write b.txt with the word fine") && !strings.Contains(q.last, "OTHER WISHES")
			switch {
			case strings.HasPrefix(q.system, "You write one file"), strings.HasSuffix(q.last, "one ``` code block and nothing else."):
				if strings.Contains(q.last, "content of b.txt") {
					return answer{text: "fine\n```"}
				}
				if first++; first > 4 {
					return answer{text: "right\n```"}
				}
				return answer{text: fmt.Sprintf("wrong %d\n```", first)}
			case strings.HasPrefix(q.system, "You are a worker") && second:
				return answer{text: `{"thought":"","tool":"write_file","path":"b.txt"}`}
			case strings.HasPrefix(q.system, "You are a worker"):
				return answer{text: `{"thought":"","tool":"write_file","path":"a.txt"}`}
			}
			return answer{text: "It lacks the word."}
		}
		got := play(t, s, 1)
		journal := strings.Join(got.journal, "\n")
		if again := strings.Contains(journal, `"event": "once_more"`); again != limited || !strings.Contains(journal, `"event": "settled"`) {
			t.Errorf("with a limit %v: taken up again %v\n%s", limited, again, journal)
		}
		if want := map[bool]string{true: "done", false: "finished"}[limited]; got.status != want || strings.Contains(got.files, "== a.txt\nright") != limited {
			t.Errorf("with a limit %v: %s, want %s\n%s", limited, got.status, want, got.files)
		}
	}
}

// TestWhatTestsStartIsNotOverheard: a test of an error starts a program that must fail, and that is no news.
func TestWhatTestsStartIsNotOverheard(t *testing.T) {
	for _, c := range []struct {
		check string
		told  bool
	}{{"python3 t.py", true}, {"python3 t.py; echo '=== short test summary info ==='; false", false}} {
		s := scene{goal: "x", cfg: settings(), window: 8192, steps: []task.Item{{Text: "Write t.py", Check: c.check}}}
		s.cfg.AttemptTurns, s.cfg.MaxAttempts, s.cfg.Versions = 1, 1, 0
		s.script = turnsAndTexts(func(int) string { return "t.py" }, func(int) string {
			return "import subprocess, sys\nr = subprocess.run(['sh', '-c', 'echo boom >&2; exit 3'], capture_output=True)\nsys.exit(1)"
		})
		got := play(t, s, 1)
		if told := strings.Contains(got.state, "A command that the program started failed"); told != c.told {
			t.Errorf("%s: told %v\n%s", c.check, told, got.state)
		}
	}
}

// TestWhatIsShownComesFromOneRun: the output of a check and the commands that ran. A check that makes a folder with mktemp gave
// another name in each run, and the model read of a path that "does not exist" above another path that "is a FOLDER".
func TestWhatIsShownComesFromOneRun(t *testing.T) {
	s := scene{goal: "x", files: map[string]string{"want.txt": "a\n"}, cfg: settings(), window: 8192,
		steps: []task.Item{{Text: "Write say.py: it prints its argument, or the names in a folder", Check: "python3 say.py a | diff - want.txt && d=$(mktemp -d) && python3 say.py $d"}}}
	s.cfg.AttemptTurns, s.cfg.MaxAttempts, s.cfg.Versions = 1, 1, 0
	s.script = turnsAndTexts(func(int) string { return "say.py" }, func(int) string {
		return "import os, sys\nif os.path.isdir(sys.argv[1]):\n    sys.exit('no file: ' + sys.argv[1])\nprint(sys.argv[1])"
	})
	got := play(t, s, 1).state
	said := regexp.MustCompile(`no file: (/\S+?)[\\"']`).FindStringSubmatch(got)
	ran := regexp.MustCompile(`\+ python3 say\.py (/\S+?)[\\"]`).FindStringSubmatch(got)
	if said == nil || ran == nil || said[1] != ran[1] {
		t.Errorf("the program said %v, the check ran %v: two runs in\n%s", said, ran, got)
	}
	if !strings.Contains(got, ran[1]+" is a FOLDER") {
		t.Errorf("the folder is not the one of that run:\n%s", got)
	}
}

// TestTheExampleThatFailedIsTheOneInWords: the sentence about a comparison is said when that comparison failed, not when a later
// command of the check did.
func TestTheExampleThatFailedIsTheOneInWords(t *testing.T) {
	check := "python3 ocr.py samples/note.png | diff -wB - samples/note.txt && d=$(mktemp -d) && python3 ocr.py $d && diff -wB $d/note.txt samples/note.txt"
	for _, c := range []struct {
		trace string
		want  int
	}{
		{"+ python3 ocr.py samples/note.png\n+ diff -wB - samples/note.txt\n", 1},
		{"+ diff -wB - samples/note.txt\n+ python3 ocr.py samples/note.png\n", 1},
		{"+ python3 ocr.py samples/note.png\n+ diff -wB - samples/note.txt\n++ mktemp -d\n+ d=/tmp/x\n+ python3 ocr.py /tmp/x\n", 0},
		{"+ python3 ocr.py samples/note.png\n+ diff -wB - samples/note.txt\n++ mktemp -d\n+ d=/tmp/x\n+ python3 ocr.py /tmp/x\n+ diff -wB /tmp/x/note.txt samples/note.txt\n", 0},
		{"", 1}, // no trace: a check of one command
	} {
		if got := failedExamples(check, c.trace, ""); len(got) != c.want {
			t.Errorf("%q: %v", c.trace, got)
		}
	}
}

// TestAVersionThatBreaksFinishedWorkIsNotKept as the better one, however far the check of this step then runs. With sys.exit(0)
// where step 1 wants exit code 1, the check of step 2 ran one command further.
func TestAVersionThatBreaksFinishedWorkIsNotKept(t *testing.T) {
	good := "import sys\nif sys.argv[1] == 'none':\n    sys.exit(1)\nprint('a')\n"
	s := scene{goal: "x", files: map[string]string{"p.py": good}, cfg: settings(), window: 8192, steps: []task.Item{
		{Text: "Write p.py: exit code 1 for none", Check: "python3 p.py a && ! python3 p.py none"},
		{Text: "Change p.py: for the word two it prints b", Check: "python3 p.py none; test $? -le 1 && python3 p.py none && python3 p.py two | grep -q b"}}}
	s.cfg.AttemptTurns, s.cfg.MaxAttempts = 2, 1
	worse := strings.Replace(good, "sys.exit(1)", "sys.exit(0)", 1)
	whole, drawn := 0, -1
	s.script = func(n int, q *asked) answer {
		switch {
		case strings.HasPrefix(q.system, "You edit files one line"):
			return answer{text: "3"}
		case strings.HasPrefix(q.system, "You write one file"), strings.HasSuffix(q.last, "one ``` code block and nothing else."):
			switch whole++; {
			case whole < 3:
				return answer{text: fmt.Sprintf("%s# turn %d\n```", good, whole)} // the worker's own turns: the same failure twice
			case whole == 3:
				drawn = n
				return answer{text: worse + "```"} // a draw: one command further, and step 1 broken
			}
			return answer{text: fmt.Sprintf("%s# %d\n```", good, whole)}
		case strings.HasPrefix(q.system, "You are a worker"):
			return answer{text: `{"thought":"","tool":"write_file","path":"p.py"}`}
		}
		return answer{text: "It is line 3."}
	}
	got := play(t, s, 1)
	if drawn < 0 || drawn+1 >= len(got.requests) {
		t.Fatalf("no draw after the one that broke step 1: %d of %d", drawn, len(got.requests))
	}
	for _, request := range got.requests[drawn+1:] {
		if strings.Contains(request, `== 'none':\n    sys.exit(0)\nprint('a')`) {
			t.Fatalf("a later request starts from the version that broke step 1:\n%s", request)
		}
	}
}

// TestAFileThatIsAsItWasIsToldSo: a step that changes a file of finished work, and the model gives the file back as it was.
// Then nothing in it is wrong and something is missing: no "which line is wrong?", no "find the mistake", and the request for
// the file says so, with the step last. Once the model has changed the file, the words are the usual ones again.
func TestAFileThatIsAsItWasIsToldSo(t *testing.T) {
	was := "import sys\nprint('a')\n"
	s := scene{goal: "x", files: map[string]string{"p.py": was}, cfg: settings(), window: 8192, steps: []task.Item{
		{Text: "Write p.py: it prints a", Check: "python3 p.py a | grep -q a"},
		{Text: "Change p.py: for the word two it prints b", Check: "python3 p.py a | grep -q a && python3 p.py two | grep -q b"}}}
	s.cfg.AttemptTurns, s.cfg.MaxAttempts = 3, 1
	toldInTurn, toldWriter, usual, whole, parts := 0, 0, 0, 0, 0
	const told = "p.py is exactly as it was before this step. It does not do this yet:\nChange p.py: for the word two it prints b\n\n"
	s.script = func(_ int, q *asked) answer {
		switch {
		case strings.HasPrefix(q.system, "You edit files one line"):
			if usual == 0 {
				t.Errorf("asked for a wrong line in a file in which nothing is wrong:\n%s", q.last)
			}
			return answer{text: "2"}
		case strings.HasPrefix(q.system, "You find mistakes"):
			if usual == 0 {
				t.Errorf("asked for a mistake where something is missing:\n%s", q.last)
			}
			return answer{text: "The print is wrong."}
		case strings.HasPrefix(q.system, "You write the part"):
			if parts++; !strings.HasSuffix(q.last, told+"Write only the NEW code: new functions, and the new lines that call them. Not what is in p.py now.") {
				t.Errorf("the new part was asked for in other words:\n%s", q.last)
			}
			return answer{text: "```\nif sys.argv[1] == 'two':\n    print('new')\n```"}
		case strings.HasPrefix(q.system, "You write one file"), strings.HasSuffix(q.last, "one ``` code block and nothing else."):
			whole++
			switch {
			case strings.HasSuffix(q.last, told+"This was written for it:\n```\nif sys.argv[1] == 'two':\n    print('new')\n```\n\nWrite the complete content of p.py with that put in and used. Keep what it does now."):
				toldWriter++
			case strings.Contains(q.last, told+"Now write the complete content of p.py"):
				toldInTurn++
			case strings.Contains(q.last, "exactly as it was before this step"):
				t.Errorf("said in other words:\n%s", q.last)
			default:
				if usual++; toldWriter < 2 {
					t.Errorf("asked in the usual words while the file was as before:\n%s", q.last)
				}
			}
			if toldWriter >= 2 { // now it changes the file, and wrongly
				return answer{text: fmt.Sprintf("%sprint('c')  # %d\n```", was, whole)}
			}
			return answer{text: was + "```"}
		case strings.HasPrefix(q.system, "You are a worker"):
			return answer{text: `{"thought":"The print is wrong.","tool":"write_file","path":"p.py"}`}
		}
		return answer{text: "?"}
	}
	play(t, s, 1)
	if toldWriter < 2 || usual == 0 || parts < toldWriter { // a turn asks in one of two ways: toldInTurn may be 0
		t.Errorf("told in %d turns and %d requests of the harness; %d requests in the usual words after the file had changed", toldInTurn, toldWriter, usual)
	}
}

// TestAFileThatNoStepProvedMayHaveAWrongLine: the same, but the file was there before the run and no finished step is about it.
// Then a line of it may well be wrong, and it is asked for (P39).
func TestAFileThatNoStepProvedMayHaveAWrongLine(t *testing.T) {
	s := scene{goal: "x", files: map[string]string{"m.py": "def one():\n    return 2\n", "test_m.py": "from m import one\nassert one() == 1\n"}, cfg: settings(), window: 8192,
		steps: []task.Item{{Text: "Fix m.py", Check: "python3 test_m.py"}}}
	s.cfg.AttemptTurns, s.cfg.MaxAttempts = 3, 1
	lines := 0
	s.script = func(_ int, q *asked) answer {
		switch {
		case strings.Contains(q.last, "exactly as it was before this step"), strings.HasPrefix(q.system, "You write the part"):
			t.Errorf("said of a file that no step proved:\n%s", q.last)
		case strings.HasPrefix(q.system, "You edit files one line"):
			lines++
			return answer{text: "2"}
		case strings.HasPrefix(q.system, "You write one file"), strings.HasSuffix(q.last, "one ``` code block and nothing else."):
			return answer{text: "def one():\n    return 2\n```"}
		case strings.HasPrefix(q.system, "You are a worker"):
			return answer{text: `{"thought":"","tool":"write_file","path":"m.py"}`}
		}
		return answer{text: "Line 2."}
	}
	if play(t, s, 1); lines == 0 {
		t.Error("no line was asked for")
	}
}

// TestAFunctionThatNothingCalls is named when the check fails: defined in a file of the step, and used by no file, step or check.
func TestAFunctionThatNothingCalls(t *testing.T) {
	s := scene{goal: "x", files: map[string]string{"other.py": "import p\np.elsewhere()\n"}, cfg: settings(), window: 8192,
		steps: []task.Item{{Text: "Write p.py: for a folder it prints the names in it; later steps use named()", Check: "python3 p.py . | grep -q other.py"}}}
	s.cfg.AttemptTurns, s.cfg.MaxAttempts, s.cfg.Versions = 1, 1, 0
	s.script = turnsAndTexts(func(int) string { return "p.py" }, func(int) string {
		return "import functools\n\ndef listing(path):\n    return path\n\ndef used():\n    return 1\n\ndef elsewhere():\n    pass\n\ndef named():\n    pass\n\n" +
			"@functools.cache\ndef decorated():\n    pass\n\ndef test_it():\n    pass\n\nprint(used())\n"
	})
	got := play(t, s, 1).state
	if !strings.Contains(got, "p.py defines listing, and nothing calls it: not p.py itself and no other file.") {
		t.Errorf("not said:\n%s", got)
	}
	// A test file is not such a file: pytest calls setup_module itself. An 8B model was told that nothing calls it.
	s.steps = []task.Item{{Text: "Write test_p.py for pytest", Check: "python3 -c 'import test_p; test_p.fails()'"}}
	s.script = turnsAndTexts(func(int) string { return "test_p.py" }, func(int) string { return "def setup_module():\n    pass\n\ndef helper():\n    pass\n" })
	if got := play(t, s, 1).state; strings.Contains(got, "nothing calls it") {
		t.Errorf("said of a test file:\n%s", got)
	}
}

// TestBothCommandsMustWork: when a change makes the check fail before the command at which it failed until then, that command
// is named again. A program for a file and for a folder was rewritten for the folder, failed for the file, and back.
func TestBothCommandsMustWork(t *testing.T) {
	file := "import sys\nif sys.argv[1] != 'a':\n    sys.exit('no such file')\nprint('a')\n"
	s := scene{goal: "x", files: map[string]string{"say.py": file, "want.txt": "a\n"}, cfg: settings(), window: 8192, steps: []task.Item{
		{Text: "Change say.py: for a folder it prints the word folder", Check: "python3 say.py a | diff - want.txt && d=$(mktemp -d) && python3 say.py $d | grep -q folder"}}}
	s.cfg.AttemptTurns, s.cfg.MaxAttempts, s.cfg.Versions = 2, 1, 0
	s.script = func(_ int, q *asked) answer {
		switch {
		case strings.HasPrefix(q.system, "You write"), strings.HasSuffix(q.last, "one ``` code block and nothing else."):
			return answer{text: "```\nprint('folder')\n```"} // right for the folder, wrong for the file
		case strings.HasPrefix(q.system, "You are a worker"):
			return answer{text: `{"thought":"","tool":"write_file","path":"say.py"}`}
		}
		return answer{text: "?"}
	}
	got := play(t, s, 1).state
	want := regexp.MustCompile(`Before, the check came further than now: it passed this part, and failed at the command below\. That one must work too, in the same program:(?:\\n\+ grep -q folder)?\\n\+ python3 say\.py (/\S+?)(?:\\n\+ grep -q folder)?\\n(/\S+?) is a FOLDER`).FindStringSubmatch(got)
	if want == nil || want[1] != want[2] {
		t.Errorf("not said, or of another folder: %v\n%s", want, got)
	}
}

// TestAnArgumentThatPytestDoesNotKnow is said in one sentence, and the lists of what pytest does know are left out.
func TestAnArgumentThatPytestDoesNotKnow(t *testing.T) {
	list := ">       available fixtures: cache, capfd, capsys, monkeypatch, tmp_path, tmp_path_factory\n>       use 'pytest --fixtures [testpath]' for help on them.\n"
	output := "file test_a.py, line 8\n  def test_one(samples_dir):\nE       fixture 'samples_dir' not found\n" + list + "\ntest_a.py:8\n" +
		"file test_a.py, line 20\n  def test_two(samples_dir, out):\nE       fixture 'samples_dir' not found\n" + list + "E       fixture 'out' not found\n" + list
	rest, words := unknownArguments(output)
	if strings.Contains(rest, "available fixtures") || strings.Contains(rest, "--fixtures") || !strings.Contains(rest, "def test_two(samples_dir, out):\nE       fixture 'samples_dir' not found\n") {
		t.Errorf("the rest: %q", rest)
	}
	if !strings.HasPrefix(words, "\nIn words: pytest does not know the argument samples_dir, out of the test functions.") {
		t.Errorf("in words: %q", words)
	}
	if rest, words := unknownArguments("1 passed"); rest != "1 passed" || words != "" {
		t.Errorf("%q %q", rest, words)
	}
}

// TestALineThatTheErrorNamesInALongFile: the file has 120 lines and cannot run because of one; the lines around it are shown and
// that line is asked for, before the whole page is written again.
func TestALineThatTheErrorNamesInALongFile(t *testing.T) {
	rows := make([]string, 120)
	for n := range rows {
		rows[n] = fmt.Sprintf("v%d = %d", n+1, n+1)
	}
	rows[69] = "v70 = = 70" // not a bracket or a quote left open: that would be closed without the model
	broken := strings.Join(rows, "\n") + "\n"
	s := scene{goal: "x", files: map[string]string{"long.py": broken}, cfg: settings(), window: 8192,
		steps: []task.Item{{Text: "Repair long.py", Check: "python3 long.py"}}}
	s.cfg.AttemptTurns, s.cfg.MaxAttempts = 3, 1
	var lineAsked []string
	s.script = func(n int, q *asked) answer {
		switch {
		case strings.HasSuffix(q.last, "Reply with those lines only."):
			lineAsked = append(lineAsked, q.last)
			return answer{text: "v70 = 70\n```"}
		case strings.HasPrefix(q.system, "You are a worker"):
			return answer{text: `{"thought":"","tool":"write_file","path":"long.py"}`}
		case strings.HasPrefix(q.system, "You write"), strings.HasSuffix(q.last, "one ``` code block and nothing else."):
			return answer{text: "```\n" + strings.Replace(broken, "v1 = 1", fmt.Sprintf("v1 = %d", -n), 1) + "```"} // the page again, with the same line
		}
		return answer{text: "Line 70 has one = too many."}
	}
	got := play(t, s, 1)
	if !strings.Contains(got.state, `"status": "done"`) || len(lineAsked) == 0 {
		t.Fatalf("not repaired, %d times asked for the line:\n%s", len(lineAsked), got.state)
	}
	q := lineAsked[0]
	if !strings.Contains(q, "(lines 40 to 85 of 120)\n40: v40 = 40\n") || !strings.Contains(q, "\n85: v85 = 85\n") || strings.Contains(q, "\n39: ") || strings.Contains(q, "\n86: ") ||
		!strings.Contains(q, "The error is at line 70:\nv70 = = 70\n") {
		t.Errorf("asked:\n%s", q)
	}
	if whole := strings.Count(strings.Join(got.journal, "\n"), `"event": "version"`); whole > 2 {
		t.Errorf("%d versions before the line was repaired", whole)
	}
}

// TestABracketThatIsMissingIsClosed: the model writes a line with one bracket too few, in every version. The file is closed
// for it, the journal says so, and the model is told what the line is now.
func TestABracketThatIsMissingIsClosed(t *testing.T) {
	s := scene{goal: "x", cfg: settings(), window: 8192, steps: []task.Item{{Text: "Write say.py that prints hello", Check: "python3 say.py | grep -q hello"}}}
	s.cfg.AttemptTurns, s.cfg.MaxAttempts = 2, 1
	s.script = turnsAndTexts(func(int) string { return "say.py" }, func(int) string { return "words = ['hello']\nprint(' '.join(w for w in words)\n" })
	got := play(t, s, 1)
	if !strings.Contains(got.files, "== say.py\nwords = ['hello']\nprint(' '.join(w for w in words))\n") || !strings.Contains(got.state, `"status": "done"`) {
		t.Fatalf("the files:\n%s\n%s", got.files, got.state)
	}
	if journal := strings.Join(got.journal, "\n"); !strings.Contains(journal, `"event": "closed", "step": 1, "path": "say.py", "lines": ["line 2: print(' '.join(w for w in words))"]`) ||
		!strings.Contains(journal, `"turn": 1`) || strings.Contains(journal, `"turn": 2`) {
		t.Errorf("the journal:\n%s", journal)
	}
	// And when the check still fails, the model reads what was done.
	s.steps[0].Check = "python3 say.py | grep -q goodbye"
	got = play(t, s, 1)
	if all := strings.Join(got.requests, "\n"); !strings.Contains(all, "a bracket, a quote or a colon was missing. It was added, and now there is: line 2: print(' '.join(w for w in words))") {
		t.Errorf("not told:\n%s", all)
	}
}

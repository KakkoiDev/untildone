package worker

import (
	"fmt"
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
		"ls -la": true, "which tesseract || echo 'not found'": true, "find /usr -name x 2>/dev/null | head -5": false, "find /usr -name x | head -5 && ls": true,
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
	if got := failedCommand("only output\n+ one command\n"); got != "" {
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
			s.cfg.EndIn(3600)
		}
		first := 0
		s.script = func(_ int, q *asked) answer {
			second := strings.Contains(q.last, "Write b.txt with the word fine") && !strings.Contains(q.last, "OTHER WISHES")
			switch {
			case strings.HasPrefix(q.system, "You write one file"), strings.HasSuffix(q.last, "one ``` code block and nothing else."):
				if strings.Contains(q.last, "content of b.txt") {
					return answer{text: "fine\n```"}
				}
				if first++; first > 6 {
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

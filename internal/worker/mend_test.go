package worker

import (
	"strings"
	"testing"
)

// What compilers print, as they print it.
const (
	bloodSays = "exit 1\n[load] rejected syntax_error: a path uses dots: `Vec.new` (tool.blood) at tool.blood:2:17\n  --> tool.blood:2:17\n   |\n 2 |     let v = Vec::new()\n" +
		"  hint: write `Vec.new`\n0a1\n> hi\nThe commands of the check that ran, with their values; the last one is the one that failed:\n+ blood run other.blood:9:9"
	pythonSaid = "exit 1\n  File \"/work/up.py\", line 3\n    print(\"a\"\n         ^\nSyntaxError: '(' was never closed\n"
	goSays     = "exit 1\n# command-line-arguments\n./main.go:7:2: syntax error: unexpected } in argument list\n"
)

func TestTheLineThatALanguageRefusedIsFound(t *testing.T) {
	for printed, want := range map[string]refusal{
		bloodSays:  {file: "tool.blood", line: 2, says: "[load] rejected syntax_error: a path uses dots: `Vec.new` (tool.blood) at tool.blood:2:17\nhint: write `Vec.new`"},
		pythonSaid: {file: "/work/up.py", line: 3, says: "SyntaxError: '(' was never closed"},
		goSays:     {file: "main.go", line: 7, says: "./main.go:7:2: syntax error: unexpected } in argument list"},
	} {
		if got := refusedAt(printed); got == nil || *got != want {
			t.Errorf("%q\n got %+v\nwant %+v", printed, got, want)
		}
	}
	for _, printed := range []string{
		"exit 1\nTraceback (most recent call last):\n  File \"up.py\", line 3, in <module>\n    print(a[5])\nIndexError: list index out of range\n", // it ran: the line where it fell is not always the wrong one
		"exit 1\n0a1\n> hi\nIn words: NOTHING was printed.",
		"exit 1\nnotes.txt:3:1 is wrong",
	} {
		if got := refusedAt(printed); got != nil {
			t.Errorf("%q: %+v", printed, got)
		}
	}
}

func TestTheAnswerGoesWhereTheLineStood(t *testing.T) {
	for _, c := range [][3]string{
		{"    let v = Vec::new()", "let v = Vec.new()", "    let v = Vec.new()\n"}, // where it stood
		{"    let v = Vec::new()", "    let v = Vec.new()\n", "    let v = Vec.new()\n"},
		{"    let v = Vec::new()", "2 |     let v = Vec.new()", "    let v = Vec.new()\n"}, // the number that it was shown
		{"x = f(a,", "x = f(a,\n      b)", "x = f(a,\n      b)\n"},                         // a line may become two
		{"    let v = Vec::new()", "    let v = Vec::new()", ""},                           // as it was: no repair
		{"a", "", ""},
		{"a", "1\n2\n3\n4\n5\n6\n7", ""}, // a file, not a line
	} {
		if got := mendedLine(c[0], c[1]); got != c[2] {
			t.Errorf("mendedLine(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

// refusedBlood is a stand-in for `blood` that refuses a file with `::` in it at the line where it stands, and else runs it as a shell script.
func refusedBlood(t *testing.T) {
	t.Helper()
	fakeBloodScript(t, "#!/bin/sh\n"+
		"if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"+
		"if [ \"$1\" = run ]; then\n"+
		"  at=$(grep -n '::' \"$2\" | head -1 | cut -d: -f1)\n"+
		"  if [ -n \"$at\" ]; then echo \"[load] rejected syntax_error: a path uses dots (Vec.new) at $2:$at:9\" >&2; exit 1; fi\n"+
		"  exec sh \"$2\"\n"+
		"fi\n"+
		"exit 1\n")
}

func mendScene(turns int, script func(int, *asked) answer) scene {
	return oneStep("Write tool.blood that prints hi", "blood run tool.blood | grep -q hi", 1, turns, script)
}

func TestALineThatTheLanguageRefusedIsAskedForAlone(t *testing.T) {
	refusedBlood(t)
	var lines []string
	got := play(t, mendScene(6, func(n int, q *asked) answer {
		switch {
		case strings.Contains(q.system, "You repair one line"):
			lines = append(lines, q.last)
			return answer{text: "```\necho hi\n```"}
		default:
			return answer{text: "```\n# a tool\n  x::y\n```"}
		}
	}), 1)
	if got.status != "done" || len(lines) != 1 {
		t.Fatalf("status %s, asked for a line %d times\n%s", got.status, len(lines), strings.Join(got.journal, "\n"))
	}
	for _, want := range []string{"tool.blood cannot be read by its language, so it did not run.", "1 | # a tool\n2 |   x::y", "It stopped at line 2 and says:\n[load] rejected syntax_error: a path uses dots (Vec.new) at tool.blood:2:9", "Write line 2 as it must be"} {
		if !strings.Contains(lines[0], want) {
			t.Errorf("the question lacks %q:\n%s", want, lines[0])
		}
	}
	if strings.Contains(lines[0], "must be printed") {
		t.Errorf("what the program did not print is no part of it:\n%s", lines[0])
	}
	if !strings.Contains(got.files, "# a tool\n  echo hi\n") {
		t.Errorf("the file: %s", got.files)
	}
	if journal := strings.Join(got.journal, "\n"); !strings.Contains(journal, `"event": "mend_line"`) || !strings.Contains(journal, `"line": 2`) {
		t.Errorf("the journal:\n%s", journal)
	}
}

func TestALineIsAskedForOnceAndTheTurnsAreCounted(t *testing.T) {
	refusedBlood(t)
	lines, files := 0, 0
	got := play(t, mendScene(5, func(n int, q *asked) answer {
		if strings.Contains(q.system, "You repair one line") {
			lines++
			return answer{text: "```\n  x::z\n```"} // refused again, in the same words, at the same line
		}
		files++
		return answer{text: "```\n# a tool\n  x::y\n```"}
	}), 1)
	if got.status == "done" || lines != 1 {
		t.Errorf("status %s, asked for the line %d times, for the file %d times\n%s", got.status, lines, files, strings.Join(got.journal, "\n"))
	}
	if !strings.Contains(got.state, `"turns": 5`) {
		t.Errorf("the turns of the step, of 5 that an attempt has:\n%s", got.state)
	}
}

func TestALineThatComesBackAsItWasIsAskedForAgainInTheSameTurn(t *testing.T) {
	refusedBlood(t)
	var lines []string
	got := play(t, mendScene(6, func(n int, q *asked) answer {
		if strings.Contains(q.system, "You repair one line") {
			if lines = append(lines, q.last); len(lines) < 3 {
				return answer{text: "```\n  x::y\n```"} // what it was shown
			}
			return answer{text: "```\necho hi\n```"}
		}
		return answer{text: "```\n# a tool\n  x::y\n```"}
	}), 1)
	journal := strings.Join(got.journal, "\n")
	if got.status != "done" || len(lines) != 3 || !strings.Contains(journal, `"asked": 3, "came": true`) || !strings.Contains(got.state, `"turns": 2`) {
		t.Fatalf("status %s, asked %d times\n%s\n%s", got.status, len(lines), journal, got.state)
	}
	if want := "That is line 2 as it is now, and so it is refused again:\n[load] rejected syntax_error: a path uses dots (Vec.new) at tool.blood:2:9\n\nWrite it differently"; !strings.Contains(lines[1], want) {
		t.Errorf("the second question:\n%s", lines[1])
	}
}

func TestWithoutTheRuleNoLineIsAskedFor(t *testing.T) {
	refusedBlood(t)
	t.Setenv("UNTILDONE_WITHOUT", "mend-line")
	got := play(t, mendScene(3, func(n int, q *asked) answer {
		if strings.Contains(q.system, "You repair one line") {
			t.Errorf("asked for a line")
		}
		return answer{text: "```\n# a tool\n  x::y\n```"}
	}), 1)
	if journal := strings.Join(got.journal, "\n"); strings.Contains(journal, "mend_line") {
		t.Errorf("the journal:\n%s", journal)
	}
}

// TestALineKeepsItsBraces: asked for `if a {`, the model wrote `if a`, and the blocks of the file no longer fitted.
func TestALineKeepsItsBraces(t *testing.T) {
	for text, want := range map[string]int{"if a {": 1, "} else {": 0, "}": -1, `let s = "{" // {`: 0, "f(|x| { g(x) })": 0, "match a { 1 => { 2": 2} {
		if got := braces(text); got != want {
			t.Errorf("%q: %d, want %d", text, got, want)
		}
	}
	fakeBloodScript(t, "#!/bin/sh\n"+
		"if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"+
		"if [ \"$1\" = run ]; then\n"+
		"  [ -f \"$2\" ] || exit 2\n"+
		"  at=$(grep -n 'bad' \"$2\" | head -1 | cut -d: -f1)\n"+
		"  if [ -n \"$at\" ]; then echo \"[check] rejected type_mismatch: expected \\`u64\\` ($2) at $2:$at:1\" >&2; exit 1; fi\n"+
		"  echo hi\n"+
		"fi\n")
	var asked2 string
	script := func(n int, q *asked) answer {
		said := strings.Join(texts(q), "\n")
		switch {
		case strings.Contains(said, "the same `{` and `}` as it has now"):
			asked2 = said
			return answer{text: "```\n# if good {\n```"}
		case strings.Contains(said, "Write line "):
			return answer{text: "```\n# if good\n```"}
		}
		return answer{text: "```\n# if bad {\n# }\n```"}
	}
	got := play(t, oneStep("Write tool.blood that prints hi", "blood run tool.blood | grep -q hi", 1, 3, script), 1)
	journal := strings.Join(got.journal, "\n")
	if got.status != "done" || !strings.Contains(got.files, "# if good {\n# }\n") || !strings.Contains(journal, `"asked": 2, "came": true`) {
		t.Fatalf("%s\n%s\n%s", got.status, got.files, journal)
	}
	if !strings.Contains(asked2, "Line 1 is now:\n# if bad {\nWhat you wrote opens or closes another number of `{` `}`") {
		t.Errorf("the model was not told:\n%s", asked2)
	}
	t.Setenv("UNTILDONE_WITHOUT", "same-braces")
	if got = play(t, oneStep("Write tool.blood that prints hi", "blood run tool.blood | grep -q hi", 1, 3, script), 1); !strings.Contains(got.files, "# if good\n# }\n") {
		t.Errorf("without the rule the line is taken as it came:\n%s", got.files)
	}
}

func TestWhatIsMissingStandsOnTheLineAbove(t *testing.T) {
	lines := strings.Split("fn main() {\n    if a is .Some(n)\n\n    // big enough\n        if n > 1 { }\n    }\n}", "\n")
	for _, c := range []struct {
		line int
		says string
		want int
	}{
		{5, "[load] rejected syntax_error: expected `{`, found `if` (a.blood) at a.blood:5:9", 2},
		{5, "a.c:5:9: error: expected ';' before 'if'", 2},
		{5, "[load] rejected syntax_error: expected `{`, found `n` (a.blood) at a.blood:5:12", 0}, // in the middle of the line
		{5, "[load] rejected syntax_error: a path uses dots (a.blood) at a.blood:5:9", 0},         // nothing was missed
		{5, "[check] rejected type_mismatch: expected `()`, found `u64`; add `-> u64` (a.main) at a.blood:5:9 (expr 4)", 0},
		{5, "SyntaxError: expected ':'", 0},                                                             // no column
		{1, "[load] rejected syntax_error: expected `Package`, found `fn` (a.blood) at a.blood:1:1", 0}, // nothing above
	} {
		if got := unfinished(&refusal{file: "a.blood", line: c.line, says: c.says}, lines); got != c.want {
			t.Errorf("%s: line %d, want %d", c.says, got, c.want)
		}
	}
}

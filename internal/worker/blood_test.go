package worker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
)

// fakeBlood puts a `blood` in front of the PATH that prints a guide and runs nothing else.
func fakeBlood(t *testing.T) {
	t.Helper()
	script := "#!/bin/sh\n" +
		"if [ \"$1 $2\" = \"guide std\" ]; then printf 'Blood std\\nstr:\\n  .len()->u64\\nstd.json (derive):\\n  encode\\nstd.num: parse_u64\\n'; exit 0; fi\n" +
		"if [ \"$1\" = guide ]; then printf 'Blood guide\\n5 core laws:\\n  2. Length: .len() not .len.\\n'; exit 0; fi\n" +
		"exit 1\n"
	fakeBloodScript(t, script)
}

// fakeBloodScript puts a program `blood` first on the PATH.
func fakeBloodScript(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	must(os.WriteFile(filepath.Join(bin, "blood"), []byte(script), 0o755))
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// TestTheHarnessKnowsHowBloodIsStartedComparedAndTested: without that a Blood file is only "a file", and `test -s` is all its proof.
func TestTheHarnessKnowsHowBloodIsStartedComparedAndTested(t *testing.T) {
	if runnerOf("columns.blood") != "blood run" || beforeArgs("columns.blood") != " -- " || beforeArgs("a.py") != " " {
		t.Errorf("start: %q, before the arguments: %q", runnerOf("columns.blood"), beforeArgs("columns.blood"))
	}
	for _, command := range []string{"blood run 'columns.blood' < 'examples/prices.in'", "blood run 'logstats.blood' -- 'access.log'"} {
		check, known := Compare(command, "examples/prices.out")
		if found := comparisons(check); !known || len(found) != 1 || found[0].command != command {
			t.Errorf("%s: not read as a comparison: %s", command, check)
		}
	}
	if !isProgramName("src/main.blood") || !isProgramName("a.py") || isProgramName("notes.txt") || !typed("main.blood") || !isProgram("a.blood") {
		t.Error("which files are programs")
	}
	for name, test := range map[string]bool{"roman_tests.blood": true, "pkg/csv_test.blood": true, "main.blood": false, "tests.blood": false, "test_a.py": true} {
		if isTest(name) != test {
			t.Errorf("%s: a file of tests is %v", name, !test)
		}
	}
	if got := runsTests("roman_tests.blood"); got != "grep -q '^test ' roman_tests.blood && blood test" {
		t.Errorf("the tests of a package: %s", got)
	}
	if got := runsTests("app/app_tests.blood"); got != "grep -q '^test ' app/app_tests.blood && (cd app && blood test)" {
		t.Errorf("the tests of a package in a folder: %s", got)
	}
	if got := itReads("src/main.blood"); got != `test -s src/main.blood && (cd src && if test -e package.blood; then blood check; fi && ! { blood run main.blood < /dev/null 2>&1 || true; } | grep -E -A6 '^(error: )?\[[a-z]+\] rejected ')` {
		t.Errorf("the least that a Blood file must be: %s", got)
	}
	t.Setenv("UNTILDONE_WITHOUT", "blood-reads")
	if got := itReads("main.blood"); got != "test -s main.blood && { test ! -e package.blood || blood check; }" {
		t.Errorf("the least that a Blood file must be: %s", got)
	}
	if names := asksFor("Write tests in roman_tests.blood, as test blocks."); len(names) != 1 || names[0] != "roman_tests.blood" {
		t.Errorf("the file of tests that a sentence asks for: %q", names)
	}
	if names := fileNames("Write up.blood: `blood run up.blood -- FILE` prints the file in capitals."); len(names) == 0 || names[0] != "up.blood" {
		t.Errorf("the names of files in a sentence: %q", names) // an ending that is not known is no file, and then nothing is known of the step
	}
	if file := runsFile.Search("blood run twins.blood -- box | grep -q a.txt"); file == nil || file.Group(1) != "twins.blood" {
		t.Error("the file that a check runs")
	}
	if errorLine.Search("[load] rejected unbound_name: int (bad.blood) at bad.blood:4:17") == nil || errorLine.Search("  hint: `int` is `i64`") == nil {
		t.Error("the lines of the compiler that say what is wrong")
	}
	t.Setenv("UNTILDONE_WITHOUT", "runs-blood")
	if runnerOf("columns.blood") != "" || isTest("roman_tests.blood") || isProgramName("main.blood") || itReads("main.blood") != "test -s main.blood" {
		t.Error("without the rule a Blood file is a file like any other")
	}
}

// TestTheGuideOfBloodIsInTheBriefing: no small model has seen Blood. Asked for columns.blood with nothing but the task, a 4B
// model wrote seven lines of pseudo-code.
func TestTheGuideOfBloodIsInTheBriefing(t *testing.T) {
	fakeBlood(t)
	script := turnsAndTexts(func(int) string { return "hello.blood" }, func(int) string { return "pub fn main() { }" })
	step := func() scene {
		return oneStep("Write hello.blood that prints hello", "grep -q main hello.blood", 1, 2, script)
	}
	got := play(t, step(), 1)
	if got.status != "done" || len(got.requests) == 0 {
		t.Fatalf("%s after %d requests", got.status, len(got.requests))
	}
	first := read(got.requests[0]).last
	for _, part := range []string{"PROGRAMS ARE WRITTEN IN THE BLOOD LANGUAGE ONLY", "Length: .len() not .len.", "std.num: parse_u64"} {
		if !strings.Contains(first, part) {
			t.Errorf("the first request does not say %q:\n%s", part, first)
		}
	}
	if strings.Contains(first, "std.json") || strings.Contains(first, "  encode") {
		t.Errorf("a part that small programs seldom need is there:\n%s", first)
	}
	other := play(t, oneStep("Write notes.txt with the word hello", "grep -q hello notes.txt", 1, 2,
		turnsAndTexts(func(int) string { return "notes.txt" }, func(int) string { return "hello" })), 1)
	if strings.Contains(strings.Join(other.requests, "\n"), "BLOOD LANGUAGE") {
		t.Error("a step that makes no program got the guide")
	}
	t.Setenv("UNTILDONE_WITHOUT", "only-blood")
	if got = play(t, step(), 1); strings.Contains(strings.Join(got.requests, "\n"), "BLOOD LANGUAGE") {
		t.Error("without the rule the guide is there")
	}
}

// TestNoProgramInAnotherLanguageIsWritten: where only Blood is written, tool.py is refused and nothing is written, and the model
// hears which name to take. A file that is there already may be worked on.
func TestNoProgramInAnotherLanguageIsWritten(t *testing.T) {
	fakeBlood(t)
	script := func(n int, q *asked) answer {
		switch {
		case q.schema == "":
			return answer{text: "```\nhi\n```"}
		case strings.Contains(strings.Join(texts(q), "\n"), "Write tool.blood"): // it was told so
			return answer{text: `{"thought":"","tool":"write_file","path":"tool.blood"}`}
		}
		return answer{text: `{"thought":"","tool":"write_file","path":"tool.py"}`}
	}
	got := play(t, oneStep("Make a tool in Blood that prints hi", "grep -qs hi tool.blood", 1, 4, script), 1)
	all := strings.Join(got.requests, "\n")
	if got.status != "done" || strings.Contains(got.files, "tool.py") || !strings.Contains(got.files, "tool.blood") ||
		!strings.Contains(all, "programs are written in the Blood language here") || !strings.Contains(strings.Join(got.journal, "\n"), "other_language") {
		t.Errorf("%s\n%s\n%s", got.status, got.files, strings.Join(got.journal, "\n"))
	}
	t.Setenv("UNTILDONE_WITHOUT", "only-blood")
	got = play(t, oneStep("Make a tool in Blood that prints hi", "grep -qs hi tool.py", 1, 4, script), 1)
	if got.status != "done" || !strings.Contains(got.files, "tool.py") {
		t.Errorf("without the rule: %s\n%s", got.status, got.files)
	}
}

// texts are the messages of a request, to see what the model was told so far.
func texts(q *asked) (out []string) {
	for _, message := range q.body.Get("messages").([]any) {
		out = append(out, message.(*py.Object).String("content"))
	}
	return out
}

// TestAWholeProgramIsShownFirstWhenTheCompilerTakesIt: a model writes what it has seen written, so it sees a program, not a package.
func TestAWholeProgramIsShownFirstWhenTheCompilerTakesIt(t *testing.T) {
	overview := "printf 'Blood guide\\npackage.blood:\\nPackage { name: \"app\" }\\n5 core laws:\\n  2. Length: .len() not .len.\\nCLI: pub fn main()\\nVerbs (19): new\\n'"
	takes := func(answer string) {
		fakeBloodScript(t, "#!/bin/sh\n"+
			"if [ \"$1 $2\" = \"guide std\" ]; then printf 'std.num: parse_u64\\n'; exit 0; fi\n"+
			"if [ \"$1\" = guide ]; then "+overview+"; exit 0; fi\n"+
			"if [ \"$1 $2\" = \"run wordfreq.blood\" ]; then cat > /dev/null; printf '"+answer+"'; exit 0; fi\n"+
			"exit 1\n")
	}
	first := func() string {
		script := turnsAndTexts(func(int) string { return "hello.blood" }, func(int) string { return "pub fn main() { }" })
		return read(play(t, oneStep("Write hello.blood that prints hello", "grep -q main hello.blood", 1, 2, script), 1).requests[0]).last
	}
	takes("a 2\\nb 1\\n")
	shown := first()
	for _, part := range []string{"A COMPLETE PROGRAM IN BLOOD, for how the language is written (it is not your task):\n```blood\n// wordfreq.blood", "5 core laws:\n  2. Length: .len() not .len.", "std.num: parse_u64"} {
		if !strings.Contains(shown, part) {
			t.Errorf("the first request does not say %q:\n%s", part, shown)
		}
	}
	for _, part := range []string{"package.blood:", "CLI: pub fn main()", "Verbs (19)"} {
		if strings.Contains(shown, part) {
			t.Errorf("the first request still has %q", part)
		}
	}
	if strings.Index(shown, "A COMPLETE PROGRAM") > strings.Index(shown, "5 core laws") {
		t.Error("the program does not stand first")
	}
	takes("a 3\\n") // a compiler that does something else with it: it is not shown as how Blood is written
	if now := first(); strings.Contains(now, "A COMPLETE PROGRAM") || !strings.Contains(now, "package.blood:") {
		t.Errorf("a program that the compiler does not take is shown:\n%s", now)
	}
	takes("a 2\\nb 1\\n")
	t.Setenv("UNTILDONE_WITHOUT", "shown-program")
	if now := first(); strings.Contains(now, "A COMPLETE PROGRAM") || !strings.Contains(now, "package.blood:") {
		t.Errorf("without the rule:\n%s", now)
	}
}

// TestAFileThatTheCompilerRefusesIsNotDone: the least proof is run as every check is, with pipefail, and a compiler that refuses ends
// with 1. A file with `let mut` in it was "done" in a real run.
func TestAFileThatTheCompilerRefusesIsNotDone(t *testing.T) {
	fakeBloodScript(t, "#!/bin/sh\n"+
		"if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"+
		"if [ \"$1\" = run ] && grep -q 'let mut' \"$2\"; then echo \"[load] rejected old_syntax: nothing that the harness knows ($2) at $2:1:1\" >&2; exit 1; fi\n"+
		"exit 3\n") // the program itself ends as it likes: that is not the matter
	t.Setenv("UNTILDONE_WITHOUT", "mend-line")
	for text, want := range map[string]string{"let mut a\n": "incomplete", "let a\n": "done"} {
		got := play(t, oneStep("Write tool.blood", itReads("tool.blood"), 1, 1, func(n int, q *asked) answer {
			return answer{text: "```\n" + text + "```"}
		}), 1)
		if got.status != want {
			t.Errorf("%q: %s, want %s\n%s", text, got.status, want, strings.Join(got.journal, "\n"))
		}
	}
}

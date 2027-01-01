package worker

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// fill writes files into the workspace of a worker, with their folders.
func fill(t *testing.T, w *Worker, files map[string]string) {
	t.Helper()
	for name, text := range files {
		path := under(w.space.Root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
}

// shellExit is the exit code of a command in bash, and what it printed.
func shellExit(t *testing.T, folder, command string) (int, string) {
	t.Helper()
	run := exec.Command("bash", "-c", command)
	run.Dir = folder
	out, err := run.CombinedOutput()
	if _, ended := err.(*exec.ExitError); err != nil && !ended {
		t.Fatal(err)
	}
	return run.ProcessState.ExitCode(), string(out)
}

// TestOnlyWhatAPersonSeesCounts: with `diff -w` a table made with tabs passed for one made with spaces.
func TestOnlyWhatAPersonSeesCounts(t *testing.T) {
	for _, c := range []struct {
		name, printed, answer string
		exit                  int
	}{
		{"identical", "RED FOX\n  two\n", "RED FOX\n  two\n", 0},
		{"spaces and tabs at the end of printed lines", "RED FOX \t \ntwo  \n", "RED FOX\ntwo\n", 1},
		{"one space at the end of one printed line", "RED FOX\ntwo \n", "RED FOX\ntwo\n", 1},
		{"the same spaces at the end as the answer has", "RED FOX \ntwo\n", "RED FOX \ntwo\n", 1}, // nobody saw them there
		{"spaces and tabs at the end of lines of the answer", "RED FOX\ntwo\n", "RED FOX \t\ntwo \n", 0},
		{"CRLF printed", "RED FOX\r\ntwo\r\n", "RED FOX\ntwo\n", 1},
		{"CRLF in the answer", "RED FOX\ntwo\n", "RED FOX\r\ntwo\r\n", 0},
		{"blank lines at the end", "RED FOX\ntwo\n\n\n", "RED FOX\ntwo\n", 0},
		{"blank lines at the end of the answer", "RED FOX\ntwo\n", "RED FOX\ntwo\n\n \n", 0},
		{"a blank line in between", "RED FOX\n\ntwo\n", "RED FOX\ntwo\n", 0},
		{"blank lines at the start", "\n \nRED FOX\ntwo\n", "RED FOX\ntwo\n", 0},
		{"blank lines at the start of the answer", "RED FOX\ntwo\n", "\n\t\nRED FOX\ntwo\n", 0},
		{"blank lines everywhere, at other places", "\nRED FOX\n\n\ntwo\n", "RED FOX\n\ntwo\n\n", 0},
		{"a line of spaces in between in the answer", "RED FOX\ntwo\n", "RED FOX\n  \ntwo\n", 0},
		{"a form feed as the last line", "RED FOX\ntwo\n\f", "RED FOX\ntwo\n", 0},
		{"no end of the last printed line", "RED FOX\ntwo", "RED FOX\ntwo\n", 0},
		{"no end of the last line of the answer", "RED FOX\ntwo\n", "RED FOX\ntwo", 0},

		{"two spaces for one", "RED  FOX\n", "RED FOX\n", 1},
		{"a tab for spaces", "a\tb\n", "a  b\n", 1},
		{"a tab for one space", "a\tb\n", "a b\n", 1},
		{"an indent too many", "  RED FOX\n", "RED FOX\n", 1},
		{"an indent that is missing", "RED FOX\n", "  RED FOX\n", 1},
		{"glued words", "REDFOX\n", "RED FOX\n", 1},
		{"another letter", "RED FAX\n", "RED FOX\n", 1},
		{"another letter next to a blank line", "RED FAX\n\n", "RED FOX\n", 1},
		{"nothing printed", "", "RED FOX\n", 1},
	} {
		folder := t.TempDir()
		for name, text := range map[string]string{"printed": c.printed, "answer.txt": c.answer} {
			if err := os.WriteFile(filepath.Join(folder, name), []byte(text), 0o666); err != nil {
				t.Fatal(err)
			}
		}
		if exit, out := shellExit(t, folder, sameAs("cat printed", "answer.txt")); exit != c.exit {
			t.Errorf("%s: exit %d, want %d\n%s", c.name, exit, c.exit, out)
		}
	}
}

// TestStrictSpacesCanBeSwitchedOff: to measure what the rule is worth, the comparison must then be the lenient one of before.
func TestStrictSpacesCanBeSwitchedOff(t *testing.T) {
	folder := t.TempDir()
	os.WriteFile(filepath.Join(folder, "printed"), []byte("a\tb\n"), 0o666)
	os.WriteFile(filepath.Join(folder, "answer.txt"), []byte("a  b\n"), 0o666)
	os.WriteFile(filepath.Join(folder, "other.txt"), []byte("a  c\n"), 0o666)
	t.Setenv("UNTILDONE_WITHOUT", "strict-spaces")
	if exit, out := shellExit(t, folder, sameAs("cat printed", "answer.txt")); exit != 0 {
		t.Errorf("a tab is still a difference: exit %d\n%s", exit, out)
	}
	if exit, _ := shellExit(t, folder, sameAs("cat printed", "other.txt")); exit != 1 {
		t.Errorf("another letter: exit %d", exit)
	}
	t.Setenv("UNTILDONE_WITHOUT", "")
	if exit, _ := shellExit(t, folder, sameAs("cat printed", "answer.txt")); exit != 1 {
		t.Errorf("the rule is on again: exit %d", exit)
	}
}

// TestExactEndsCanBeSwitchedOff: then a space that the program prints at the end of a line does not count, as before.
func TestExactEndsCanBeSwitchedOff(t *testing.T) {
	folder := t.TempDir()
	os.WriteFile(filepath.Join(folder, "printed"), []byte("apple       0.50 \nfig         3    \n"), 0o666)
	os.WriteFile(filepath.Join(folder, "answer.txt"), []byte("apple       0.50\nfig         3\n"), 0o666)
	exit, out := shellExit(t, folder, sameAs("cat printed", "answer.txt"))
	if hint := onlySpaces(out); exit != 1 || !strings.Contains(hint, "only the end of the line is wrong: the program printed 1 space after `apple       0.50`, where the line must end. With · for a space, it printed\napple·······0.50·\nand it must be\napple·······0.50") {
		t.Errorf("exit %d, and the model is shown:%s\n%s", exit, hint, out)
	}
	t.Setenv("UNTILDONE_WITHOUT", "exact-ends")
	if exit, out := shellExit(t, folder, sameAs("cat printed", "answer.txt")); exit != 0 {
		t.Errorf("without the rule: exit %d\n%s", exit, out)
	}
	if got, want := sameAs("x", "y"), "{ x && echo; } | sed -e 's/[[:space:]]*$//' -e '/^$/d' | diff - <({ cat y; echo; } | sed -e 's/[[:space:]]*$//' -e '/^$/d')"; got != want {
		t.Errorf("not the form of before:\n%s", got)
	}
}

// TestAComparisonIsKnownInEachForm: queues that were written with an older version hold the older forms, and their answers are
// protected and explained in the same way.
func TestAComparisonIsKnownInEachForm(t *testing.T) {
	blank := ` | diff -w -I '^[[:space:]]*$' - `
	for _, c := range []struct {
		check string
		want  []compared
	}{
		{sameAs("python3 x.py a.in", "a.out"), []compared{{"python3 x.py a.in", "a.out"}}},
		{sameAs("python3 x.py < in.txt", "out.txt"), []compared{{"python3 x.py < in.txt", "out.txt"}}},
		{"python3 x.py a.in | diff -wB - a.out", []compared{{"python3 x.py a.in", "a.out"}}},
		{"{ python3 x.py a.in && echo; } | sed -e 's/[[:space:]]*$//' -e '/^$/d' | diff - <({ cat a.out; echo; } | sed -e 's/[[:space:]]*$//' -e '/^$/d')", []compared{{"python3 x.py a.in", "a.out"}}},
		{"python3 x.py < in.txt | diff -wB - out.txt", []compared{{"python3 x.py < in.txt", "out.txt"}}},
		{"python3 x.py a.in" + blank + "a.out", []compared{{"python3 x.py a.in", "a.out"}}},
		{sameAs("node x.js a.in", "a.out") + " && " + sameAs("node x.js b.in", "b.out"), []compared{{"node x.js a.in", "a.out"}, {"node x.js b.in", "b.out"}}},
		{"bash x.sh a.in | diff -wB - a.out && bash x.sh b.in" + blank + "b.out", []compared{{"bash x.sh a.in", "a.out"}, {"bash x.sh b.in", "b.out"}}},
		{"test -s x.py && " + sameAs("python3 x.py a.in", "a.out") + " && test -s y", []compared{{"python3 x.py a.in", "a.out"}}},
		{sameAs("python3 x.py 'my note.png'", "'my note.txt'"), []compared{{"python3 x.py 'my note.png'", "'my note.txt'"}}},
		{"python3 x.py 'my note.png' | diff -wB - 'my note.txt' && test -s y", []compared{{"python3 x.py 'my note.png'", "'my note.txt'"}}},
		{"diff a b", nil},
		{"python3 x.py a.in > b && diff a.out b", nil},
		{"python3 x.py a.in | grep -q hello", nil},
		{"", nil},
	} {
		if got := comparisons(c.check); !slices.Equal(got, c.want) {
			t.Errorf("%s\n%+v, want %+v", c.check, got, c.want)
		}
		var names, lines []string
		for _, one := range c.want {
			names = append(names, strings.Trim(one.answer, "'"))
			lines = append(lines, "`"+one.command+"` prints what is in "+one.answer)
		}
		if got := answersIn(c.check); !slices.Equal(got, names) {
			t.Errorf("answers of %s\n%q, want %q", c.check, got, names)
		}
		if got := examplesIn(c.check); !slices.Equal(got, lines) {
			t.Errorf("examples of %s\n%q, want %q", c.check, got, lines)
		}
	}
}

// TestAnAnswerWithASpaceInItsName is a truth like any other: when it is not found in the check, nobody protects it.
//
// Known limit: a name with an apostrophe, which the shell needs as 'it'"'"'s.txt', is found in the check but not read back as it's.txt.
func TestAnAnswerWithASpaceInItsName(t *testing.T) {
	if got := answersIn(sameAs("python3 x.py 'my note.png'", "'my note.txt'")); !slices.Equal(got, []string{"my note.txt"}) {
		t.Errorf("%q", got)
	}
}

// TestAProgramThatFailsIsNotRightByItsOutput: the exit code of a program counts, also when it printed the right answer first.
func TestAProgramThatFailsIsNotRightByItsOutput(t *testing.T) {
	for _, rules := range []string{"strict-spaces", ""} {
		t.Setenv("UNTILDONE_WITHOUT", rules)
		for program, right := range map[string]bool{"echo one": true, "printf one": true, "echo one; exit 3": false, "exit 3": false, "echo two": false} {
			w := planner(t, "")
			fill(t, w, map[string]string{"x.sh": program + "\n", "a.in": "", "a.out": "one\n"})
			if code, out := w.space.Prove(sameAs("bash x.sh a.in", "a.out"), 30, false); (code == 0) != right {
				t.Errorf("without %q, %q: exit %d\n%s", rules, program, code, out)
			}
		}
	}
}

const (
	firstExample  = "`bash x.sh a.in` prints what is in a.out"
	secondExample = "`bash x.sh b.in` prints what is in b.out"
)

func twoExamples() string {
	return sameAs("bash x.sh a.in", "a.out") + " && " + sameAs("bash x.sh b.in", "b.out")
}

// TestTheStrictExampleThatFailedIsTheOneInWords: the parts of a comparison run side by side, and their lines come in any order.
func TestTheStrictExampleThatFailedIsTheOneInWords(t *testing.T) {
	const tidy = "sed -e 's/[[:space:]]*$//' -e '/^$/d'\n"
	early := func(x string) string { // the answer is read first
		return "++ cat " + x + ".out\n++ echo\n++ " + tidy + "+ diff - /dev/fd/63\n+ " + tidy + "+ bash x.sh " + x + ".in\n+ echo\n"
	}
	late := func(x string) string { // and last
		return "+ bash x.sh " + x + ".in\n+ " + tidy + "+ echo\n+ diff - /dev/fd/63\n++ " + tidy + "++ cat " + x + ".out\n++ echo\n"
	}
	one, two := sameAs("bash x.sh a.in", "a.out"), twoExamples()
	for _, c := range []struct {
		name, check, trace string
		want               []string
	}{
		{"the first failed, its answer read first", two, early("a"), []string{firstExample}},
		{"the first failed, its answer read last", two, late("a"), []string{firstExample}},
		{"the second failed", two, early("a") + early("b"), []string{secondExample}},
		{"the second failed, its answer read last", two, early("a") + late("b"), []string{secondExample}},
		{"the second failed, both read last", two, late("a") + late("b"), []string{secondExample}},
		{"a later command failed", two + " && test -s y", early("a") + early("b") + "+ test -s y\n", nil},
		{"a later command failed, the answers read last", two + " && test -s y", late("a") + late("b") + "+ test -s y\n", nil},
		{"a later diff of two files failed", one + " && diff c a.out", early("a") + "+ diff c a.out\n", nil},
		{"an earlier command failed", "test -s x.sh && " + two, "+ test -s x.sh\n", nil},
		{"with stdin, which the trace does not have", sameAs("bash x.sh < a.in", "a.out"), "++ cat a.out\n+ bash x.sh\n", []string{"`bash x.sh < a.in` prints what is in a.out"}},
		{"a name with a space", sameAs("bash x.sh 'my a.in'", "'my a.out'"), "++ cat 'my a.out'\n+ bash x.sh 'my a.in'\n", []string{"`bash x.sh 'my a.in'` prints what is in 'my a.out'"}},
		{"no trace: a check of one command", one, "", []string{firstExample}},
		{"no trace: nothing says which of the two", two, "", []string{firstExample, secondExample}},
	} {
		if got := failedExamples(c.check, c.trace); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// TestAnExampleWithAnotherLetterIsFound: a name that Quote puts in quotes and bash does not need to.
func TestAnExampleWithAnotherLetterIsFound(t *testing.T) {
	// The check has `bash x.sh 'é.in'`, the trace `+ bash x.sh é.in`. When that line comes after "++ cat é.out", it is taken for
	// another command, and no example is named. The same with 'a~b.in' and 'a#b.in'.
	check := sameAs("bash x.sh 'é.in'", "'é.out'")
	if got := failedExamples(check, "+ diff - /dev/fd/63\n++ cat é.out\n+ bash x.sh é.in\n"); len(got) != 1 {
		t.Errorf("%q", got)
	}
}

// realTraces runs a check many times in the way the harness does: the order of the lines is not the same in each run. The program
// prints its input, so the inputs say which example fails.
func realTraces(t *testing.T, check string, files map[string]string, see func(trace string)) {
	t.Helper()
	w := planner(t, "")
	fill(t, w, map[string]string{"x.sh": "cat \"$1\"\n", "a.out": "one\n", "b.out": "two\n"})
	fill(t, w, files)
	for range 40 {
		code, _, trace := w.space.Traced(check, 30)
		if code != 1 || !strings.Contains(trace, "+ ") {
			t.Fatalf("exit %d, trace:\n%s", code, trace)
		}
		if see(trace); t.Failed() {
			return
		}
	}
}

// TestTheTraceOfARealCheckSaysWhichExampleFailed, so that the traces above do not rest on what somebody thinks a trace looks like.
// Told that both examples are to be made right, a small model changes what works.
func TestTheTraceOfARealCheckSaysWhichExampleFailed(t *testing.T) {
	for _, c := range []struct {
		name, after, a, b string
		want              []string
	}{
		{"the first fails", "", "wrong\n", "two\n", []string{firstExample}},
		{"the second fails", "", "one\n", "wrong\n", []string{secondExample}},
		{"both pass, and the command after them fails", " && test -s nothere", "one\n", "two\n", nil},
	} {
		check := twoExamples() + c.after
		realTraces(t, check, map[string]string{"a.in": c.a, "b.in": c.b}, func(trace string) {
			if got := failedExamples(check, trace); !slices.Equal(got, c.want) {
				t.Errorf("%s: %q\n%s", c.name, got, trace)
			}
		})
	}
}

func TestTheLastCommandOfTheFirstLevel(t *testing.T) {
	for _, c := range []struct{ name, ran, want string }{
		{"lines of a <( ) at the end", "+ a|+ diff - x|++ cat y|++ echo", "+ a|+ diff - x"},
		{"deeper ones too", "+ a|++ b|+++ c", "+ a"},
		{"in the middle they stay", "+ a|++ b|+ c", "+ a|++ b|+ c"},
		{"nothing of the first level: nothing better to show", "++ a|++ b", "++ a|++ b"},
		{"nothing", "", ""},
	} {
		ran := strings.FieldsFunc(c.ran, func(r rune) bool { return r == '|' })
		if got := strings.Join(firstLevelLast(ran), "|"); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// TestTheCommandThatFailedIsNoEcho: "the last one is the one that failed" pointed at `++ echo`, which cannot fail.
func TestTheCommandThatFailedIsNoEcho(t *testing.T) {
	realTraces(t, twoExamples(), map[string]string{"a.in": "one\n", "b.in": "wrong\n"}, func(trace string) {
		lines := strings.Split(strings.TrimSpace(failedCommand(twoExamples(), trace)), "\n")
		if last := lines[len(lines)-1]; len(lines) < 3 || !strings.HasPrefix(last, "+ ") {
			t.Errorf("%q\nof the trace\n%s", lines, trace)
		}
	})
}

// TestTheComparisonThatFailedStandsLast, with the program that it is about: the parts of a pipe are traced in any order. `+ echo` stood last in
// 469 of 1160 such messages to a real model, and the program was not among the five commands that were shown.
func TestTheComparisonThatFailedStandsLast(t *testing.T) {
	want := func(trace, got, program string) {
		t.Helper()
		lines := strings.Split(strings.TrimSpace(got), "\n")
		if last := lines[len(lines)-1]; !strings.HasPrefix(last, "+ diff - ") || !slices.Contains(lines, program) || strings.Contains(got, "+ echo") {
			t.Errorf("%s\nof the trace\n%s", got, trace)
		}
	}
	realTraces(t, twoExamples(), map[string]string{"a.in": "one\n", "b.in": "wrong\n"}, func(trace string) {
		want(trace, failedCommand(twoExamples(), trace), "+ bash x.sh b.in")
	})
	plain := "bash x.sh a.in | diff - a.out"
	for _, trace := range []string{"+ bash x.sh a.in\n+ diff - a.out\n", "+ diff - a.out\n+ bash x.sh a.in\n"} {
		want(trace, failedCommand(plain, trace), "+ bash x.sh a.in")
	}
	for check, trace := range map[string]string{ // what comes after a comparison that passed
		twoExamples() + " && test -s y": "+ bash x.sh b.in\n+ diff - /dev/fd/63\n++ cat b.out\n+ echo\n+ test -s y\n",
		plain + " && test -s y":         "+ bash x.sh a.in\n+ diff - a.out\n+ test -s y\n",
	} {
		if got := failedCommand(check, trace); !strings.HasSuffix(got, "\n+ test -s y") {
			t.Errorf("%s: %s", check, got)
		}
	}
}

// TestAStrictComparisonInWords: "1c1" and "<" say nothing to a small model, in this form as little as in the older ones.
func TestAStrictComparisonInWords(t *testing.T) {
	check := sameAs("python3 x.py a.in", "a.out")
	for program, want := range map[string]string{"": "NOTHING was printed", "print('two')": "are wrong", "print('one\\nmore')": "are too much", "print('one')": ""} {
		w := planner(t, "")
		fill(t, w, map[string]string{"x.py": program + "\n", "a.in": "", "a.out": "one\n"})
		_, out := w.space.Prove(check, 30, false)
		if got := inWords(check, out); want == "" && got != "" || !strings.Contains(got, want) {
			t.Errorf("%q: %q, want %q\n%s", program, got, want, out)
		}
	}
}

// TestWrongSpacesAreShown: a small model that reads "< a  b" above "> a	b" sees the same line twice.
func TestWrongSpacesAreShown(t *testing.T) {
	const other = "\nThe letters are right; they are on other lines than they must be."
	shows := func(got, want string) string {
		return "\nThe letters are right; only the white space is wrong. With · for a space and → for a tab, the program printed\n" + got + "\nand it must be\n" + want
	}
	for _, c := range []struct{ name, output, want string }{
		{"a tab for two spaces", "1c1\n< a\tb\n---\n> a  b\n", shows("a→b", "a··b")},
		{"a blank line in the hunk", "1,2c1\n< a\tb\n< \n---\n> a  b\n", shows("a→b", "a··b")},
		{"the first line that differs", "1,2c1,2\n< same\n< a\tb\n---\n> same\n> a  b\n", shows("a→b", "a··b")},
		{"glued words", "1c1\n< REDFOX\n---\n> RED FOX\n", shows("REDFOX", "RED·FOX")},
		{"different letters", "1c1\n< a\tb\n---\n> a  c\n", ""},
		{"the same letters on two lines", "1c1,2\n< a b\n---\n> a\n> b\n", other},
		{"words on the line of a neighbour", "1,2c1,2\n< a b\n< c\n---\n> a\n> b c\n", other}, // "a b" and "a" are no pair to compare
		{"a pair after lines that are no pair", "1,3c1,3\n< a b\n< c\n< d\te\n---\n> a\n> b c\n> d  e\n", shows("d→e", "d··e")},
		{"a form feed inside a line", "1c1\n< a b\fX\n---\n> a  b\n", ""}, // it ends no line: the X is printed too much
		{"nothing printed", "0a1\n> a  b\n", ""},
		{"only a blank line printed", "1c1\n< \n---\n> a  b\n", ""},
		{"too much printed", "2d1\n< a  b\n", ""},
		{"no diff", "Traceback", ""},
		{"", "", ""},
	} {
		if got := onlySpaces(c.output); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	t.Setenv("UNTILDONE_WITHOUT", "strict-spaces")
	if got := onlySpaces("1c1\n< a\tb\n---\n> a  b\n"); got != "" {
		t.Errorf("spaces do not count without the rule, so they are not blamed: %q", got)
	}
}

func TestWhichFilesBelongTogether(t *testing.T) {
	const png = "\x89PNG\r\n\x1a\n\xff\xfe"
	long := strings.Repeat("a line of text\n", largeAnswer/15+1)
	for _, c := range []struct {
		name, goal string
		files      map[string]string
		want, old  []example // old: with the rule both-ways off
	}{
		{"an image and its text", "read samples/note.png as in samples/note.txt", map[string]string{"samples/note.png": png, "samples/note.txt": "hello\n"},
			[]example{{"samples/note.png", "samples/note.txt", false}}, []example{{"samples/note.png", "samples/note.txt", false}}},
		{"named by the folder", "the examples are in samples", map[string]string{"samples/a.in": "1\n", "samples/a.txt": "2\n"},
			[]example{{"samples/a.in", "samples/a.txt", false}}, []example{{"samples/a.in", "samples/a.txt", false}}},
		{"csv and json", "turn orders.csv into orders.json", map[string]string{"orders.csv": "a,b\n", "orders.json": "[]\n"},
			[]example{{"orders.csv", "orders.json", true}}, []example{{"orders.json", "orders.csv", false}}},
		{"md and html", "turn page.md into page.html", map[string]string{"page.md": "# a\n", "page.html": "<h1>a</h1>\n"},
			[]example{{"page.html", "page.md", true}}, []example{{"page.html", "page.md", false}}},
		// only one of the two can be printed: it is the answer, whatever its ending
		{"an image and its json", "note.png gives note.json", map[string]string{"note.png": png, "note.json": "{}\n"},
			[]example{{"note.png", "note.json", false}}, []example{{"note.png", "note.json", false}}},
		{"an ending that was no answer before", "note.png gives note.html", map[string]string{"note.png": png, "note.html": "<p>\n"},
			[]example{{"note.png", "note.html", false}}, nil},
		// .txt tells nothing: notes.txt goes into as many programs as come out of them
		{"csv and txt", "a.csv and a.txt", map[string]string{"a.csv": "1\n", "a.txt": "2\n"},
			[]example{{"a.csv", "a.txt", true}}, []example{{"a.csv", "a.txt", false}}},
		{"txt and json", "notes.txt and notes.json", map[string]string{"notes.txt": "1\n", "notes.json": "2\n"},
			[]example{{"notes.json", "notes.txt", true}}, []example{{"notes.json", "notes.txt", false}}},
		{"an answer by its ending", "a.csv and a.expected", map[string]string{"a.csv": "1\n", "a.expected": "2\n"},
			[]example{{"a.csv", "a.expected", false}}, []example{{"a.csv", "a.expected", false}}},
		// how long a file is says nothing of the direction
		{"a long answer", "a.in and a.out", map[string]string{"a.in": "1\n", "a.out": long}, nil, nil},
		{"a long input", "a.in and a.out", map[string]string{"a.in": long, "a.out": "1\n"},
			[]example{{"a.in", "a.out", false}}, []example{{"a.in", "a.out", false}}},
		{"an image and a long text", "a.png and a.txt", map[string]string{"a.png": png, "a.txt": long}, nil, nil},
		{"either, and one is long", "orders.csv and orders.json", map[string]string{"orders.csv": "1\n", "orders.json": long},
			nil, []example{{"orders.json", "orders.csv", false}}},
		{"either, and the other is long", "orders.csv and orders.json", map[string]string{"orders.csv": long, "orders.json": "1\n"}, nil, nil},
		{"two that are no text", "a.png and a.jpg", map[string]string{"a.png": png, "a.jpg": png}, nil, nil},
		{"a program and a text", "x.py and x.txt", map[string]string{"x.py": "print(1)\n", "x.txt": "1\n"}, nil, nil},
		{"three with one name", "a.in, a.txt and a.json", map[string]string{"a.in": "1\n", "a.txt": "2\n", "a.json": "3\n"}, nil, nil},
		{"files that the goal does not speak of", "write a clock", map[string]string{"samples/a.in": "1\n", "samples/a.txt": "2\n"}, nil, nil},
		{"one of them is not spoken of", "read a.in", map[string]string{"a.in": "1\n", "a.txt": "2\n"}, nil, nil},
		{"an empty answer", "a.png and a.txt", map[string]string{"a.png": png, "a.txt": ""}, nil, nil},
	} {
		w := planner(t, c.goal)
		fill(t, w, c.files)
		t.Setenv("UNTILDONE_WITHOUT", "")
		if got := w.allPairs(); !slices.Equal(got, c.want) {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
		t.Setenv("UNTILDONE_WITHOUT", "both-ways")
		if got := w.allPairs(); !slices.Equal(got, c.old) {
			t.Errorf("%s, without both-ways: %+v, want %+v", c.name, got, c.old)
		}
	}
}

// TestFilesWithoutANameAreNoPair: .env and .gitignore have nothing before the ending that could be the same.
func TestFilesWithoutANameAreNoPair(t *testing.T) {
	// The stem of .env is "", and filepath.Base("") is ".", never "": the condition that should leave them out is never true.
	for _, folder := range []string{"", "conf/"} {
		w := planner(t, "the settings are in "+folder+".env, and "+folder+".gitignore leaves it out")
		fill(t, w, map[string]string{folder + ".env": "A=1\n", folder + ".gitignore": ".env\n"})
		if got := w.allPairs(); len(got) != 0 {
			t.Errorf("%q: %+v", folder, got)
		}
	}
}

// TestWhatAStepMadeIsNoExample: a program that writes orders.json next to orders.csv would make its own truth.
func TestWhatAStepMadeIsNoExample(t *testing.T) {
	w := planner(t, "turn orders.csv into orders.json")
	fill(t, w, map[string]string{"orders.csv": "a,b\n", "orders.json": "[]\n"})
	w.state.Steps = []*task.Step{{ID: 1, Creates: []string{"orders.json"}}}
	if got := w.allPairs(); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}

// soundPlanner is a worker with a journal: what is left out of a plan is told there.
func soundPlanner(t *testing.T) *Worker {
	t.Helper()
	w := planner(t, "Write columns.py that lines up columns, with a Makefile. The folder examples shows what goes in and comes out. "+
		"The files data/orders.csv and data/orders.json belong together.")
	fill(t, w, map[string]string{"examples/prices.in": "a,1\n", "examples/prices.out": "a  1\n", "data/orders.csv": "a,b\n", "data/orders.json": "[]\n",
		"static/main.css": "p {}\n", "one/same.css": "p {}\n", "two/same.css": "p {}\n"})
	store, err := task.Open(w.space.Root)
	if err != nil {
		t.Fatal(err)
	}
	w.store = store
	return w
}

func steps(keys ...string) (out []part) {
	for _, key := range keys {
		out = append(out, part{key: key, do: "Write " + key + ": what the task asks for"})
	}
	return out
}

func TestAPlanLeavesOutWhatIsNoStep(t *testing.T) {
	w := soundPlanner(t)
	left := steps("find command", "output file", "FILES NOW")
	for _, step := range left {
		if got := w.sound([]part{step}, map[string]bool{}); len(got) != 0 {
			t.Errorf("%s stayed: %+v", step.key, got)
		}
	}
	// A single word may be a file (Dockerfile), named in the task or not. A step without a file has its words for a key.
	kept := append(steps("columns.py", "README.md", "Makefile", "Dockerfile", "LICENSE", "release notes.md"), part{key: "find command", do: "find command"})
	if got := w.sound(kept, map[string]bool{}); !slices.Equal(got, kept) {
		t.Errorf("%+v, want %+v", got, kept)
	}
	if got := w.sound(append(slices.Clone(left), kept...), map[string]bool{}); !slices.Equal(got, kept) {
		t.Errorf("among others: %+v", got)
	}
	fill(t, w, map[string]string{"output file": "x\n"})
	if got := w.sound(steps("output file"), map[string]bool{}); len(got) != 1 {
		t.Error("it is a file here, whatever it sounds like")
	}
	t.Setenv("UNTILDONE_WITHOUT", "sound-plan")
	left = append(left, steps("prices.in")...)
	if got := w.sound(left, map[string]bool{}); !slices.Equal(got, left) {
		t.Errorf("without the rule: %+v", got)
	}
}

// TestAStepThatNamesFilesOfTheUser stays as the model wrote it, with the files that it means: whether they are only read is asked later.
func TestAStepThatNamesFilesOfTheUser(t *testing.T) {
	w := soundPlanner(t)
	fill(t, w, map[string]string{"my notes.txt": "x\n", "docs/index.html": "<p>\n"})
	for key, given := range map[string]string{
		"examples/prices.out":               "examples/prices.out",
		"prices.in":                         "examples/prices.in",
		"./examples/prices.in":              "examples/prices.in",
		"data/orders.csv, data/orders.json": "data/orders.csv\ndata/orders.json",
		"prices.in prices.out":              "examples/prices.in\nexamples/prices.out",
		"index.html":                        "", // asked for at the top: not the docs/index.html that happens to be there
		"my notes.txt":                      "my notes.txt",
		"new notes.txt":                     "",
		"same.css":                          "", // in two folders, and nobody said which
		"columns.py":                        "",
		"examples/prices.out, columns.py":   "", // one of them is to be written
		"examples/nothere.in":               "",
		"other/prices.in":                   "", // a folder was named, and it is not there
	} {
		want := steps(key)
		want[0].given = given
		if got := w.sound(steps(key), map[string]bool{}); !slices.Equal(got, want) {
			t.Errorf("%+v, want %+v", got, want)
		}
	}
	fill(t, w, map[string]string{"main.css": "p {}\n"})
	if got := w.sound(steps("main.css"), map[string]bool{}); got[0].given != "main.css" {
		t.Errorf("the one that is here is meant, not the one in static: %+v", got)
	}
}

// TestAListIsAListInAnyOrder: "Makefile, columns.py" stays, so the other way round must stay too.
func TestAListIsAListInAnyOrder(t *testing.T) {
	// Only the end of the key is looked at: without an ending there, and with white space in the key, it is taken for words.
	w := soundPlanner(t)
	for _, key := range []string{"Makefile, columns.py", "columns.py, Makefile", "README.md, LICENSE"} {
		if got := w.sound(steps(key), map[string]bool{}); len(got) != 1 {
			t.Errorf("%s is left out", key)
		}
	}
}

// TestWhatIsLeftOutIsToldOnce: the plan is asked for twice, and both answers may name the same thing.
func TestWhatIsLeftOutIsToldOnce(t *testing.T) {
	w := soundPlanner(t)
	said := map[string]bool{}
	for range 2 {
		w.sound(steps("prices.in", "FILES NOW", "columns.py"), said)
	}
	journal, _ := os.ReadFile(filepath.Join(w.store.Dir, "journal.jsonl"))
	if strings.Count(string(journal), "\n") != 1 || !strings.Contains(string(journal), `"event": "not_a_file", "name": "FILES NOW"`) {
		t.Errorf("journal:\n%s", journal)
	}
}

// planOf plans with a model that gives these files as steps, and says of each file it is asked about what says tells. It gives the
// texts of the steps and the files that were asked about.
func planOf(t *testing.T, goal string, files map[string]string, keys []string, says func(n int, question string) string) (texts, about []string) {
	t.Helper()
	var rows []any
	for _, key := range keys {
		rows = append(rows, py.NewObject("asked", "a thing", "file", key, "do", "Write "+key+" as the task asks", "contains", []any{"hello"}))
	}
	n := 0
	w, _ := idle(t, nil, func(_ int, q *asked) answer {
		_, name, isAsked := strings.Cut(q.last, "\n\nThe file ")
		if !isAsked {
			return answer{text: py.Dumps(py.NewObject("steps", rows), false)}
		}
		name, _, _ = strings.Cut(name, " exists already. ")
		about = append(about, name)
		n++
		return answer{text: py.Dumps(py.NewObject("answer", says(n, name)), false)}
	})
	w.state.Goal = goal
	fill(t, w, files)
	w.Plan(true)
	for _, step := range w.state.Steps {
		texts = append(texts, step.Text)
	}
	return texts, about
}

// TestFilesThatAreOnlyReadGetNoStep, however the model named them. One "change" keeps the step.
func TestFilesThatAreOnlyReadGetNoStep(t *testing.T) {
	t.Setenv("UNTILDONE_WITHOUT", "truth-stays") // with that rule nobody asks
	files := map[string]string{"examples/prices.in": "a,1\n", "examples/prices.out": "a  1\n"}
	const program = "Write columns.py as the task asks"
	for _, c := range []struct {
		name, key string
		says      func(int, string) string
		want      []string
	}{
		{"without its folder", "prices.in", func(int, string) string { return "read" }, []string{program}},
		{"a list", "prices.in, prices.out", func(int, string) string { return "read" }, []string{program}},
		{"one is changed", "prices.in, prices.out", func(_ int, name string) string {
			if name == "examples/prices.out" {
				return "change"
			}
			return "read"
		}, []string{program, "Write prices.in, prices.out as the task asks"}},
		{"the second question says change", "prices.in", func(n int, _ string) string { return []string{"read", "change"}[(n+1)%2] }, []string{program, "Write prices.in as the task asks"}},
	} {
		got, about := planOf(t, "Line up the columns of a table. Examples are in examples.", files, []string{"columns.py", c.key}, c.says)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		if len(about) == 0 || slices.ContainsFunc(about, func(name string) bool { return files[name] == "" }) {
			t.Errorf("%s: asked about %q", c.name, about)
		}
	}
}

// TestAFolderWithASpaceIsAskedAboutWhole: the question names a file that is there.
func TestAFolderWithASpaceIsAskedAboutWhole(t *testing.T) {
	t.Setenv("UNTILDONE_WITHOUT", "truth-stays") // with that rule nobody asks
	// given has one path per line; cut at every white space, the question was about "my" and about "data/prices.in".
	_, about := planOf(t, "Line up the columns. Examples are in my data.", map[string]string{"my data/prices.in": "a,1\n", "my data/prices.out": "a  1\n"}, []string{"columns.py", "prices.in"}, func(int, string) string { return "read" })
	if !slices.Equal(about, []string{"my data/prices.in", "my data/prices.in"}) {
		t.Errorf("%q", about)
	}
}

// TestAPairThatGoesBothWaysIsAskedTwice: a wrong direction makes a check that no program can pass, and it is never given up.
func TestAPairThatGoesBothWaysIsAskedTwice(t *testing.T) {
	either := map[string]string{"orders.csv": "a,b\n", "orders.json": "[]\n"}
	fixed := map[string]string{"orders.in": "a,b\n", "orders.out": "[]\n"}
	for _, c := range []struct {
		name          string
		files         map[string]string
		command, file string
		want          string
		asked         int
	}{
		{"both agree", either, "python3 conv.py orders.csv", "orders.csv", sameAs("python3 conv.py orders.csv", "orders.json"), 2},
		{"both agree on the other way", either, "python3 conv.py < orders.json", "orders.json", sameAs("python3 conv.py < orders.json", "orders.csv"), 2},
		{"they disagree", either, "python3 conv.py orders.csv", "orders.json", "", 2},
		{"they disagree the other way", either, "python3 conv.py orders.json", "orders.csv", "", 2},
		{"the second says neither", either, "python3 conv.py orders.csv", "neither", "", 2},
		{"the first says neither", either, "neither", "orders.csv", "", 1},
		{"the names say it", fixed, "python3 conv.py < orders.in", "neither", sameAs("python3 conv.py < orders.in", "orders.out"), 1},
	} {
		w, model := idle(t, []task.Item{{Text: "Write conv.py that converts orders"}}, func(_ int, q *asked) answer {
			if strings.Contains(q.last, "Which of these two files does conv.py read") {
				return answer{text: py.Dumps(py.NewObject("file", c.file), false)}
			}
			return answer{text: py.Dumps(py.NewObject("command", c.command), false)}
		})
		w.state.Goal = "conv.py converts orders.csv, orders.json, orders.in, orders.out"
		fill(t, w, c.files)
		if got := w.exampleCheck(w.state.Steps[0]); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
		if len(model.requests) != c.asked {
			t.Errorf("%s: %d questions, want %d", c.name, len(model.requests), c.asked)
		}
	}
}

// TestTheTaskSaysWhichFileGoesIn, when it shows the command.
func TestTheTaskSaysWhichFileGoesIn(t *testing.T) {
	for _, c := range []struct {
		goal          string
		called, given bool
	}{
		{"`blood run md2html.blood -- FILE.md` prints the page as HTML.\npage.md and page.html are an example.", true, true},
		{"`blood run md2html.blood -- FILE` prints the page as HTML.\npage.md and page.html are an example.", true, false},
		{"`blood run back.blood -- FILE.html` prints markdown.\npage.md and page.html are an example.", true, false},
		{"`blood run same.blood -- A.md B.html` compares them.\npage.md and page.html are an example.", true, false},
		{"`blood run words.blood -- FILE.md` counts words. The manual is in page.md and page.html.", false, false},
		{"Write page.html from page.md, for example.", false, false},
	} {
		w, _ := idle(t, []task.Item{{Text: "Write a program"}}, func(int, *asked) answer { return answer{} })
		w.state.Goal = c.goal
		fill(t, w, map[string]string{"page.md": "# a\n", "page.html": "<h1>a</h1>\n"})
		if called, given := w.calledExample("page.md", "page.html"), w.givenTo("page.md", "page.html"); called != c.called || given != c.given {
			t.Errorf("%s: called an example %v, goes in %v", c.goal, called, given)
		}
	}
}

// TestRulesThatAreOff: a run whose name of a rule is misspelt would be a measurement of nothing.
func TestRulesThatAreOff(t *testing.T) {
	for _, c := range []struct {
		value        string
		off, unknown []string
	}{
		{"", nil, nil},
		{"sound-plan", []string{"sound-plan"}, nil},
		{"strict-spaces,closed", []string{"closed", "strict-spaces"}, nil}, // in the order of Rules, so that two journals can be compared
		{" both-ways ,, examples-stay both-ways", []string{"examples-stay", "both-ways"}, nil},
		{"sound,closed,Closed", []string{"closed"}, []string{"sound", "Closed"}}, // a part of a name is no name
		{strings.Join(Rules, ","), Rules, nil},
	} {
		t.Setenv("UNTILDONE_WITHOUT", c.value)
		if off, unknown := Without(); !slices.Equal(off, c.off) || !slices.Equal(unknown, c.unknown) {
			t.Errorf("%q: off %q, unknown %q", c.value, off, unknown)
		}
		for _, name := range Rules {
			if want := slices.Contains(c.off, name); ruleOff(name) != want {
				t.Errorf("%q: %s off %v, want %v", c.value, name, !want, want)
			}
		}
	}
}

// TestTheFileOfTheTaskGetsNoStep: the task lies in the project as TASK.md, and an 8B model planned to write it. A task that names
// the file itself keeps the step, and so does everything with the rule off.
func TestTheFileOfTheTaskGetsNoStep(t *testing.T) {
	files := map[string]string{"TASK.md": "Line up the columns of a table in columns.py\n"}
	for _, c := range []struct {
		name, goal, off, key string
		steps                int
	}{
		{"the task", "Line up the columns of a table in columns.py", "", "TASK.md", 1},
		{"in small letters", "Line up the columns of a table in columns.py", "", "task.md", 1},
		{"the task asks for it", "Write columns.py and put a list of what is left to do into TASK.md", "", "TASK.md", 2},
		{"another file", "Line up the columns of a table in columns.py", "", "docs/TASK.md", 2},
		{"the rule is off", "Line up the columns of a table in columns.py", "not-the-task", "TASK.md", 2},
	} {
		t.Setenv("UNTILDONE_WITHOUT", c.off)
		if got, _ := planOf(t, c.goal, files, []string{"columns.py", c.key}, func(int, string) string { return "change" }); len(got) != c.steps {
			t.Errorf("%s: %q, want %d steps", c.name, got, c.steps)
		}
	}
}

// `untildone plan` writes the examples of a person in the form that the worker knows, or not at all: then their files are guarded, and a
// step that speaks of such a file may still change it.
func TestTheExamplesOfAPlanAreKnownAndGuarded(t *testing.T) {
	for command, known := range map[string]bool{"python3 sum.py examples/step1-1.in": true, "python3 'my sum.py' < 'examples/a b.in'": true, "python3 hello.py": true,
		"python3 a.py | sort": false, "python3 a.py; ls": false, "cat a": false, "": false} {
		if _, got := Compare(command, "examples/step1-1.out"); got != known {
			t.Errorf("%q: %v", command, got)
		}
	}
	first, _ := Compare("python3 sum.py examples/step1-1.in", "examples/step1-1.out")
	second, _ := Compare("python3 b.py data/in.csv", "examples/b c.out")
	steps := []task.Item{{Text: "Write sum.py", Check: first}, {Text: "Write b.py", Check: second}}
	if got := Examples(steps); !slices.Equal(got, []string{"examples/step1-1.in", "examples/step1-1.out", "examples/b c.out"}) {
		t.Error(got)
	}
	steps = append(steps, task.Item{Text: "Add a line to examples/step1-1.in"})
	if got := Examples(steps); slices.Contains(got, "examples/step1-1.in") {
		t.Error(got)
	}
}

// Real, with an 8B model: "the: 4" printed, "the 4" wanted, five lines; 19 versions later the colon was still there.
func TestWhereANearlyRightLineDiffers(t *testing.T) {
	colon := "1,5c1,5\n< the: 4\n< cat: 2\n< and: 2\n< dog: 1\n< bird: 1\n---\n> the 4\n> cat 2\n> and 2\n> dog 1\n> bird 1\n"
	for output, want := range map[string]string{
		colon:                       "`:` after `the` is too much: take it out. Look for the same in the other 4 wrong lines.",
		"1c1\n< a: 4\n---\n> a 4\n": "take it out.$",
		"1,2c1,2\n< a: 4\n< b: 2\n---\n> a 4\n> b 2\n": "take it out. Look for the same in the other wrong line.$",
		"1c1\n< total 12\n---\n> Total: 12\n":          "", // more than a few letters
		"2c2\n< Hello, ana\n---\n> Hello, Ana\n":       "after `Hello, ` it has `a` where `A` must be",
		"1c1\n< Hello Ana\n---\n> Hello Ana!\n":        "`!` is missing after `Hello Ana`",
		"1c1\n< - 12\n---\n> 12\n":                     "`- ` at the start of the line is too much",
		"1c1\n< a  b\n---\n> a b\n":                    "", // only white space: said elsewhere
		"1,2c1\n< the: 4\n< cat: 2\n---\n> the 4\n":    "", // a line too much
		"1c1\n< the: 4\n---\n> the 4\n3d2\n< more\n":   "", // a line too much, further down
		"1c1\n< the: 4\n---\n> the 4\n2a3\n> more\n":   "", // a line is missing
		"0a1,2\n> the 4\n> cat 2\n":                    "", // nothing was printed
		"1c1\n< zebra crossing\n---\n> the quick fox":  "", // two other lines
	} {
		got := whereItDiffers(output)
		if want == "" && got != "" || want != "" && !strings.Contains(got+"$", want) {
			t.Errorf("%q:\n%s\nwant: %s", output, got, want)
		}
	}
	if got := whereItDiffers(colon); !strings.Contains(got, "the program printed\nthe: 4\nand it must be\nthe 4\n") {
		t.Error(got)
	}
	t.Setenv("UNTILDONE_WITHOUT", "first-difference")
	if got := whereItDiffers(colon); got != "" {
		t.Error(got)
	}
}

func TestTheShortFormCountsInACheckOfThePerson(t *testing.T) {
	for check, want := range map[string][]compared{
		"bash add.sh | diff - add.out":                          {{"bash add.sh", "add.out"}}, // as a person writes it
		"python3 x.py a.in | diff -u - 'my a.out' && test -s y": {{"python3 x.py a.in", "'my a.out'"}},
		"bash a.sh | diff - a.out; bash b.sh | diff - b.out":    {{"bash a.sh", "a.out"}, {"bash b.sh", "b.out"}},
		"python3 x.py a.in | diff -wB - a.out":                  {{"python3 x.py a.in", "a.out"}},
		sameAs("python3 x.py a.in", "a.out"):                    {{"python3 x.py a.in", "a.out"}},
		"python3 x.py | sort | diff - a.out":                    nil,
		"python3 x.py | diff - <(sort a.out)":                   nil,
	} {
		if got := comparedIn(&task.Step{Check: check, CheckFrom: "user"}); !slices.Equal(got, want) {
			t.Errorf("%s\n%+v, want %+v", check, got, want)
		}
	}
	if got := comparedIn(&task.Step{Check: "python3 x.py | diff - saved.txt", CheckFrom: "model"}); len(got) > 0 {
		t.Errorf("a file that the model wrote is no example: %+v", got)
	}
}

func TestTheAnswerOfACaseKeepsWhatTheProgramPrintsAtTheEndOfALine(t *testing.T) {
	folder := t.TempDir()
	check := sameAsCase("rule-1.sh", "rule-1.out")
	write(filepath.Join(folder, "rule-1.sh"), "cat printed\n")
	write(filepath.Join(folder, "rule-1.out"), "note: \n\nc\n")
	for printed, want := range map[string]int{"note: \nc\n": 0, "note: \n  \nc": 0, "note:\nc\n": 1, "note: \nc \n": 1, "note: \n": 1} {
		write(filepath.Join(folder, "printed"), printed)
		if exit, out := shellExit(t, folder, check); exit != want {
			t.Errorf("%q: exit %d, want %d\n%s", printed, exit, want, out)
		}
	}
	if found := comparisons(check); !slices.Equal(found, []compared{{"bash rule-1.sh", "rule-1.out"}}) {
		t.Errorf("the comparison is not known: %q", found)
	}
}

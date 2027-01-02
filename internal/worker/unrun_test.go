package worker

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

func TestWhatNoCheckMadeTheProgramSayIsKnown(t *testing.T) {
	w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
	put := func(name, text string) { write(under(w.space.Root, name), text) }
	put("say.py", "import sys\n\ndef fail(text):\n    print(text)\n    sys.exit(1)\n\ndef quiet(db):\n    db.execute('no words for anybody')\n")
	put("main.py", `import sys
from say import fail, quiet
if len(sys.argv) < 2:
    sys.exit("how to use it")
if sys.argv[1] == "x":
    fail("error: no x")
if sys.argv[1] == "y":
    fail(
        "error: no y")
if sys.argv[1] == "z":
    print()
    print(3, end="z")
    quiet(None)
print("fine")
`)
	put("unused.py", "print('never')\n")
	put("test_main.py", "print('a test')\n")
	w.state.Steps = []*task.Step{
		{ID: 1, Status: "done", Check: "python3 main.py a"},
		{ID: 2, Status: "done", Check: `d=$(mktemp -d); cp *.py "$d"; (cd "$d"; ! python3 main.py y)`}, // in a copy of the project
	}
	places, known := w.notRun()
	want := []task.Place{{File: "main.py", Line: "4", Text: `sys.exit("how to use it")`}, {File: "main.py", Line: "6", Text: `fail("error: no x")`}}
	if !known || len(places) != 2 || places[0] != want[0] || places[1] != want[1] {
		t.Errorf("%v %+v", known, places)
	}
	w.noteUnrun() // it must be possible to write it down and to read it again
	if saved, _ := readStrict(w.store.Path); !strings.Contains(saved, `"line": "6"`) || len(w.state.Unrun) != 2 {
		t.Errorf("state.json has not kept it:\n%s", saved)
	}
	for name, check := range map[string]string{"no Python": "true", "a check that fails": "python3 main.py x", "without our helper": "python3 -I main.py a"} {
		w.state.Steps = []*task.Step{{ID: 1, Status: "done", Check: check}}
		if places, known := w.notRun(); known || len(places) > 0 {
			t.Errorf("%s: nothing is known, but it said %+v", name, places)
		}
	}
	// What one check runs is known, and what the other runs is not: it was said that nothing makes the program say "error: no x", and that check does.
	for _, check := range []string{"! PYTHONPATH=. python3 main.py x", "! python3 -I main.py x"} {
		w.state.Steps = []*task.Step{{ID: 1, Status: "done", Check: "python3 main.py a"}, {ID: 2, Status: "done", Check: check}}
		if places, known := w.notRun(); known || len(places) > 0 {
			t.Errorf("%s: it said %+v", check, places)
		}
	}
	w.state.Steps[1].Check = "python3 -m py_compile main.py && grep -q fine main.py" // it runs nothing of the project
	if _, known := w.notRun(); !known {
		t.Error("a check that only looks hides nothing")
	}
}

func TestACaseIsFilesAndListsOfWords(t *testing.T) {
	w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
	file := func(name, content string) any { return py.NewObject("name", name, "content", content) }
	give := func(files []any, commands ...any) string {
		return strings.Join(w.caseSteps(py.NewObject("files", files, "commands", commands), startOf("bash try.sh\n--- try.sh\npython3 a.py x")), "\n")
	}
	run := []any{"python3", "a.py", "Frank Herbert", "it's", "$HOME"}
	if got := give([]any{file("docs/a.txt", "x y"), file("b.txt", "")}, run, []any{"ls"}); got != "mkdir -p docs; printf '%s' 'x y\n' > docs/a.txt; printf '%s' '' > b.txt; "+
		`python3 a.py 'Frank Herbert' 'it'"'"'s' '$HOME'`+"\nls" {
		t.Errorf("%s", got)
	}
	if got := give([]any{file("docs", "a.txt"), file("docs/a.txt", "x")}, run[:2]); got != "mkdir -p docs; printf '%s' 'x\n' > docs/a.txt; python3 a.py" {
		t.Errorf("a folder is no file: %s", got)
	}
	for _, folder := range []string{"old", "src"} {
		must(os.Mkdir(under(w.space.Root, folder), 0o755))
	}
	write(under(w.space.Root, "old/b.txt"), "y")
	write(under(w.space.Root, "src/c.py"), "print(2)\n")
	if got := give([]any{file("old/a.txt", "x"), file("old/c.txt", "z"), file("src/d.txt", "x")}, run[:2]); got != "rm -rf old; mkdir -p old; printf '%s' 'x\n' > old/a.txt; "+
		"mkdir -p old; printf '%s' 'z\n' > old/c.txt; mkdir -p src; printf '%s' 'x\n' > src/d.txt; python3 a.py" {
		t.Errorf("a folder of the case holds only the files of the case, but a program in it stays: %s", got)
	}
	if got := give(nil, "echo a > b", run[:2]); got != "echo a > b\npython3 a.py" {
		t.Errorf("a line of a shell stays as it is: %s", got)
	}
	write(under(w.space.Root, "a.py"), "print(1)\n")
	if got := give(nil, []any{"folder", "red"}, []any{"a.py", "red"}, []any{"cat", "b.txt"}); got != "python3 a.py folder red\npython3 a.py red\ncat b.txt" {
		t.Errorf("words that start nothing get the start of the program: %s", got)
	}
	if got := give([]any{file("a.py", "print(2)"), file("b.txt", "x")}, run[:2]); got != "printf '%s' 'x\n' > b.txt; python3 a.py" {
		t.Errorf("the program stays as it is, and the case is kept: %s", got)
	}
	// real: taken apart in the wrong place, it printed its own quotes and made no file
	if got := give(nil, []any{"printf", "'%s'", "'travel: hotel\n' >", "skills.txt"}, run[:2]); got != "" {
		t.Errorf("a garbled command cannot be tried: %s", got)
	}
	t.Setenv("UNTILDONE_WITHOUT", "garbled-case")
	if got := give(nil, []any{"printf", "'%s'", "'travel: hotel\n' >", "skills.txt"}, run[:2]); got == "" {
		t.Error("the rule cannot be switched off")
	}
	t.Setenv("UNTILDONE_WITHOUT", "")
	for want, words := range map[string][]any{
		`python3 a.py 'say "x" >' b`:        {"python3", "a.py", `say "x" >`, "b"}, // a value of the program
		"printf %s 'a > b' ok":              {"printf", "%s", "a > b", "ok"},
		"printf %s '- a = 1\n' > b.txt":     {"printf", "%s", "- a = 1\n", ">", "b.txt"}, // real: the sign was printed, and a right program was called wrong
		"cat b.txt | sort":                  {"cat", "b.txt", "|", "sort"},
		"python3 a.py x > out.txt":          {"python3", "a.py", "x", ">", "out.txt"},
		"python3 a.py 1 '<' 2":              {"python3", "a.py", "1", "<", "2"}, // a value of the program
		"python3 a.py '|' b.txt":            {"python3", "a.py", "|", "b.txt"},
		"python3 a.py '>'":                  {"python3", "a.py", ">"},
		"python3 a.py 'a > b' '; rm b.txt'": {"python3", "a.py", "a > b", "; rm b.txt"},
	} {
		if got := give(nil, words); got != want {
			t.Errorf("a sign of the shell, or a value: %s, not %s", got, want)
		}
	}
	for want, words := range map[string][]any{ // the rule shell-words
		"python3 a.py add 'red fox'":              {"python3 a.py add 'red fox'"},
		"python3 a.py add x":                      {"python3 a.py add x 2>&1"},
		"python3 a.py 'python3 a.py x; rm b.txt'": {"python3 a.py x; rm b.txt"}, // more than a command
		"python3 a.py 'red fox'":                  {"red fox"},
		"python3 a.py x":                          {"python3", "a.py", "x", "2>&1"},
		"python3 a.py '2>&1' x":                   {"python3", "a.py", "2>&1", "x"}, // a value of the program
		"LANG=C TZ='a b' python3 a.py x":          {"LANG=C", "TZ=a b", "python3", "a.py", "x"},
		"python3 a.py A=1 b":                      {"A=1", "b"}, // values of the program
		"python3 a.py A=1":                        {"A=1"},
		"python3 a.py x A=1":                      {"python3", "a.py", "x", "A=1"},
		"printf 'a\n' > b.txt":                    {"printf", "a\n", ">b.txt"},
		"python3 a.py < b.txt":                    {"python3", "a.py", "<b.txt"},
		"python3 a.py '>5' '<b>' '>' '>=1.5'":     {"python3", "a.py", ">5", "<b>", ">", ">=1.5"},
	} {
		if got := give(nil, words); got != want {
			t.Errorf("what belongs to a shell, or a value: %s, not %s", got, want)
		}
	}
	for _, name := range []string{"../a.txt", "/tmp/a.txt", ".untildone/state.json", ".", ""} {
		if got := give([]any{file(name, "x")}, run); got != "" {
			t.Errorf("%q must not be written: %s", name, got)
		}
	}
}

// A file that Python runs is read as Python reads it: one saved with a BOM was left out without a word, and after a form feed the report
// quoted another line than the one it named.
func TestWhatNoCheckMadeTheProgramSayIsReadAsPythonReadsIt(t *testing.T) {
	w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
	putFiles(t, w, map[string]string{
		"main.py": "import sys\nimport say\nX = \"\"\"\f\"\"\"\nif sys.argv[1:] == ['x']:\n    print('no x')\n",
		"say.py":  "\ufeffimport sys\nif sys.argv[1:] == ['y']:\n    print('no y')\n",
	})
	w.state.Steps = []*task.Step{{ID: 1, Status: "done", Check: "python3 main.py"}}
	places, known := w.notRun()
	want := []task.Place{{File: "main.py", Line: "5", Text: "print('no x')"}, {File: "say.py", Line: "3", Text: "print('no y')"}}
	if !known || !slices.Equal(places, want) {
		t.Errorf("%v %+v", known, places)
	}
}

// The rule returned-messages: a program of several files hands its messages back and prints them in one place. A line that no check ran, with
// words that the task quotes, is named as the print of it would be.
func TestAMessageThatIsHandedBackAndThatNoCheckRanIsKnown(t *testing.T) {
	w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
	put := func(name, text string) { write(under(w.space.Root, name), text) }
	put("rules.py", `def give(name, book):
    """error: no member NAME"""
    if name == "x":
        return f"error: no member {name}"
    if book == "y":
        return ["error: not lent"]
    if book == "z":
        raise ValueError("error: no book %s" % book)
    if book == "q":
        return "SELECT id FROM books"
    return "returned"
`)
	put("main.py", `import sys, rules
print(rules.give("anna", "fine"))
`)
	w.state.Goal = "`give NAME BOOK` prints `returned`. Else `error: no member NAME`, `error: not lent` or `error: no book BOOK`."
	w.state.Steps = []*task.Step{{ID: 1, Status: "done", Check: "python3 main.py"}}
	places, known := w.notRun()
	want := []task.Place{{File: "rules.py", Line: "4", Text: `return f"error: no member {name}"`}, {File: "rules.py", Line: "6", Text: `return ["error: not lent"]`},
		{File: "rules.py", Line: "8", Text: `raise ValueError("error: no book %s" % book)`}}
	if !known || !slices.Equal(places, want) {
		t.Errorf("%v %+v", known, places)
	}
	t.Setenv("UNTILDONE_WITHOUT", "returned-messages")
	if places, known := w.notRun(); !known || len(places) != 0 {
		t.Errorf("without the rule: %v %+v", known, places)
	}
}

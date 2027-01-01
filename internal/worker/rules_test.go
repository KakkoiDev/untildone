package worker

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/tables"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// testdata/rules.json.bz2 is what the first version (in Python) answered; each row holds the arguments and then the result.
func rulesTable(t *testing.T) *py.Object { return readTable(t, "rules.json") }

func readTable(t *testing.T, name string) *py.Object {
	t.Helper()
	value, err := py.Loads(string(tables.Read(t, "testdata/"+name+".bz2")))
	if err != nil {
		t.Fatal(err)
	}
	return value.(*py.Object)
}

// project makes the folder that the table was made in.
func project(t *testing.T, table *py.Object) *workspace.Space {
	t.Helper()
	root := folder(t)
	files := table.Get("files").(*py.Object)
	for _, name := range files.Keys() {
		os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o777)
		os.WriteFile(filepath.Join(root, name), []byte(files.String(name)), 0o666)
	}
	for _, name := range strs(table.Get("folders")) {
		os.MkdirAll(filepath.Join(root, name), 0o777)
	}
	space := workspace.New(root, nil, 120)
	space.Protect(nil, []string{"src/*"})
	return space
}

// folder is a new one, without links in its path (the temporary folder of macOS is behind one).
func folder(t *testing.T) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return real
}

func strs(value any) []string {
	out := []string{}
	list, _ := value.([]any)
	for _, one := range list {
		out = append(out, one.(string))
	}
	return out
}

// testdata/steps.json.bz2: what a step says about files, in the folder of rules.json. The sentences of tests/cases/step_rules.json say
// whether that is right; these rows also hold what the step knew before, and names that nobody mentioned.
func TestStepRows(t *testing.T) {
	table := readTable(t, "steps.json")
	w := &Worker{space: project(t, rulesTable(t))}
	same := eachRow(t, table)
	same("may_go", func(r []any) []any { return []any{mayGo(r[0].(string), r[1].(string))} })
	same("to_delete", func(r []any) []any { return []any{append([]string{}, toDelete(r[0].(string))...)} })
	same("makes", func(r []any) []any {
		step := &task.Step{ID: 1, Text: r[0].(string), Folder: r[1].(*py.Object).String("folder")}
		if given := r[1].(*py.Object); given.Has("creates") {
			step.Creates = strs(given.Get("creates"))
		}
		named := w.named(step)
		made, needs := w.makes(step)
		return []any{named, made, needs, step.Folder}
	})
}

// eachRow compares the rows of a table, each with the arguments and then the result, with what the function answers.
func eachRow(t *testing.T, table *py.Object) func(string, func([]any) []any) {
	return func(name string, answer func(row []any) []any) {
		rows, _ := table.Get(name).([]any)
		if len(rows) == 0 {
			t.Errorf("%s: no cases", name)
		}
		for _, one := range rows {
			row := one.([]any)
			got := answer(row)
			if want := row[len(row)-len(got):]; py.Dumps(got, false) != py.Dumps(want, false) {
				t.Errorf("%s(%s)\n got %s\nwant %s", name, py.Dumps(row[:len(row)-len(got)], false), py.Dumps(got, false), py.Dumps(want, false))
			}
		}
		t.Log(name, len(rows))
	}
}

func TestRulesAsInPython(t *testing.T) {
	table := rulesTable(t)
	space := project(t, table)
	text := func(v any) string { return v.(string) }
	each := eachRow(t, table)
	each("digest", func(r []any) []any { return []any{digest(r[0].([]any)...)} })
	each("steady", func(r []any) []any { return []any{steady(text(r[0]))} })
	each("bare", func(r []any) []any { return []any{bare(text(r[0]))} })
	each("contains", func(r []any) []any { return []any{contains(text(r[0]), r[1])} })
	each("wants_gone", func(r []any) []any { return []any{wantsGone(text(r[0]), space.Root)} })
	each("searched", func(r []any) []any { return []any{searched(text(r[0]))} })
	each("plainly", func(r []any) []any {
		words, aim := plainly(text(r[0]), space.Root)
		said := py.NewObject()
		if aim.Gone != "" {
			said.Set("gone", aim.Gone)
		} else if aim.File != "" {
			said.Set("file", aim.File)
			said.Set("text", aim.Text)
		}
		return []any{words, said}
	})
	each("judge", func(r []any) []any {
		defer os.Remove(filepath.Join(space.Root, "made.txt"))
		defer os.Remove(filepath.Join(space.Root, "made"))
		return []any{Judge(space, text(r[0]), 1, t.TempDir()).Useless}
	})
	each("planned", func(r []any) []any {
		out := []any{}
		for _, step := range planned(r[0]) {
			out = append(out, []any{step.key, step.do, step.check})
		}
		return []any{out}
	})
}

// TestJudgeWithTheShellOfThisSystem: what bash says differs between versions, what is concluded from it does not.
func TestJudgeWithTheShellOfThisSystem(t *testing.T) {
	space := project(t, rulesTable(t))
	for command, want := range map[string]string{"grep -q 'x a.txt": "unexpected EOF", "nosuchcommand x": "command not found", "./a.txt": "ermission denied", "bash nofile.sh": "", "./nofile.sh": "",
		"echo no | diff - <(echo 'usage: add.py FILE')": "", "echo no | diff - <(echo 'sh: command not found')": "", "grep --nosuch x a.txt | diff - a.txt": "sage: grep"} {
		got := Judge(space, command, 30, t.TempDir()).Useless
		if want == "" && got != "" || want != "" && !(strings.HasPrefix(got, "it cannot run: ") && strings.Contains(got, want)) {
			t.Errorf("%s: %q, want %q", command, got, want)
		}
	}
}

func TestJudgeWithMuchOutput(t *testing.T) {
	space := project(t, rulesTable(t))
	started := time.Now()
	if got := Judge(space, "head -c 60000 /dev/zero | tr '\\0' x; echo; echo usage: x; exit 1", 30, t.TempDir()).Useless; got != "it cannot run: usage: x" || time.Since(started) > 5*time.Second {
		t.Errorf("%s: %q", time.Since(started), got)
	}
	if got := Judge(space, "yes", 60, t.TempDir()).Useless; !strings.HasPrefix(got, "stopped: ") {
		t.Errorf("%q", got)
	}
}

func TestPlansThatAreNoPlans(t *testing.T) {
	for _, rows := range []any{nil, "Write a.txt", int64(3), py.NewObject("file", "a.txt"), []any{py.NewObject("do", nil), py.NewObject("do", []any{})}} {
		if got := planned(rows); len(got) > 0 {
			t.Errorf("planned(%v) = %v", rows, got)
		}
	}
}

func TestConversationAsInPython(t *testing.T) {
	for n, one := range rulesTable(t).Get("talk").([]any) {
		c := one.(*py.Object)
		brief := func(ledger []string, budget int) string {
			text := "brief " + py.Str(int64(budget)) + " "
			for i, line := range ledger {
				if i > 0 {
					text += " / "
				}
				text += line
			}
			return text
		}
		talk := newConversation("system system system system system ", brief, int(c.Get("ctx").(int64)), int(c.Get("reply").(int64)))
		want := c.Get("out").([]any)
		for i, one := range c.Get("script").([]any) {
			row := one.([]any)
			var packed any
			switch row[0] {
			case "add":
				talk.add(strs(row[1]), row[2].(string))
			case "learn":
				talk.learn(int(row[1].(int64)))
			case "compact":
				if p := talk.compact(row[1].(bool)); p != nil {
					packed = []any{p.before, p.after, p.keptTurns}
				}
			}
			got := py.Dumps([]any{packed, talk.size(), talk.budget(), talk.ratio, digest(py.Dumps(talk.messages(), true))}, true)
			if got != py.Dumps(want[i], true) {
				t.Fatalf("conversation %d, step %d %v:\n got %s\nwant %s", n, i, row[0], got, py.Dumps(want[i], true))
			}
		}
	}
}

func TestPathsAsInPathlib(t *testing.T) {
	for name, want := range map[string][]string{"": nil, ".": nil, "./a//b/": {"a", "b"}, "/a/./b": {"/", "a", "b"}, "../x": {"..", "x"}} {
		if got := pathParts(name); !reflect.DeepEqual(got, want) {
			t.Errorf("pathParts(%q) = %q", name, got)
		}
	}
	for name, want := range map[string]string{"a.txt": ".txt", ".bashrc": "", "a.": "", "a.b.c": ".c", "..": "", "": ""} {
		if got := suffix(name); got != want {
			t.Errorf("suffix(%q) = %q", name, got)
		}
	}
	if got := unique([]string{"b", "a", "b"}); !slices.Equal(got, []string{"b", "a"}) {
		t.Error(got)
	}
}

func TestOnlyWholeCommandsAreRunAgain(t *testing.T) {
	for check, want := range map[string][]string{
		"test -s a.b && if test -e p.b; then x check; else ! { x run a.b < /dev/null 2>&1 || true; } | grep -E '^r'; fi": {"{ x run a.b < /dev/null 2>&1 || true; }"},
		"if ./a | grep -q x; then echo y; fi":                 {"./a"},
		"for i in 1 2; do ./a $i | grep -q x || exit 1; done": {"./a $i"},
		"(cd b; ./a) | grep -q x":                             {"(cd b; ./a)"},
		"for i in 1 2; do ./a $i; done | grep -q x":           {"for i in 1 2; do ./a $i; done"},
		"python3 a.py; ./b | grep -q x":                       {"./b"},
		"( ./a b | grep -q x ) && true":                       {"./a b"},
	} {
		if got := searched(check); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", check, got, want)
		}
	}
}

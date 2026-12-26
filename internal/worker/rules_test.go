package worker

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// testdata/rules.json is what worker.py answered (testdata/rules.py); each row holds the arguments and then the result.
func rulesTable(t *testing.T) *py.Object {
	t.Helper()
	raw, err := os.ReadFile("testdata/rules.json")
	if err != nil {
		t.Fatal(err)
	}
	value, err := py.Loads(string(raw))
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

func TestRulesAsInPython(t *testing.T) {
	table := rulesTable(t)
	space := project(t, table)
	w := &Worker{space: space}
	text := func(v any) string { return v.(string) }
	cases := 0
	each := func(name string, answer func(row []any) []any) {
		rows := table.Get(name).([]any)
		if len(rows) == 0 {
			t.Errorf("%s: no cases", name)
		}
		for _, one := range rows {
			row := one.([]any)
			got := answer(row)
			if want := row[len(row)-len(got):]; py.Dumps(got, false) != py.Dumps(want, false) {
				t.Errorf("%s(%s)\n got %s\nwant %s", name, py.Dumps(row[:len(row)-len(got)], false), py.Dumps(got, false), py.Dumps(want, false))
			}
			cases++
		}
	}
	each("digest", func(r []any) []any { return []any{digest(r[0].([]any)...)} })
	each("steady", func(r []any) []any { return []any{steady(text(r[0]))} })
	each("bare", func(r []any) []any { return []any{bare(text(r[0]))} })
	each("contains", func(r []any) []any { return []any{contains(text(r[0]), r[1])} })
	each("may_go", func(r []any) []any { return []any{mayGo(text(r[0]), text(r[1]))} })
	each("to_delete", func(r []any) []any { return []any{toDelete(text(r[0]))} })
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
		return []any{Judge(space, text(r[0]), 1)}
	})
	each("makes", func(r []any) []any {
		step := &task.Step{ID: 1, Text: text(r[0]), Folder: r[1].(*py.Object).String("folder")}
		if given := r[1].(*py.Object); given.Has("creates") {
			step.Creates = strs(given.Get("creates"))
		}
		named := w.named(step)
		made, needs := w.makes(step)
		return []any{named, made, needs, step.Folder}
	})
	each("planned", func(r []any) []any {
		out := []any{}
		for _, step := range planned(r[0]) {
			out = append(out, []any{step.key, step.do, step.check})
		}
		return []any{out}
	})
	t.Logf("%d cases", cases)
}

// TestJudgeWithTheShellOfThisSystem: what bash says differs between versions, what is concluded from it does not.
func TestJudgeWithTheShellOfThisSystem(t *testing.T) {
	space := project(t, rulesTable(t))
	for command, want := range map[string]string{"grep -q 'x a.txt": "unexpected EOF", "nosuchcommand x": "command not found", "./a.txt": "ermission denied", "bash nofile.sh": "", "./nofile.sh": ""} {
		got := Judge(space, command, 30)
		if want == "" && got != "" || want != "" && !(strings.HasPrefix(got, "it cannot run: ") && strings.Contains(got, want)) {
			t.Errorf("%s: %q, want %q", command, got, want)
		}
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

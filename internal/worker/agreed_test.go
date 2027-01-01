package worker

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/actions"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

func putFiles(t *testing.T, w *Worker, files map[string]string) {
	t.Helper()
	for name, text := range files {
		path := filepath.Join(w.space.Root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTheTaskSaysWhatIsPrintedForACommand(t *testing.T) {
	files := map[string]string{"try.sh": "python3 count.py a.txt\n", "try.out": "3\n", "other.sh": "echo hi\n", "data/a.txt": "x\n", "wanted/all.txt": "1\n", "wanted/first.txt": "1\n",
		"in/a.md": "a\n", "right/a.html": "a\n", "right/b/c.html": "c\n"}
	for _, c := range []struct {
		name, goal string
		want       []string // the command and the answer of each comparison
	}{
		{"a script", "Write count.py. try.out is what is printed for `bash try.sh`.", []string{"bash try.sh", "try.out"}},
		{"a script that does not start it", "Write count.py. try.out is what is printed for `bash other.sh`.", nil},
		{"files in a folder", "Write count.py. The folder wanted has what is printed for data: all.txt for `python3 count.py data`, first.txt for `python3 count.py data 1`, and more.",
			[]string{"python3 count.py data", "wanted/all.txt", "python3 count.py data 1", "wanted/first.txt"}},
		{"the other way round", "Write count.py. `python3 count.py data` must print what is in wanted/all.txt.", []string{"python3 count.py data", "wanted/all.txt"}},
		{"a pattern", "Write count.py. It prints lines. wanted/all.txt for `python3 count.py FOLDER`.", nil},
		{"through cat", "Write count.py. `try.out` is what is printed for `cat data/a.txt | python3 count.py`.", []string{"python3 count.py < data/a.txt", "try.out"}},
		{"python", "Write count.py. try.out is what is printed for `python count.py data`.", []string{"python3 count.py data", "try.out"}},
		{"by its own name", "Write count.py. try.out is what is printed for `./count.py data`.", []string{"./count.py data", "try.out"}},
		{"another one by its own name", "Write count.py. try.out is what is printed for `./other.py data`.", nil},
		{"a module", "Write count.py. try.out is what is printed for `python3 -m count data`.", []string{"python3 -m count data", "try.out"}},
		{"another module", "Write count.py. try.out is what is printed for `python3 -m http.server`.", nil},
		{"signs in quotes", "Write count.py. try.out is what is printed for `python3 count.py ';|' \"a & b\" data`.", []string{"python3 count.py ';|' \"a & b\" data", "try.out"}},
		{"a command in quotes", "Write count.py. try.out is what is printed for `python3 count.py \"$(rm x)\" data`.", nil},
		{"behind a quote", "Write count.py. try.out is what is printed for `python3 count.py 'a' ; rm 'x'`.", nil},
		{"outside", "Write count.py. try.out is what is printed for `python3 count.py /etc/hosts`.", nil},
		{"more than a command", "Write count.py. try.out is what is printed for `python3 count.py data; rm x`.", nil},
		{"not there", "Write count.py. gone.out is what is printed for `bash try.sh`.", nil},
		{"a folder", "Write count.py. The folder in is an example, and the folder right has the pages that `python3 count.py in out` writes into the folder out.",
			[]string{"python3 count.py in out", "right"}},
		{"a word that is no folder", "Write count.py. The folder in is an example for `python3 count.py in stock`, see the folder right.", nil},
		{"two folders", "Write count.py. The folders right and wanted are examples of what `python3 count.py in out` writes into out.", nil},
	} {
		w, _ := idle(t, []task.Item{{Text: "Write count.py"}}, func(int, *asked) answer { return answer{} })
		putFiles(t, w, files)
		w.state.Goal = c.goal
		check := w.saidCheck("count.py")
		var got []string
		for _, found := range comparisons(check) {
			got = append(got, found.command, found.answer)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %q from %q", c.name, got, check)
		}
	}
}

func TestAFolderIsComparedWhole(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Write make.py"}}, func(int, *asked) answer { return answer{} })
	putFiles(t, w, map[string]string{"in/a": "1\n", "right/a": "1\n", "out/old": "stale\n"})
	w.state.Goal = "Write make.py. The folder in is an example, and the folder right has what `python3 make.py in new` writes into the folder new."
	check := w.saidCheck("make.py")
	for _, c := range []struct {
		program string
		passes  bool
	}{
		{"import os; os.mkdir('new'); open('new/a','w').write('1\\n')", true},
		{"import os; os.mkdir('new'); open('new/a','w').write('2\\n')", false},
		{"import os; os.mkdir('new'); open('new/a','w').write('1\\n'); open('new/b','w').write('')", false},
		{"", false},
	} {
		putFiles(t, w, map[string]string{"make.py": c.program})
		if code, said := w.space.Prove(check, 20, false); (code == 0) != c.passes {
			t.Errorf("%q: %d %s", c.program, code, said)
		}
	}
}

func TestAnAgreementSaysSomethingOfEveryPart(t *testing.T) {
	files := []string{"a.py", "b.py"}
	offer := func(file, line string) any {
		return py.NewObject("file", file, "offers", []any{py.NewObject("line", line, "takes", "a text", "gives", "a list")})
	}
	whole := agreementOf(py.NewObject("data", "Lists of words", "parts", []any{offer("a.py", "1 def cut(text):"), offer("b.py", "class Tree")}), files)
	for _, want := range []string{"The data: Lists of words", "a.py\n  def cut(text)\n    takes: a text\n    gives: a list", "b.py\n  class Tree"} {
		if !strings.Contains(whole.text, want) {
			t.Errorf("no %q in %q", want, whole.text)
		}
	}
	if half := agreementOf(py.NewObject("data", "Lists", "parts", []any{offer("a.py", "def cut(text):"), offer("c.py", "def x()")}), files); half.text != "" {
		t.Errorf("half an agreement: %q", half.text)
	}
	if vague := agreementOf(py.NewObject("data", "Lists", "parts", []any{offer("a.py", "cutter"), offer("b.py", "class Tree")}), files); vague.text != "" {
		t.Errorf("a name alone is no agreement: %q", vague.text)
	}
	w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
	for text, passes := range map[string]bool{"def cut(text):\n    pass\n": true, "def cutter():\n    pass\n": false, "    def cut(self): pass\n": false} {
		putFiles(t, w, map[string]string{"a.py": text})
		if code, _ := w.space.Prove("true"+whole.defines("a.py"), 20, false); (code == 0) != passes {
			t.Errorf("%q: %d", text, code)
		}
	}
}

// A method stands in its class, with spaces in front of it: looked for at the beginning of a line, no right file had it.
func TestAMethodThatWasAgreedOnIsFoundInItsClass(t *testing.T) {
	offers := []any{py.NewObject("line", "class Parser:", "takes", "a", "gives", "b"), py.NewObject("line", "def parse(self):", "takes", "a", "gives", "b"), py.NewObject("line", "def run(tree):", "takes", "a", "gives", "b")}
	agreed := agreementOf(py.NewObject("data", "A tree", "parts", []any{py.NewObject("file", "a.py", "offers", offers)}), []string{"a.py"})
	w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
	for text, passes := range map[string]bool{
		"class Parser:\n    def parse(self):\n        pass\n\ndef run(tree):\n    pass\n":         true,
		"class Parser:\n    def parsed(self):\n        pass\n\ndef run(tree):\n    pass\n":        false,
		"class Parser:\n    def parse(self):\n        pass\n\n    def run(tree):\n        pass\n": false,
	} {
		putFiles(t, w, map[string]string{"a.py": text})
		if code, _ := w.space.Prove("true"+agreed.defines("a.py"), 20, false); (code == 0) != passes {
			t.Errorf("%q: %d", text, code)
		}
	}
}

func TestAPartIsNotCalledLikeAModuleOfAnOldPython(t *testing.T) {
	const old = "/usr/bin/python3" // 3.9 on a Mac: it has no list of its modules
	bin := t.TempDir()
	if _, err := os.Stat(old); err != nil || os.Symlink(old, bin+"/python3") != nil {
		t.Skip("there is none")
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	TestAPartIsNotCalledLikeAModuleOfPython(t)
}

func TestAPartIsNotCalledLikeAModuleOfPython(t *testing.T) {
	w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
	w.state.Goal = "`python3 mini.py FILE` runs FILE. token.py holds the tokens."
	steps := []part{{key: "ast.py", do: "Write ast.py: the tree"}, {key: "token.py", do: "Write token.py"}, {key: "tree.py", do: "Write tree.py: walks what ast.py has"}, {key: "mini.py", do: "Write mini.py"}}
	w.ownNames(steps, "mini.py")
	if steps[0].key != "mini_ast.py" || steps[0].do != "Write mini_ast.py: the tree" || steps[1].key != "token.py" || steps[2].do != "Write tree.py: walks what mini_ast.py has" {
		t.Errorf("%+v", steps)
	}
}

func TestTheEndOfAnotherToolCallIsNoName(t *testing.T) {
	for _, c := range []struct{ reply, field, want string }{
		{`{"tool":"read_file","path":"parser.py</arg_value></tool_call><tool_call>read_file"}`, "path", "parser.py"},
		{`{"tool":"run","command":"cat a.py</arg_value></tool_call>"}`, "command", "cat a.py"},
		{`{"tool":"write_file","path":"a.xml","content":"<tool_call>x</tool_call>"}`, "content", "<tool_call>x</tool_call>"},
	} {
		action, _ := actions.Parse(c.reply)
		if unleaked(action); action == nil || action.Get(c.field) != c.want {
			t.Errorf("%s: %v", c.reply, action)
		}
	}
}

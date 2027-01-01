package actions

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/tables"
)

// TestSameAsPython reads replies of every kind, put together by chance, and what the first version (in Python) made of them.
func TestSameAsPython(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3, which says whether the text of a .py file is whole")
	}
	lines, count := bufio.NewReader(bytes.NewReader(tables.Read(t, "testdata/cases.jsonl.bz2"))), map[string]int{}
	for {
		line, err := lines.ReadString('\n')
		if err == io.EOF {
			break
		}
		value, err := py.Loads(line)
		if err != nil {
			t.Fatal(err)
		}
		row := value.(*py.Object)
		flag := func(name string) bool { return row.Get(name) == true }
		var got, want any = "", row.String("content")
		partial := false
		text, inStrings := row.String("text"), ""
		switch row.String("kind") {
		case "parse":
			action, problem := Parse(text)
			var fields any
			if action != nil {
				list := []any{}
				for _, key := range action.fields.Keys() {
					list = append(list, []any{key, action.Get(key)})
				}
				fields, partial, inStrings = list, action.Partial, action.Get("content")
			}
			got, want = py.Dumps([]any{fields, problem}, false), py.Dumps([]any{row.Get("action"), row.Get("problem")}, false)
		case "body":
			got, partial = Body(text, flag("cut"), row.String("started"))
		case "unescaped":
			got, inStrings = Unescaped(row.String("path"), text), text
		case "object":
			got = "null"
			if object := FirstObject(text); object != nil {
				got = py.Dumps(object, true)
			}
		case "opening":
			got = Opening(row.String("path"))
		case "schema":
			allowed := texts(row.Get("allowed"))
			if allowed == nil { // Python has no move and copy, and no change_file
				for _, tool := range Tools {
					if !Carries(tool.Name) && tool.Name != "change_file" {
						allowed = append(allowed, tool.Name)
					}
				}
			}
			got = py.Dumps(Schema(allowed, int(row.Get("thought").(int64)), flag("long"), texts(row.Get("paths")), row.String("gone")), true)
		default:
			t.Fatal(line)
		}
		count[row.String("kind")]++
		if (got != want || partial != flag("partial")) && strings.Contains(thinking.ReplaceAllLiteralString(text, ""), "<think>") {
			count["thought inside"]++ // the first version took <think> out of the middle of commands and files too, see TestThoughtInsideAnAnswer
			continue
		}
		if got != want && strings.Contains(inStrings, `\n`) && quoted(inStrings) {
			count["breaks in strings"]++ // the first version put line breaks into the strings of a right line, see TestLineBreaksInStringsStay
			continue
		}
		if got != want || partial != flag("partial") {
			t.Errorf("%s of %q\n got %q %v\nwant %q %v", row.String("kind"), text, got, partial, want, flag("partial"))
		}
	}
	t.Log(count)
	if count["thought inside"] != 84 || count["breaks in strings"] != 17 {
		t.Error("another number of replies than the known ones differs from the first version")
	}
	if count["parse"] < 1000 || count["body"] < 1000 {
		t.Error("where are the cases?")
	}
}

// texts keeps the difference between nil and an empty list.
func texts(value any) []string {
	list, good := value.([]any)
	if !good {
		return nil
	}
	out := []string{}
	for _, one := range list {
		out = append(out, one.(string))
	}
	return out
}

// A program that works with the replies of models has the word in it. Everything from there on was lost, and the rest was saved as whole.
func TestThoughtInsideAnAnswer(t *testing.T) {
	for _, file := range []string{
		"import re\ntext = re.sub(r\"<think>.*?</think>\", \"\", input())\nprint(text)\n",
		"MARK = \"<think>\"\nprint(MARK in input())\n",
	} {
		for text, started := range map[string]string{file + "```": "```python\n", "```python\n" + file + "```": "", "<think>one\n```\nx = 1\n```\n</think>\n" + file + "```\n": "```python\n",
			"Let me see. <think>two\n```\nx = 1\n```\n</think>\n```python\n" + file + "```\n": ""} {
			if got, partial := Body(text, false, started); got != file || partial {
				t.Errorf("%q\n got %q %v\nwant %q", text, got, partial, file)
			}
		}
	}
	for _, text := range []string{`{"tool":"run","command":"grep -c '<think>' log.txt"}`, `<think>{"tool":"done"}</think>{"tool":"run","command":"grep -c '<think>' log.txt"}`,
		`Well. <think>{"tool":"done"}</think>{"tool":"run","command":"grep -c '<think>' log.txt"}`} {
		if action, problem := Parse(text); action == nil || action.Get("command") != "grep -c '<think>' log.txt" {
			t.Errorf("%s: %v %s", text, action, problem)
		}
	}
}

func TestMoveAndCopyHoweverTheyAreCalled(t *testing.T) {
	for text, want := range map[string]string{
		`{"tool":"move","path":"a.txt","to":"b.txt"}`:                                          "move a.txt b.txt",
		`{"tool":"rename","from":"a.txt","to":"b.txt"}`:                                        "move a.txt b.txt",
		`{"tool":"mv","source":"a.txt","destination":"old/"}`:                                  "move a.txt old/",
		`{"name":"move_file","arguments":{"src":"a.txt","dst":"b.txt"}}`:                       "move a.txt b.txt",
		`{"name":"rename_file","arguments":"{\"old_name\":\"a.txt\",\"new_name\":\"b.txt\"}"}`: "move a.txt b.txt",
		`{"tool":"cp","file":"a.txt","target":"b.txt"}`:                                        "copy a.txt b.txt",
		`{"tool":"move","path":"a.txt","new_path":"b.txt"`:                                     "the move call was cut off before it was complete",
		`{"tool":"move","path":"a.txt"}`:                                                       "move needs to",
		`{"tool":"rename","to":"b.txt"}`:                                                       "move needs path",
	} {
		action, got := Parse(text)
		if action != nil {
			got = action.Tool + " " + action.Get("path") + " " + action.Get("to")
		}
		if got != want {
			t.Errorf("%s\n got %s\nwant %s", text, got, want)
		}
	}
	if text, _ := Body("```\n{\"name\": \"copy\", \"version\": \"1.0.0\"}\n```", false, ""); text == "" {
		t.Error("a package.json with the name copy is not an action")
	}
	if text, _ := Body(`{"tool": "copy", "path": "a", "to": "b"}`, false, ""); text != "" {
		t.Error("an action was taken for a file")
	}
}

// The program was thrown away as "no usable content", each time that it was written.
func TestAToolNameInsideAProgram(t *testing.T) {
	for _, file := range []string{
		"COMMANDS = [{\"name\": \"done\", \"help\": \"mark a task as done\"}]\nprint(COMMANDS)\n",
		"COMMANDS = [\n    {\"name\": \"delete\", \"help\": \"take a task out\"},\n]\n",
		"add({\"tool\": \"run\"})\n",
		"{\"name\": \"run\", \"version\": \"1.0.0\"}\n",
	} {
		if text, _ := Body(file+"```", false, "```python\n"); text != file {
			t.Errorf("%q became %q", file, text)
		}
	}
	for _, action := range []string{`{"name": "run", "arguments": {"command": "ls"}}`, "I look first:\n" + `{"tool": "run", "command": "ls"}`, "<tool_call>" + `{"name": "done"}`, `[{"tool": "run", "command": "ls"}]`, "```json\n" + `{"tool": "done"}`} {
		if text, _ := Body(action+"\n```", false, "```python\n"); text != "" {
			t.Errorf("the action %q was taken for a file", action)
		}
	}
}

// The line breaks went into the strings of a right line, and the file could not be read by its language.
func TestLineBreaksInStringsStay(t *testing.T) {
	for path, text := range map[string]string{
		"data.json": `{"text": "one\ntwo\nthree"}`,
		"menu.c":    `    printf("1 add\n2 list\n");`,
		"app.js":    `console.log('one\ntwo\n' + "it's \"three\"\n")`,
	} {
		if got := Unescaped(path, text+"\n"); got != text+"\n" {
			t.Errorf("%s: %q became %q", path, text, got)
		}
	}
	for text, want := range map[string]string{
		`const a = 1;\nconsole.log(\"x\");\n`: "const a = 1;\nconsole.log(\"x\");\n",
		`{\n  \"a\": 1\n}`:                    "{\n  \"a\": 1\n}",
		`I don't\nknow\nthat`:                 "I don't\nknow\nthat",
		`a = "x"\nb = "y"\n`:                  "a = \"x\"\nb = \"y\"\n",
	} {
		if got := Unescaped("a.js", text); got != want {
			t.Errorf("%q became %q", text, got)
		}
	}
}

// A README lost what stood behind its last code block when the model did not close the document, and all but the example when that
// stood right below the title.
func TestCodeBlocksInADocument(t *testing.T) {
	const rest = "\n```bash\npython3 tool.py a.txt\n```\n\n## License\nMIT\n"
	for _, file := range []string{"# Tool\n" + rest, "# Tool" + rest} {
		for _, reply := range []string{file, file + "```", "```markdown\n" + file + "```", "Here it is:\n```markdown\n" + file + "```"} {
			if got, partial := Body(reply, false, "```markdown\n"); got != file || partial {
				t.Errorf("%q\n got %q %v", reply, got, partial)
			}
		}
	}
}

func TestCutBehindAnEscapedBackslash(t *testing.T) {
	// "C:\\u" is a whole escape and a letter, not the beginning of \u00e9; Python lost the file here
	for _, end := range []string{`C:\\u`, `C:\\u12`, `C:\\\\u1`, `\u00`, `\\\u1`} {
		action, problem := Parse(`{"tool":"write_file","path":"a.txt","content":"1\n2\n3\n4\nC` + end)
		if action == nil || action.Get("content") != "1\n2\n3\n4\n" || !action.Partial {
			t.Error(end, action, problem)
		}
	}
}

func TestVeryDeepIsNoAction(t *testing.T) {
	for _, text := range []string{strings.Repeat(`{"a":`, 3000), strings.Repeat(`{"a":[`, 3000) + strings.Repeat("]}", 3000), `{"tool":"run","command":` + strings.Repeat("[", 100000)} {
		if action, _ := Parse(text); action != nil {
			t.Error("an action out of nothing")
		}
	}
}

func TestCompiles(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3")
	}
	for text, want := range map[string]bool{"x = 1": true, "": true, "x = ": false, "def f():\nreturn 1": false, "x = 'é日本🙂'\n": true, "a\x00b": false,
		"# coding: latin-1\nx = 'é'\n": true, "\ufeffx = 1": false, "x = 1 is 1\n'\\d'": true, "print 'x'": false, strings.Repeat("x = 1\n", 200000): true,
		strings.Repeat("(", 5000) + strings.Repeat(")", 5000): false} {
		if Compiles(text) != want {
			t.Errorf("Compiles(%.40q) is not %v", text, want)
		}
	}
}

func TestWithoutPythonNothingIsRefused(t *testing.T) {
	folder := t.TempDir()
	defer func() { python.works, python.missing = false, false }()
	for _, script := range []string{"", "#!/bin/sh\necho 'xcode-select: note: install the tools' >&2\nexit 1\n"} { // none, and the stub of a Mac
		python.works, python.missing = false, false
		t.Setenv("PATH", folder)
		if script != "" {
			if err := os.WriteFile(folder+"/python3", []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if !Compiles("x = ") || !python.missing {
			t.Error("refused without a reason")
		}
		if text := `print("a\nb")`; Unescaped("a.py", text) != text {
			t.Error("changed without knowing")
		}
	}
}

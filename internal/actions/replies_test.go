package actions

import "testing"

// A server that does not go on in the opened block sends a block of its own, mostly behind a sentence; and a short file can be closed
// and talked about. Either way the words became the file and the program was lost.
func TestWordsAroundTheFile(t *testing.T) {
	const python = "```python\n"
	for reply, want := range map[string]string{
		"Here is the file:\n\n```python\nprint(1)\n```\n":              "print(1)\n",
		"Sure!\nHere it is:\n```python\nprint(1)\n```\n\nIt prints 1.": "print(1)\n",
		"print(1)\n```\nRun it with:\n```bash\npython3 one.py\n```":    "print(1)\n",
		"Usage:\n```\nprint(1)\n":                                      "print(1)\n",
		"import sys\n\nprint(\"Here is the file:\")\n```\n":            "import sys\n\nprint(\"Here is the file:\")\n",
		"\"\"\"Tool.\n\nRun it like this:\n\"\"\"\nprint(1)\n```\n":    "\"\"\"Tool.\n\nRun it like this:\n\"\"\"\nprint(1)\n",
	} {
		if got, partial := Body(reply, false, python); got != want || partial {
			t.Errorf("%q\n got %q %v\nwant %q", reply, got, partial, want)
		}
	}
	const document = "This is a tool.\n\nRun it:\n```bash\npython3 one.py\n```\n"
	if got, _ := Body(document, false, "```markdown\n"); got != "This is a tool.\n\nRun it:\n```bash\npython3 one.py\n" && got != document {
		t.Errorf("the beginning of a document was lost: %q", got)
	}
}

func TestNoBlockOfACallThatCannotBeRead(t *testing.T) {
	block := "```bash\nrm -rf build\n```"
	for _, reply := range []string{
		`{"tool": "write_file", "path": "README.md", "content": "Say "hi".` + "\n" + block + "\n\"}",
		"```json\n" + `{"thought": "the "readme"", "tool": "write_file", "path": "a.md"}` + "\n```\n" + block,
		`{"name": "write_file", "arguments": {"path": "a.md", "content": "a "b"` + "\n" + block,
	} {
		if action, _ := Parse(reply); action != nil {
			t.Errorf("%q\n was taken as %s %q", reply, action.Tool, action.Get("command"))
		}
	}
	for _, reply := range []string{block, "I remove it.\n" + block, "```bash\necho '{\"tool\": 1}' > a.json\n```"} {
		if action, problem := Parse(reply); action == nil || action.Tool != "run" {
			t.Errorf("%q is a command: %s", reply, problem)
		}
	}
}

func TestAFileThatGivesBackACallIsAFile(t *testing.T) {
	for _, program := range []string{"def last():\n    return {\"name\": \"done\"}\n", "def all():\n    yield {\"name\": \"run\"}\n",
		"const last = () => {\"name\": \"done\"}\n"} {
		if got, _ := Body(program, false, "```python\n"); got != program {
			t.Errorf("%q: got %q", program, got)
		}
	}
	if got, _ := Body(`{"tool": "run", "command": "ls"}`, false, "```python\n"); got != "" {
		t.Errorf("another action was saved as the file: %q", got)
	}
}

func TestAFileEndsAlsoWhenLinesEndAsOnWindows(t *testing.T) {
	reply := "print(1)\r\n```\r\n\r\nThis prints 1.\r\n```bash\r\npython a.py\r\n```\r\n"
	for _, started := range []string{"```python\n", ""} {
		text := reply
		if started == "" {
			text = "```python\r\n" + reply
		}
		if got, _ := Body(text, false, started); got != "print(1)\r\n" {
			t.Errorf("%q: got %q", started, got)
		}
	}
}

// A file that holds the name of a tool as data was taken for another action, and thrown away: "the content was empty".
func TestTheNameOfAToolInTheDataOfAFileIsNoAction(t *testing.T) {
	for _, program := range []string{
		"def test():\n    assert load('{\"name\": \"done\"}') == 1\n",
		"#!/bin/sh\necho '{\"name\": \"done\"}' | ./tool\n",
		"PAGE = \"\"\"\n{\"name\": \"done\"}\n\"\"\"\n",
		"TASKS = {1: {\"name\": \"done\"}, 2: {\"name\": \"open\"}}\n",
		"TASKS = {(1, 2): 0, \"a\": {\"name\": \"done\"}}\n",
		"{\"name\": \"run\", \"km\": 5}\n{\"name\": \"swim\", \"km\": 1}\n",
	} {
		if got, _ := Body(program, false, "```python\n"); got != program {
			t.Errorf("%q: got %q", program, got)
		}
		if got, _ := Body("```python\n"+program+"```\n", false, ""); got != program {
			t.Errorf("in a block of its own, %q: got %q", program, got)
		}
	}
	for _, action := range []string{`'{"tool": "run", "command": "ls"}'`, `I run it: {"tool": "run", "command": "ls"}`, `{"name": "done"}`,
		`{"name": "run", "arguments": {"command": "ls"}}`, `{"name": "write_file", "arguments": {"path": "a.py"}}`} {
		if got, _ := Body(action, false, "```python\n"); got != "" {
			t.Errorf("another action was saved as the file: %q", got)
		}
	}
}

func TestNoBlockOfACallInAnyNameThatParseTakes(t *testing.T) {
	block := "\n```bash\nrm -rf build\n```"
	for _, call := range []string{`{"name": "change_file", "path": "README.md", "content": "Say "hi".`, `{"action": "create_file", "path": "a.md", "content": "a "b"`,
		`{"tool_name": "write_file", "path": "a.md", "content": "a "b"`, `{"function": "write_file", "path": "a.md", "content": "a "b"`, `{'tool': 'write_file', 'path': 'a.md'}`} {
		if action, _ := Parse(call + block); action != nil {
			t.Errorf("%q\n was taken as %s %q", call, action.Tool, action.Get("command"))
		}
	}
}

// A docstring with a title and "~~~~" below it was the whole file when the reply was cut, or when nothing closed the block; and the file
// went on through the talk behind its end.
func TestUnderlineIsNoFence(t *testing.T) {
	file := "\"\"\"\nshop.books\n~~~~~~~~~~\n\nThe books.\n\"\"\"\nimport sys\n\nprint(sys.argv)\n"
	start := Opening("books.py")
	for name, one := range map[string]struct {
		text    string
		cut     bool
		want    string
		partial bool
	}{
		"cut":     {file + "print(", true, file, true},
		"no end":  {file, false, file, false},
		"example": {file + "```\n\nRun it with:\n\n```bash\npython3 books.py\n```\n", false, file, false},
		"own":     {start + file + "```\n", false, file, false},
		"trace":   {"log = \"\"\"\n    int(x)\n    ~~~^^^\nValueError\n\"\"\"\nprint(log)\nprint(", true, "log = \"\"\"\n    int(x)\n    ~~~^^^\nValueError\n\"\"\"\nprint(log)\n", true},
	} {
		if got, partial := Body(one.text, one.cut, start); got != one.want || partial != one.partial {
			t.Errorf("%s: %q, partial %v", name, got, partial)
		}
	}
}

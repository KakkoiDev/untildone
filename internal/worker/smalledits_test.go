package worker

import "testing"

func TestChangedPlaces(t *testing.T) {
	text := "import sys\n\ndef add(a, b):\n    return a - b\n\ndef sub(a, b):\n    return a - b\n\nprint(add(1, 2))\n"
	block := func(old, new string) string { return "<<<<<<< OLD\n" + old + "=======\n" + new + ">>>>>>> NEW\n" }
	for name, c := range map[string]struct{ reply, want, problem string }{
		"one line, with the one that tells where": {block("def add(a, b):\n    return a - b\n", "def add(a, b):\n    return a + b\n"),
			"import sys\n\ndef add(a, b):\n    return a + b\n\ndef sub(a, b):\n    return a - b\n\nprint(add(1, 2))\n", ""},
		"two places": {block("import sys\n", "import os\nimport sys\n") + "\n" + block("print(add(1, 2))\n", "print(add(2, 2))\n"),
			"import os\nimport sys\n\ndef add(a, b):\n    return a - b\n\ndef sub(a, b):\n    return a - b\n\nprint(add(2, 2))\n", ""},
		"lines taken out":         {block("import sys\n\n", ""), "def add(a, b):\n    return a - b\n\ndef sub(a, b):\n    return a - b\n\nprint(add(1, 2))\n", ""},
		"white space at the end":  {block("import sys  \n", "import os\n"), "import os\n\ndef add(a, b):\n    return a - b\n\ndef sub(a, b):\n    return a - b\n\nprint(add(1, 2))\n", ""},
		"a blank line too many":   {block("\nprint(add(1, 2))\n\n\n", "print(3)\n\n"), "import sys\n\ndef add(a, b):\n    return a - b\n\ndef sub(a, b):\n    return a - b\n\nprint(3)\n", ""},
		"in two places":           {block("    return a - b\n", "    return a + b\n"), text, "these lines are not in the file, or more than once: return a - b"},
		"not there":               {block("def mul(a, b):\n", "x\n"), text, "these lines are not in the file, or more than once: def mul(a, b):"},
		"a part of a line":        {block("return a\n", "x\n"), text, "these lines are not in the file, or more than once: return a"},
		"one good and one not":    {block("import sys\n", "import os\n") + block("nowhere\n", "x\n"), text, "these lines are not in the file, or more than once: nowhere"},
		"nothing in the old part": {block("\n", "x\n"), text, "the old lines of a place are empty"},
		"the end of a place is missing": {"<<<<<<< OLD\nimport sys\n=======\nimport os\n" + block("print(add(1, 2))\n", "print(3)\n"), text,
			"the marks of a place are missing, or there are too many"},
		"the end of the last one is missing": {block("import sys\n", "import os\n") + "<<<<<<< OLD\nprint(add(1, 2))\n=======\nprint(3)\n", text,
			"the marks of a place are missing, or there are too many"},
		"a line that looks like a mark": {block("import sys\n=======\nmore\n", "import os\n=======\nmore\n"), text, "the marks of a place are missing, or there are too many"},
		"the whole file":                {"```python\nprint(3)\n```", text, "no place came in the form that was asked for"},
	} {
		got, _, problem := changed(text, c.reply)
		if got != c.want || problem != c.problem {
			t.Errorf("%s: %q\n%s", name, problem, got)
		}
	}
}

// TestAnEditInACodeBlockIsTaken: the reply is begun with `<<<<<<< OLD`, and a model opened a code block behind it. The line with the three marks was
// looked for in the file, and the whole file was written again.
func TestAnEditInACodeBlockIsTaken(t *testing.T) {
	for reply, want := range map[string]string{
		oldMark + "```\nb = 1\n=======\nb = 2\n>>>>>>> NEW\n```":                                             "a = 1\nb = 2\nc = 1\n",
		oldMark + "```python\n" + oldMark + "b = 1\n=======\nb = 2\n>>>>>>> NEW\n```":                        "a = 1\nb = 2\nc = 1\n",
		oldMark + "```\nb = 1\n=======\n>>>>>>> NEW\n" + oldMark + "c = 1\n=======\nc = 2\n>>>>>>> NEW\n```": "a = 1\nc = 2\n",
		oldMark + "```\nd = 1\n=======\nd = 2\n>>>>>>> NEW\n```":                                             "",
		oldMark + "```\n=======\nd = 2\n>>>>>>> NEW\n```":                                                    "",
	} {
		now, _, problem := changed("a = 1\nb = 1\nc = 1\n", reply)
		if (problem != "") != (want == "") || want != "" && now != want {
			t.Errorf("%q: %q, %s", reply, now, problem)
		}
	}
	text := "# a\n```\nb\n```\n" // a file with such a line of its own
	if now, _, problem := changed(text, oldMark+"```\nb\n=======\n```\nc\n>>>>>>> NEW\n"); now != "# a\n```\nc\n```\n" {
		t.Errorf("%q %s", now, problem)
	}
}

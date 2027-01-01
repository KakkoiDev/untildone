package worker

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
)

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

// What cannot be told apart is not put in: the marks of a reply were written into the file, a place was left out without a word, and a title
// of seven letters with a line of "=" below it was there twice.
func TestChangedOnlyWhatIsClear(t *testing.T) {
	text := "Library\n=======\n\nLends books.\n\nInstall\n-------\n\nCopy it.\n"
	for name, reply := range map[string]string{
		"the first place has no end":  "<<<<<<< OLD\nLends books.\n=======\nLends more.\n\n<<<<<<< OLD\nCopy it.\n=======\nMove it.\n>>>>>>> NEW\n",
		"the last place has no end":   "<<<<<<< OLD\nLends books.\n=======\nLends more.\n>>>>>>> NEW\n<<<<<<< OLD\nCopy it.\n=======\nMove it.\n",
		"a place with another mark":   "<<<<<<< OLD\nLends books.\n=======\nLends more.\n>>>>>>> NEW\n<<<<<<< SEARCH\nCopy it.\n=======\nMove it.\n>>>>>>> REPLACE\n",
		"a title that is a mark, too": "<<<<<<< OLD\nLibrary\n=======\n=======\nBookery\n=======\n>>>>>>> NEW\n",
		"a line added below it":       "<<<<<<< OLD\nLends books.\n=======\nLends books.\n\nRunning\n=======\n\nRun it.\n>>>>>>> NEW\n",
	} {
		if got, _, problem := changed(text, reply); got != text || problem == "" {
			t.Errorf("%s: %q\n%s", name, problem, got)
		}
	}
}

// The opening of the first place is written for the model. Some go on with a code block of their own, in it or around it; of seven replies of
// one run two were thrown away for that, and the whole file was written again.
func TestChangedInABlockOfItsOwn(t *testing.T) {
	text := "import sys\n\nprint(1)\n"
	rest := "import sys\n=======\nimport os\n>>>>>>> NEW\n"
	want := "import os\n\nprint(1)\n"
	for _, said := range []string{rest, "```\n" + rest + "```\n", "```python\n" + rest, "```\n<<<<<<< OLD\n" + rest + "```\n", "<<<<<<< OLD\n" + rest, "Here it is:\n<<<<<<< OLD\n" + rest} {
		if got, _, problem := changed(text, begun(oldMark, said)); got != want || problem != "" {
			t.Errorf("%q: %q\n%s", said, problem, got)
		}
	}
	headless := "=======\nimport os\n>>>>>>> NEW\n<<<<<<< OLD\nprint(1)\n=======\nprint(2)\n>>>>>>> NEW\n" // the old lines of the first place are missing
	for _, reply := range []string{headless, begun(oldMark, headless)} {
		if got, _, problem := changed(text, reply); got != text || problem == "" {
			t.Errorf("%q: %q\n%s", reply, problem, got)
		}
	}
	for file, said := range map[string]string{
		"# A\n\n```\nls\n```\n":       "```\nls\n=======\n```\nls -l\n>>>>>>> NEW\n", // the block is one of the file
		"# A\n\nls\n\n```\ncd\n```\n": "```\nls\n=======\n```\nls -l\n>>>>>>> NEW\n", // and here it may be meant for the file
	} {
		got, _, problem := changed(file, begun(oldMark, said))
		if problem == "" && got != "# A\n\n```\nls -l\n```\n" || problem != "" && got != file {
			t.Errorf("%q: %q\n%s", file, problem, got)
		}
	}
}

// FuzzPlaces: one place put into any text changes those lines and no other, or nothing at all.
func FuzzPlaces(f *testing.F) {
	for _, text := range []string{"a\nb\nc\n", "a\n\na\n\nb", "x \n\ty\n\n\nz\n", "T\n=======\n", "<<<<<<< OLD\n>>>>>>> NEW\n"} {
		f.Add(text, uint8(0), uint8(1), "new\n")
		f.Add(text, uint8(1), uint8(2), "")
	}
	f.Fuzz(func(t *testing.T, text string, from, count uint8, put string) {
		text, put = py.Newlines(py.Decode([]byte(text))), py.Newlines(py.Decode([]byte(put)))
		if put != "" && !strings.HasSuffix(put, "\n") {
			put += "\n"
		}
		rows := strings.SplitAfter(text, "\n")
		first := int(from) % len(rows)
		last := min(len(rows), first+1+int(count)%4)
		old := strings.Join(rows[first:last], "")
		if !strings.HasSuffix(old, "\n") || strings.Contains(old+put, ">>>>>>>") {
			return
		}
		got, _, problem := changed(text, "<<<<<<< OLD\n"+old+"=======\n"+put+">>>>>>> NEW\n")
		if problem != "" {
			if got != text {
				t.Errorf("%s, and %q became %q", problem, text, got)
			}
			return
		}
		blank := func(s string) string { return strings.Join(strings.Fields(s), " ") } // blank lines around the place may go with it
		if want := strings.Join(rows[:first], "") + put + strings.Join(rows[last:], ""); blank(got) != blank(want) {
			t.Errorf("%q with %q for %q is %q", text, put, old, got)
		}
	})
}

// A table of the person, saved on Windows: one place in it changed, and every line was another one.
func TestAChangedPlaceLeavesTheLineEndsAndTheMark(t *testing.T) {
	for _, c := range []struct{ raw, ending, now string }{
		{"\ufeffname;n\r\nann;1\r\n", ".csv", "\ufeffname;n\r\nann;2\r\n"}, {"name;n\nann;1\n", ".csv", "name;n\nann;2\n"},
		{"name;n\r\nann;1\n", ".csv", "name;n\nann;2\n"}, // both kinds: as it was
		{"name;n\r\nann;1\r\n", ".sh", "name;n\nann;2\n"},
	} {
		text, asBefore := plainText(c.raw, c.ending)
		after, _, problem := changed(text, "<<<<<<< OLD\nname;n\nann;1\n=======\nname;n\nann;2\n>>>>>>> NEW\n")
		if got := asBefore(after); got != c.now || problem != "" {
			t.Errorf("%q: %q %s", c.raw, got, problem)
		}
	}
}

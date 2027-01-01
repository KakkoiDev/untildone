package worker

import "testing"

// A file that is empty ends `next(rows)` with a line without a message: the report said "no crash", and the run was a SUCCESS.
func TestACrashWithoutAMessageIsACrash(t *testing.T) {
	const began = "Traceback (most recent call last):\n  File \"p.py\", line 3, in <module>\n    next(rows)\n    ~~~~^^^^^^\n"
	for said, crash := range map[string]string{
		began + "StopIteration\n":                  "StopIteration",
		began + "AssertionError":                   "AssertionError",
		"3 rows\n" + began + "__main__.Bad: row 1": "__main__.Bad: row 1",
		began + "ValueError: max() is empty\n":     "ValueError: max() is empty",
		"StopIteration\n":                          "",
		"the file is empty\n":                      "",
	} {
		if got := crashIn(said); got != crash {
			t.Errorf("%q: %q, want %q", said, got, crash)
		}
	}
}

// A program that refuses in its own words has not died; one that is no program at all has, also without the first line of a traceback.
func TestDiedOf(t *testing.T) {
	for said, died := range map[string]string{
		"Error: out is there already\n": "",
		"hi\n  File \"up.py\", line 2\n    x = (\n        ^\nSyntaxError: '(' was never closed\n":                         "SyntaxError: '(' was never closed",
		"  File \"up.py\", line 2\n    x\n    ^\nIndentationError: expected an indented block\nhi\n":                      "IndentationError: expected an indented block",
		"Traceback (most recent call last):\n  File \"up.py\", line 1, in <module>\nNameError: name 'x' is not defined\n": "NameError: name 'x' is not defined",
		"SyntaxError: line 2 of your file\n": "",
	} {
		if got := diedOf(said); got != died {
			t.Errorf("%q: %q, want %q", said, got, died)
		}
	}
}

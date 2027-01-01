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

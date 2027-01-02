package worker

import (
	"slices"
	"strings"
	"testing"
)

// TestEachFileOfAListWithDescriptionsIsOrdered (rule listed-files).
func TestEachFileOfAListWithDescriptionsIsOrdered(t *testing.T) {
	for text, want := range map[string]string{
		"Write cut.py, which cuts the lines, sums.py, which adds them up, and main.py with the command `all`.":             "sums.py main.py",
		"Write `cut.py`, which cuts the lines, `sums.py`, which adds them up, `show.py`, which prints, and `m.py`: `all`.": "sums.py show.py m.py",
		"Create cut.py that cuts the lines, sums.py that adds them up, and main.py.":                                       "sums.py main.py",
		"Write a.py, which reads the log, and b.py, which prints it.":                                                      "b.py",
		// what belongs to another file is no order
		"Write a.py, which uses the settings, and b.py.":                           "",
		"Write a.py, which uses b.py, c.py, which is there already, and d.py.":     "",
		"Write a.py, which uses the settings, base.py, which is there already.":    "",
		"Write a.py, which calls x.py, y.py, and z.py.":                            "",
		"Write a.py, which reads the log, or b.py, which prints it.":               "",
		"Run a.py, which reads the log, b.py, which prints it, and c.py.":          "",
		"Write a.py and use it in b.py: the command `all`, which prints the sums.": "",
	} {
		if got := strings.Join(listed(text), " "); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
	if !slices.Contains(Rules, "listed-files") {
		t.Error("the rule has no switch")
	}
}

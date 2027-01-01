package worker

import (
	"strings"
	"testing"
)

// TestAnExampleOfARefusal: which outputs and which exit code count is told by the task and by what the example shows.
func TestAnExampleOfARefusal(t *testing.T) {
	const json = "`python3 valid.py FILE` prints `ok` and ends with 0 when FILE is JSON; else it prints `not JSON` to standard error and ends with 1."
	const list = "What can go wrong; each prints one line and ends with exit code 1:\n- `TARGET failed with N`: a command failed;\n- `no rule for TARGET`: it is not there.\n\nIt prints `up to date` when nothing is to do."
	for _, c := range []struct{ goal, answer, want string }{
		{json, "not JSON\n", "x 2>&1 && echo '(the program ended with exit code 0, and the task says 1)' || [ $? = 1 ]"},
		{"It prints `ok`, or ends with 1 when it is none.", "ok\n", "x || [ $? = 1 ]"},
		{json, "ok\n", "x"},
		{json, "", "x"},
		{json, "not JSON\nok\n", "x 2>&1"},
		{"For an odd one it prints `N is odd` to standard error.", "4\n7 is odd\n", "x 2>&1 || [ $? -lt 100 ]"},
		{"When FILE is not there it prints `no file FILE`, also with exit code 3.", "no file a.txt", "x || [ $? = 3 ]"},
		{"When FILE is not there it prints `no file FILE`, also with exit code 3.", "a file a.txt", "x"},
		{list, "make: a\nmain failed with 2\n", "x || [ $? = 1 ]"},
		{list, "no rule for b", "x || [ $? = 1 ]"},
		{list, "up to date", "x"},
		{"It prints `NAME` for each name and ends with 2 columns.", "Ann", "x"},
		{"It prints `N` and ends with 1 for a bad one.", "7", "x"},
		{"It prints the sum.", "7", "x"},
	} {
		if got := asShown(c.goal, "x", c.answer); got != c.want {
			t.Errorf("%q\n%q: %q, want %q", c.goal, c.answer, got, c.want)
		}
	}
	for _, command := range []string{"bash try.sh 2>&1 || [ $? = 1 ]", asShown(json, "bash try.sh", "not JSON\n")} {
		check := sameAs(command, "try.out")
		if got := comparisons(check); len(got) != 1 || got[0] != (compared{"bash try.sh", "try.out"}) || !shownRefusal(check, got[0]) {
			t.Errorf("%s: %+v", command, got)
		}
	}
	t.Setenv("UNTILDONE_WITHOUT", "strict-spaces") // it is about white space: what is right for a refusal stays, and is found in the check again
	for _, command := range []string{"bash try.sh 2>&1", "bash try.sh 2>&1 || [ $? = 1 ]", asShown(json, "bash try.sh ';'", "not JSON\n")} {
		check := sameAs(command, "try.out")
		if got := comparisons(check); len(got) != 1 || got[0].answer != "try.out" || !strings.HasPrefix(command, got[0].command) || strings.Contains(got[0].command, "2>&1") {
			t.Errorf("%s: %+v", check, got)
		}
	}
	t.Setenv("UNTILDONE_WITHOUT", "shown-refusal")
	if got := asShown(json, "x", "not JSON\n"); got != "x" {
		t.Error(got)
	}
}

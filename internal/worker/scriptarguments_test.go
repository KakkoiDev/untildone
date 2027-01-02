package worker

import (
	"fmt"
	"testing"
)

// P1232: the arguments in a script of the person are tried with other values.
func TestArgumentsInAScript(t *testing.T) {
	keeps := "import os, sys\nold = open('kept').read().split() if os.path.exists('kept') else []\nif sys.argv[1] == 'add':\n    open('kept', 'w').write(' '.join(old + sys.argv[2:]))\nelse:\n    print(%s)\n"
	for _, one := range []struct {
		what, goal, program, command, answer, want string
	}{
		{"a script", "`python3 p.py add WORD` keeps a word, `python3 p.py list` prints them.", fmt.Sprintf(keeps, "*old"), "bash try.sh", "tea jam\n", ""},
		{"a script, and the answer typed in", "`python3 p.py add WORD` keeps a word, `python3 p.py list` prints them.", fmt.Sprintf(keeps, "'tea jam'"), "bash try.sh", "tea jam\n", "the arguments in try.sh"},
		{"a script whose answer has none of the words", "`python3 p.py add WORD` keeps a word, `python3 p.py list` prints how many.", fmt.Sprintf(keeps, "len(old)"), "bash count.sh", "2\n", ""},
	} {
		if got := sameAlways(t, one.goal, one.program, one.command, one.answer); got != one.want {
			t.Errorf("%s: %q, want %q", one.what, got, one.want)
		}
	}
	t.Setenv("UNTILDONE_WITHOUT", "script-arguments")
	if got := sameAlways(t, "`python3 p.py FILE DAYS` adds. `python3 p.py add WORD` keeps a word.", "print('tea jam')\n", "bash try.sh", "tea jam\n"); got != "" {
		t.Errorf("without the rule: %q", got)
	}
}

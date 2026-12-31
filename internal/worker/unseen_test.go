package worker

import "testing"

func TestTheCommandThatACaseRepeatsIsNotPrintedByTheProgram(t *testing.T) {
	for _, c := range [][4]string{
		{`lib add-book Title Author 0`, "> add-book Title Author 0\nbook 1", "> add-book Title Author 0\n", "book 1"},
		{`lib add-book "The Hobbit" 'J. R.' 1`, "> add-book The Hobbit J. R. 1\nbook 1", "> add-book The Hobbit J. R. 1\n", "book 1"},
		{"python3 a.py x", "$ python3 a.py x", "$ python3 a.py x", ""},
		{"python3 show.py a", "a", "", "a"},            // the program prints its argument
		{"python3 quote.py a b", "> a b", "", "> a b"}, // and here with a mark of its own: the command is more than that
		{"lib late 2026-01-01", "7 anna: Emma", "", "7 anna: Emma"},
		{"rm -f db", "", "", ""},
	} {
		if line, rest := echoed(c[0], c[1]); line != c[2] || rest != c[3] {
			t.Errorf("%s prints %q: %q and %q", c[0], c[1], line, rest)
		}
	}
}

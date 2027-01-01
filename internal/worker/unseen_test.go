package worker

import (
	"slices"
	"strings"
	"testing"
)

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

func TestWhereTheCaseItselfExpectsSomethingElse(t *testing.T) {
	steps := []string{"rm -f db", `lib add-book "Dune" "Frank Herbert" 1`, "lib return 99 tom 2026-01-01", "lib top 1"}
	printed := []string{"", "> add-book Dune Frank Herbert 1\nbook 1", "> return 99 tom 2026-01-01\nerror: no book 99", "> top 1"}
	for _, c := range []struct {
		hint     []string
		at       int
		expected string
	}{
		{[]string{`> add-book Dune "Frank Herbert" 1`, "book 1", "> return 99 tom 2026-01-01", "error: not lent"}, 3, "error: not lent"}, // real
		{[]string{"book 1", "error: not lent"}, 3, "error: not lent"},
		{[]string{"book 1", "error: no book 99"}, 0, ""},
		{[]string{"book 2", "error: no book 99"}, 2, "book 2"},
		{[]string{"book 1"}, 0, ""},
	} {
		if at, expected := hinted(steps, printed, c.hint); at != c.at || expected != c.expected {
			t.Errorf("%q: %d %q, want %d %q", c.hint, at, expected, c.at, c.expected)
		}
	}
}

func TestAnAnswerThatMayBeCutIsNone(t *testing.T) {
	long := strings.TrimSuffix(strings.Repeat("a line of this output\n", 300), "\n") + "\nend"
	for _, c := range []struct {
		said  []string
		shown string
		whole bool
	}{
		{nil, "a", true},
		{[]string{"a", "b"}, "a", true},
		{slices.Repeat([]string{"a"}, 20), "a", false},
		{slices.Repeat([]string{"a"}, 25), strings.Repeat("a\n", 24) + "a", true},
		{[]string{strings.Repeat("x", 200)}, "a", false},
		{[]string{strings.Repeat("x", 210)}, strings.Repeat("x", 210), true},
		{[]string{"a line of this output", "end"}, long, false}, // copied from what was shown, without the middle
		{[]string{"one line"}, long, true},                      // it prints far too much
	} {
		many, longest := answerRoom(c.shown)
		if whole := wholeAnswer(c.said, many, longest, c.shown); whole != c.whole {
			t.Errorf("%d lines, shown %d: %v", len(c.said), len(c.shown), whole)
		}
	}
}

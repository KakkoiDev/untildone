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

func TestWhereLinesThatTheCaseExpectsMayBeMissing(t *testing.T) {
	steps := []string{"lib a", "lib b", "lib c"}
	for _, c := range []struct {
		printed, hint []string
		is            bool
		found         []suspect
	}{
		{[]string{"1", "2", "3"}, []string{"1", "2", "3"}, false, nil},
		{[]string{"1", "2", "3"}, []string{"1", "2", "x"}, false, nil},
		{[]string{"1", "2", "3"}, []string{"1", "2"}, false, nil},
		{[]string{"1", "2", "3"}, []string{"0", "1", "2", "3"}, false, nil}, // only the first can be meant: hinted
		{[]string{"1", "2", "3"}, []string{"1", "2", "3", "4"}, true, []suspect{{3, "3\n4"}}},
		{[]string{"1", "2", "3"}, []string{"1", "x", "2", "3"}, true, []suspect{{1, "1\nx"}, {2, "x\n2"}}},
		{[]string{"1", "", "3"}, []string{"1", "x", "3"}, true, []suspect{{1, "1\nx"}, {2, "x"}, {3, "x\n3"}}},
		{[]string{"1", "2", ""}, []string{"1", "2", "x"}, true, []suspect{{2, "2\nx"}, {3, "x"}}},
		{[]string{"", "", "3"}, []string{"x", "3"}, true, []suspect{{3, "x\n3"}}}, // which of the two was silent wrongly, nobody knows
		{[]string{"", "", ""}, []string{"x"}, true, nil},
	} {
		if found, is := linesMissing(steps, c.printed, c.hint); is != c.is || !slices.Equal(found, c.found) {
			t.Errorf("%q for %q: %v %v", c.printed, c.hint, is, found)
		}
	}
}

func TestLinesThatTheCaseDoesNotExpectAtTheEnd(t *testing.T) {
	steps := []string{"lib a", "lib b", "lib c"}
	for _, c := range []struct {
		printed, hint []string
		at            int
	}{
		{[]string{"1", "2", "3"}, []string{"1", "2", "3"}, 0},
		{[]string{"1", "2", "3"}, []string{"1", "2"}, 3},
		{[]string{"1", "2", ""}, []string{"1"}, 2},
		{[]string{"1", "", "> c\n3"}, []string{"1", "> c"}, 3},
		{[]string{"1", "2", "3"}, []string{"1"}, 0}, // which of the two, nobody knows
		{[]string{"1", "2", "3\n4"}, []string{"1", "2", "3"}, 0},
		{[]string{"1", "2", "3"}, []string{"1", "3"}, 0}, // hinted sees it
		{[]string{"1", "2", "3"}, []string{"1", "x"}, 0},
	} {
		if one, is := linesTooMany(steps, c.printed, c.hint); one != (suspect{at: c.at}) || is != (c.at > 0) {
			t.Errorf("%q for %q: %v %v", c.printed, c.hint, is, one)
		}
	}
}

func TestWhatACommandPrintsIsNotTakenApartInTheMiddleOfALine(t *testing.T) {
	whole := []string{"", "a\x1cb\u2028c\n", "a\x1cb\u2028c\n  d \n"}
	each, same := eachPrints(3, func(n int) (string, bool) { return whole[n-1], true })
	if want := []string{"", "a\x1cb\u2028c", "  d "}; !same || !slices.Equal(each, want) {
		t.Errorf("%q, want %q", each, want)
	}
}

// With a stand-in for the model: the case repeats its command above what the program prints, and the third answer had that line in it. It agreed with
// neither of the two then, nobody decided, and the run was UNPROVEN.
func TestTheLineOfTheCaseIsTakenOffTheThirdAnswerToo(t *testing.T) {
	const command, printed, expected = "show c c", "c\nc", "c"
	for _, c := range []struct {
		off, third string
		at         int
		right      string
	}{
		{"", `["> c c", "c"]`, 2, "c"},     // with one of the two against the program: it is wrong
		{"", `["> c c", "c", "c"]`, 0, ""}, // with the program: it is right
		{"", `["c"]`, 2, "c"},              // as ever
		{"any-two-answers", `["> c c", "c"]`, 0, ""},
	} {
		t.Setenv("UNTILDONE_WITHOUT", c.off)
		questions := 0
		w, _ := idle(t, nil, func(n int, q *asked) answer {
			if strings.Contains(q.last, "Two readers of the TASK do not agree") {
				return answer{text: `{"because": "each word once", "decided": "yes", "prints": ` + c.third + `}`}
			}
			questions++
			return answer{text: `{"because": "so it is", "decided": "yes", "prints": ` + []string{`["c", "c"]`, `["c"]`}[questions%2] + `}`}
		})
		at, right := w.decided("TASK\nIt prints each word once.\n", command, 2, expected, printed)
		if at != c.at || right != c.right || c.at == 0 && w.parted != nil && c.off == "" {
			t.Errorf("without %q, the third says %s: command %d must print %q, left open %v", c.off, c.third, at, right, w.parted)
		}
	}
}

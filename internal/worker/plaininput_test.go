package worker

import (
	"strings"
	"testing"
)

// P1100; the cases are from real runs.
func TestACaseHasWhatAPersonWouldType(t *testing.T) {
	const task = "add-book TITLE AUTHOR COPIES adds a book. `python3 library.py my.db add-book Momo Ende 2`"
	for _, c := range []struct {
		commands, shown string
		odd             bool
	}{
		{"python3 library.py new.db add-book Big Nobody 9223372036854775808", task, true},
		{"printf '%s' '\ufeffads.com\n' > one.txt; python3 hosts.py one.txt", task, true},
		{"printf '%s' 'git status\rls\n' > history.txt; python3 history.py history.txt", task, true},
		{"printf '%s' 'keep\u2028me\n' > text.txt", task, true},
		{"python3 library.py a.db lend '²' anna 2026-01-01", task, true},
		{"python3 calc.py '" + strings.Repeat("(", 300) + "'", task, true},
		{"printf '%s' 'title,author,copies\nBook,Author, 2\n' > import.csv", task, false},
		{"python3 library.py a.db search 'é'", task, false},
		{"python3 library.py a.db search '図書館 🙂'", task, false},
		{"printf 'a\tb\n' > t.txt", task, false},
		{"python3 shop.py . invoice 20260101", task, false},
		{"printf 'a\r\nb\r\n' > t.txt", task + " A file may have the line ends of Windows (CRLF).", false},
		{"python3 isbn.py 9783161484100", "isbn.py NUMBER, such as 9780306406157", false},
		{"printf '10\u00a0000' > t.txt", "Amounts are written like 10\u00a0000.", false},
	} {
		if got := oddInput(c.commands, c.shown, "A book has a title and an author."); (got != "") != c.odd {
			t.Errorf("%.70q: %q", c.commands, got)
		}
	}
}

// P1153
func TestWhatTheRuleAsksForIsNoOddInput(t *testing.T) {
	const task = "`python3 div.py A B` divides two whole numbers. `python3 div.py 17 5`"
	huge, long := "python3 div.py 99999999999999999999 7", "python3 calc.py '"+strings.Repeat("(", 300)+"'"
	for _, c := range []struct {
		rule, commands string
		odd            bool
	}{
		{"A and B may be very large.", huge, false},
		{"Numbers of any size are divided exactly.", huge, false},
		{"A number may have up to 30 digits.", huge, false},
		{"There is no limit to how many brackets are open.", long, false},
		{"A line may be longer than the window.", long, false},
		{"It does not overflow.", huge, false},
		{"A and B may be very large.", "python3 div.py '9\u200b9' 7", true}, // the rule does not speak of signs
		{"R is printed also when it is 0.", huge, true},
		{"R is printed also when it is 0.", long, true},
		{"It reads as long as there are lines.", huge, true},
		{"The largest one comes first.", huge, true},
	} {
		if got := oddInput(c.commands, task, c.rule); (got != "") != c.odd {
			t.Errorf("%q, %.50q: %q", c.rule, c.commands, got)
		}
	}
	t.Setenv("UNTILDONE_WITHOUT", "asked-size")
	if oddInput(huge, task, "A and B may be very large.") == "" {
		t.Error("without the rule it is refused as before")
	}
}

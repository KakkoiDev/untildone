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
		if got := oddInput(c.commands, c.shown); (got != "") != c.odd {
			t.Errorf("%.70q: %q", c.commands, got)
		}
	}
}

package worker

import (
	"strings"
	"testing"
)

// A check with the 40 boxes of a board in it took hours to look at: each "[ " could begin a search of its own or be a word of the one before.
func TestOnlySearchesIsQuick(t *testing.T) {
	quick := onlySearches.Limited(200_000) // panics when it takes longer
	board := strings.Repeat("[ ] ", 40)
	for check, want := range map[string]bool{
		"grep -qF '" + board + "' out.txt || exit 1":               false,
		`test "` + board + `" = "$(python3 board.py | head -n 1)"`: false,
		"grep -qF '" + board + "' out.txt":                         true,
		"test -f a.py && grep -q 'def a' a.py; [ -s a.py ]":        true,
		"grep -q a a.py && python3 a.py":                           false,
		"test -f a.py;grep -q test a.py":                           true,
	} {
		if got := quick.Fullmatch(check) != nil; got != want {
			t.Errorf("%q: %v", check, got)
		}
	}
}

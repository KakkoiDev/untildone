package worker

import "testing"

func TestWordsOfTheTaskMayHaveTheValuesOfTheCase(t *testing.T) {
	const goal = "One line `error on line N: MESSAGE` is printed. A BOOK that is not there: only `cannot read line N` is printed, and it ends with exit code 1."
	for words, want := range map[string]bool{
		"cannot read line 2":                           true,
		"only `cannot read line 2` is printed":         true,
		"error on line 3: division by zero":            true,
		"Error on line 3: division by zero is printed": true,
		"cannot open line 2":                           false,
		"cannot read line":                             false, // nothing is filled in
		"a word that is not there":                     false, // BOOK does not stand in backticks
		"error on line 1 2 3 4 5 6 7 8 9 10 11 12 13":  false,
		"line 2": false,
	} {
		if got := filledIn(goal, words); got != want {
			t.Errorf("%s: %v", words, got)
		}
	}
}

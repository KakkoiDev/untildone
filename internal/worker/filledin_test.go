package worker

import (
	"strings"
	"testing"
	"time"
)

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

// A line of SQL in the task is words in capitals one after the other, and each may stand for one to six words: 28 words took 15 seconds, 50 would have taken hours.
func TestManyWordsInCapitalsAreLookedThroughAtOnce(t *testing.T) {
	const goal = "`SELECT NAME FROM BOOKS WHERE PRICE BETWEEN LOW AND HIGH ORDER BY NAME ASC LIMIT COUNT OFFSET START` is what it sends."
	ended := make(chan bool, 1)
	go func() { ended <- filledIn(goal, strings.Repeat("a book ", 25)) }()
	select {
	case got := <-ended:
		if got {
			t.Error("nothing of that is in the task")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no answer after 10 seconds")
	}
}

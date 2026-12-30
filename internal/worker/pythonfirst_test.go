package worker

import (
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func TestBloodIsWrittenWhereItIsAskedFor(t *testing.T) {
	for _, c := range []struct {
		goal, step, file string
		blood, says      bool // says: that Python is written
	}{
		{goal: "Make a tool that counts words", says: true},
		{goal: "Keep a list of blood pressure readings", says: true},
		{goal: "Write a program that explains a blood test", says: true},
		{goal: "Make `blood run . -- 3` print 9", blood: true, says: true},
		{goal: "Write words.py that counts words"},
		{goal: "Make a landing page in HTML"},
		{goal: "Count the words, in bash"},
		{goal: "Write words.blood", blood: true},
		{goal: "Count words, written in the Blood programming language", blood: true},
		{goal: "Count words in Blood", blood: true},
		{goal: "Make it faster", file: "main.blood", blood: true},
		{goal: "Make it faster", file: "main.py"},
		{goal: "Count words", step: "Write words.blood", blood: true, says: true},
	} {
		w, _ := idle(t, []task.Item{{Text: c.step + " "}}, func(int, *asked) answer { return answer{} })
		w.state.Goal = c.goal
		if c.file != "" {
			fill(t, w, map[string]string{c.file: "x\n"})
		}
		if got := w.wantsBlood(); got != c.blood {
			t.Errorf("%+v: blood is %v", c, got)
		}
		if got := w.inWhatLanguage() != ""; got != c.says {
			t.Errorf("%+v: says Python is %v", c, got)
		}
	}
}

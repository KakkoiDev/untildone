package worker

import (
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// failure names the way the check of a step fails now: two failures with the same name are the same failure.
//
// An output can hold something else each time: the name of a temporary file, a number of a process, a random order. An 8B model
// wrote the same wrong program again and again, and each time a new name in the message looked like progress. So a failure that
// looks new is measured once more, with the same files: what differs between the two says nothing about the work.
func (w *Worker) failure(step *task.Step) string {
	said := step.LastCheck
	if name, known := w.ways[said]; known {
		return name
	}
	text := steady(said)
	if said != "" && step.Check != "" && w.recheckCost < 3 {
		again, cost := *step, w.recheckCost
		if !w.measure(&again) {
			text = common(text, steady(again.LastCheck))
		}
		w.recheckCost = cost
	}
	if w.ways == nil {
		w.ways = map[string]string{}
	}
	w.ways[said] = digest(text)
	return w.ways[said]
}

// common is the part of two outputs that is in both.
func common(a, b string) string {
	if a == b {
		return a
	}
	one, two := py.Split(a), py.Split(b)
	if len(one) == len(two) {
		for n := range one {
			if one[n] != two[n] {
				one[n] = "#"
			}
		}
		return strings.Join(one, " ")
	}
	left := map[string]int{} // more or fewer words: whole lines, wherever they are
	for _, line := range py.Splitlines(b) {
		left[line]++
	}
	return strings.Join(keepIf(py.Splitlines(a), func(line string) bool {
		left[line]--
		return left[line] >= 0
	}), "\n")
}

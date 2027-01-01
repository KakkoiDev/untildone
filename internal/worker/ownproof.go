package worker

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule own-proof, a decision of the owner (2027-01-01): work that only the tests of the model itself prove is UNPROVEN. Who has understood the
// task wrongly writes the program and its test from the same wrong idea, and both agree.
//
// One proof of the person is enough for the whole work: their check, their example that a check compares with, or their tests. The parts that only
// the model tested are named in the report.

var anyTests = py.Compile(`\b(?:unittest|pytest|blood test)\b`)

// onlyOwnTests: something was tested, and nothing of the person had a part in it.
func (w *Worker) onlyOwnTests() bool {
	if ruleOff("own-proof") {
		return false
	}
	tested := false
	for _, s := range w.state.Steps {
		if s.Status != "done" || s.Check == "" || s.CheckFrom != "user" && s.CheckFrom != "model" {
			continue
		}
		if s.OwnCheck || s.CheckFrom == "user" && !w.state.Drafted || w.comparesWithPerson(s) || w.runsTestsOfPerson(s) {
			return false
		}
		tested = true
	}
	return tested
}

func (w *Worker) comparesWithPerson(s *task.Step) bool {
	return slices.ContainsFunc(comparedIn(s), func(c compared) bool { return w.isOfPerson(fileOf(c.answer)) })
}

// runsTestsOfPerson: the check starts tests, and a file with tests was there before the work and is as it was.
func (w *Worker) runsTestsOfPerson(s *task.Step) bool {
	began := w.space.Began(filepath.Join(w.store.Dir, "original"))
	made := func(name string) bool {
		if began != nil && (!began.File(name) || !began.Is(name, name)) { // a command made it or wrote it anew: `cat > test_stack.py`
			return true
		}
		return slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool { return slices.Contains(s.Creates, name) || slices.Contains(s.Touched, name) })
	}
	named := keepIf(pathWord.FindAll(s.Check), func(name string) bool { return isTest(filepath.Clean(name)) && w.exists(name) })
	if len(named) == 0 && anyTests.Search(s.Check) != nil {
		for _, path := range w.space.Files() {
			if name := w.space.Rel(path); isTest(name) {
				named = append(named, name)
			}
		}
	}
	return slices.ContainsFunc(named, func(name string) bool { return !made(strings.TrimPrefix(name, "./")) })
}

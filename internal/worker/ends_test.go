package worker

import (
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// The ways in which a step ends, after something came in between.

// TestAStepThatIsGivenUpAfterAKillKeepsItsBestVersion: the worker died in the middle of an attempt that had made the files worse. With no tries
// left the step was given up at once: the worse files stayed, a finished step stayed broken, and the copies of both were deleted.
func TestAStepThatIsGivenUpAfterAKillKeepsItsBestVersion(t *testing.T) {
	for how, next := range map[string]func(*Worker, *task.Step){
		"no tries are left": func(w *Worker, step *task.Step) { step.Turns = w.cfg.Effort; w.workOn(step) },
		"it crashed again and again": func(w *Worker, step *task.Step) {
			putFiles(t, w, map[string]string{".untildone/skip": ""})
			w.cfg.Rework = 0
			w.Run()
		},
	} {
		w := loop(t, task.Item{Text: "Write a.txt", Check: "grep -q 1 a.txt && grep -q 2 a.txt && grep -q 3 a.txt"}, task.Item{Text: "Write b.txt", Check: "grep -q b b.txt"})
		w.cfg.Effort = 30
		putFiles(t, w, map[string]string{"b.txt": "b\n"})
		step, other := w.state.Steps[0], w.state.Steps[1]
		other.Status = "done"
		a := began(w, step)
		step.Status, step.Attempts = "active", 1
		a.writes("a.txt", "1 2\n")
		a.writes("a.txt", "nothing\n")
		putFiles(t, w, map[string]string{"b.txt": "x\n"})

		next(w, step)
		if step.Status != "settled" {
			t.Errorf("%s: the step is %s", how, step.Status)
		}
		if text := whatIsIn(w, "a.txt"); text != "1 2\n" {
			t.Errorf("%s: a.txt is %q, the best version is lost", how, text)
		}
		if text := whatIsIn(w, "b.txt"); text != "b\n" {
			t.Errorf("%s: b.txt is %q, finished work stays broken", how, text)
		}
	}
}

// TestAStepWithoutAttemptsIsDoneWhenItsCheckPasses: a later step repaired what it lacked. The run ended as incomplete, with every check passing.
func TestAStepWithoutAttemptsIsDoneWhenItsCheckPasses(t *testing.T) {
	w := loop(t, task.Item{Text: "Write a.txt", Check: "grep -q 1 a.txt"})
	w.cfg.MaxAttempts = 2
	w.state.Steps[0].Attempts, w.state.Steps[0].Turns = 2, 9
	putFiles(t, w, map[string]string{"a.txt": "1\n"})
	if status := w.Run(); status != "done" {
		t.Errorf("every check passes, and the run is %s", status)
	}
}

// TestAStepThatWaitsForATestIsFinishedAtTheLimit: it was finished before a test for it was wanted. The time was over before one was written, and
// the run ended as incomplete.
func TestAStepThatWaitsForATestIsFinishedAtTheLimit(t *testing.T) {
	for how, limit := range map[string]func(*task.Config){
		"the time is up":       func(cfg *task.Config) { cfg.Deadline = task.Now() - 1 },
		"no attempts are left": func(cfg *task.Config) { cfg.MaxAttempts = 1 },
	} {
		w := loop(t, task.Item{Text: "Write a.txt"})
		putFiles(t, w, map[string]string{"a.txt": "1\n"})
		step := w.state.Steps[0]
		step.CheckFrom, step.Attempts, step.Turns = "none", 1, 1
		ProveIt(step)
		limit(w.cfg)
		if status := w.Run(); status != "done" || step.Status != "done" {
			t.Errorf("%s: the run is %s, the step is %s", how, status, step.Status)
		}
	}
}

// TestALaterPassOfAnotherCheckIsNotEarned: the tests of a step failed until they were dropped, and the check in their place failed until the step was
// given up. A later step made that one pass, and the last look called the step done, with tests that fail.
func TestALaterPassOfAnotherCheckIsNotEarned(t *testing.T) {
	for tests, want := range map[string]string{"assert 1 == 2": "finished", "assert 1 == 1": "done"} {
		w := loop(t, task.Item{Text: "Write a.py"})
		w.cfg.Rework = 0
		putFiles(t, w, map[string]string{"a.py": "x = 1\n", "test_a.py": "import unittest\nclass T(unittest.TestCase):\n    def test_it(self):\n        " + tests + "\n"})
		step := w.state.Steps[0]
		step.Check, step.CheckFrom, step.Dropped, step.DroppedSaid = "grep -q x a.py", "model", "python3 -m unittest -q test_a", "exit 1\nAssertionError"
		step.Status, step.Attempts, step.Turns, step.CheckTurn = "settled", 4, 30, 20
		if status := w.Run(); status != want {
			t.Errorf("%s: the run is %s, the step is %s with the check %s", tests, status, step.Status, step.Check)
		}
	}
}

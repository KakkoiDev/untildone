package ui

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/tui/internal/engine"
)

// Found by using it: a repair without a command gave a step without a check. The model never said that it was done, the report said
// "step 2 has no check and was not finished", and the page said below it that "its check does not pass".
func TestAStepWithoutACheckHasNoneThatFails(t *testing.T) {
	left := engine.Step{ID: 2, Text: "It should say good morning", CheckFrom: "none", Status: "settled", Attempts: 5, Turns: 32}
	if got := stepState(left); strings.Contains(got.words, "does not pass") || !strings.Contains(got.words, "no check") || got.mark != "~" {
		t.Errorf("%q %s", got.words, got.mark)
	}
	checked := left
	checked.Check, checked.CheckFrom = "grep -q morning hello.txt", "user"
	if got := stepState(checked); !strings.Contains(got.words, "its check does not pass") {
		t.Errorf("a check that fails is said to fail: %q", got.words)
	}

	// The same for the whole task, while there is no report that says it.
	task := engine.Task{Status: engine.Finished, Result: "finished, some checks do not pass", Project: engine.Project{Exists: true, Status: "finished",
		Steps: []engine.Step{{ID: 1, Status: "done", Check: "test -s hello.txt"}, left}}}
	if got := taskState(&task); strings.Contains(got.words, "does not pass") || got.words != "finished: 1 step without a check not finished" || got.mark != "~" {
		t.Errorf("%q %s", got.words, got.mark)
	}
	task.Project.Steps = append(task.Project.Steps, checked)
	if got := taskState(&task); got.words != "finished: 1 check does not pass, 1 step without a check not finished" {
		t.Errorf("%q", got.words)
	}
	// With a report, its words stand there, and the mark is the one of work that did not come through.
	task.Project.Steps = task.Project.Steps[:2]
	task.Project.Verdict, task.Project.Why = "FAILED", "step 2 has no check and was not finished."
	if got := taskState(&task); got.mark != "~" || got.words != "FAILED: step 2 has no check and was not finished." {
		t.Errorf("%q %s", got.words, got.mark)
	}
}

// On the page of the task the step says so too.
func TestThePageOfATaskSaysThatAStepHadNoCheck(t *testing.T) {
	const dir = "/home/ada/greeting"
	f := emptyFake()
	f.TaskList = []engine.Task{{ID: 1, Goal: "Write hello.txt", Dir: dir, Status: engine.Finished}}
	f.Projects = map[string]engine.Project{dir: {Exists: true, Status: "finished", Verdict: "FAILED", Why: "step 2 has no check and was not finished.", Steps: []engine.Step{
		{ID: 1, Text: "Write hello.txt", Check: "test -s hello.txt", CheckFrom: "user", Status: "done"},
		{ID: 2, Text: "It should say good morning", CheckFrom: "none", Status: "settled", Attempts: 5, Turns: 32}}}}
	s := newSim(t, f, 80, 24)
	s.see("FAILED")
	s.press("enter")
	s.see("2. It should say good morning", "never said to be done, and it has no check")
	if text := s.text(); strings.Contains(text, "its check does not pass") {
		t.Errorf("no check failed here:\n%s", text)
	}
}

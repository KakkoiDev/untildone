package worker

import (
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func TestTheTestsOfALaterStepAreNoCheckOfThisOne(t *testing.T) {
	w := planner(t, "a program, and its tests")
	w.state = &task.State{Steps: []*task.Step{
		{ID: 1, Text: "Write main.blood, with `namespace roman` as its first line."},
		{ID: 2, Text: "Write tests in roman_tests.blood, as test blocks in the same namespace."},
	}}
	first, second := w.state.Steps[0], w.state.Steps[1]
	for _, c := range []struct {
		check, left string
		refused     bool
	}{
		{"blood run -- 1 | grep -q I && { blood run -- 0; test $? -eq 1; } && blood test", "blood run -- 1 | grep -q I && { blood run -- 0; test $? -eq 1; }", false},
		{"blood test roman && blood run -- 1 | grep -q I", "blood run -- 1 | grep -q I", false},
		{"test -s main.blood && blood test && blood run -- 1", "test -s main.blood && blood run -- 1", false},
		{"blood run -- 1 | grep -q I", "blood run -- 1 | grep -q I", false},
		{"blood test", "blood test", true},
		{"{ blood run -- 1 && blood test; } | grep -q I", "{ blood run -- 1 && blood test; } | grep -q I", true},
	} {
		left, why := w.beforeTheTests(first, c.check)
		if left != c.left || (why != "") != c.refused {
			t.Errorf("%s\n -> %q, %q", c.check, left, why)
		}
		if left, why := w.beforeTheTests(second, c.check); left != c.check || why != "" {
			t.Errorf("the step that writes the tests: %s -> %q, %q", c.check, left, why)
		}
	}
	second.Status = "done"
	if left, why := w.beforeTheTests(first, "blood run -- 1 && blood test"); left != "blood run -- 1 && blood test" || why != "" {
		t.Errorf("the tests are written: %q, %q", left, why)
	}
}

func TestAFileOfALaterStepIsNoCheckOfThisOne(t *testing.T) {
	w := planner(t, "a program, and what it prints")
	w.state = &task.State{Steps: []*task.Step{
		{ID: 1, Text: "Write logstats.blood: `blood run logstats.blood -- access.log` prints how many requests there were."},
		{ID: 2, Text: "Then save what it prints for access.log in stats.txt."},
	}}
	first, second := w.state.Steps[0], w.state.Steps[1]
	run := "blood run logstats.blood -- access.log | grep -q '^200 '"
	for _, c := range []struct {
		check, left string
		refused     bool
	}{
		{run + " && test -s stats.txt && grep -q '^200 ' stats.txt", run, false},
		{"test -s stats.txt && " + run, run, false},
		{run, run, false},
		{run + " && echo 'a && b' | grep -q a", run + " && echo 'a && b' | grep -q a", false},
		{run + " && { test -s stats.txt; }", run, false},
		{"grep -q '^200 ' stats.txt", "grep -q '^200 ' stats.txt", true},
		{run + "; test -s stats.txt", run + "; test -s stats.txt", true},
		{"blood run logstats.blood -- access.log > stats.txt && test -s stats.txt", "blood run logstats.blood -- access.log > stats.txt && test -s stats.txt", false},
		{"grep -q 200 mystats.txt", "grep -q 200 mystats.txt", false},
	} {
		if left, why := w.beforeTheFile(first, c.check); left != c.left || (why != "") != c.refused {
			t.Errorf("%s\n -> %q, %q", c.check, left, why)
		}
		if left, why := w.beforeTheFile(second, c.check); left != c.check || why != "" {
			t.Errorf("the step that makes the file: %s -> %q, %q", c.check, left, why)
		}
	}
	first.Text += " It must also write stats.txt."
	check := run + " && test -s stats.txt"
	if left, why := w.beforeTheFile(first, check); left != check || why != "" {
		t.Errorf("this step names the file itself: %q, %q", left, why)
	}
}

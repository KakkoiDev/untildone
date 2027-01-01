package task

import (
	"os/exec"
	"testing"
)

// In `( … ) && …` bash forgets the `set -e` inside the brackets: what failed before the last command was passed over.
func TestTwoChecksOfAStepBothCountAlsoWithSetE(t *testing.T) {
	strict := "set -e\nfalse\ntrue"
	passes := func(check string) bool { return exec.Command("bash", "-o", "pipefail", "-c", check).Run() == nil }
	for _, check := range []string{
		both(strict, "true"),
		both("true", strict),
		both("set -eu; false; true", "true"),
		both(both("true", strict), "true"),
		both(both(strict, "true"), "true"),
		both("true", "false"),
		both("false", strict),
		both("set -e\ntrue", "false"),
	} {
		if passes(check) {
			t.Errorf("passes: %q", check)
		}
	}
	for _, check := range []string{both("set -e\ntrue", "true"), both(both("set -e\ntrue", "true; true"), "set -e\ntrue")} {
		if !passes(check) {
			t.Errorf("fails: %q", check)
		}
	}
}

package worker

import (
	"os"
	"slices"
	"strings"
)

// A rule can be switched off, to measure what it is worth by itself:
//
//	UNTILDONE_WITHOUT=closed,sound-plan untildone bench run cases --runs 5 --out without.jsonl
//
// Five rules were once added between two measurements, and the second measurement was no better than the first: nobody could
// say which of them helped and which did harm. A rule that is measured alone can be kept or thrown out for a reason. The
// journal names what is off (`worker_start`, `without`). Not for daily use: each rule is there because a run went wrong without it.
var Rules = []string{"closed", "examples-stay", "sound-plan", "both-ways", "strict-spaces", "right-file", "earned-done", "proven-only", "honest-words", "clean-proposals", "compiles-is-weak", "asked-plan", "users-words", "short-do", "not-the-task", "truth-stays", "first-difference", "no-theory", "straight-to-file", "short-action", "exact-ends", "typed-only", "runs-blood", "only-blood", "mend-line", "blood-reads", "as-told", "shown-program", "looked-up", "moved-on", "same-braces", "passed-on", "think-to-act", "act-now", "whole-source"}

// Without is the list of rules that are off, in the order of Rules; a name that is no rule is an error of the caller.
func Without() (off []string, unknown []string) {
	for _, name := range strings.FieldsFunc(os.Getenv("UNTILDONE_WITHOUT"), func(r rune) bool { return r == ',' || r == ' ' }) {
		if !slices.Contains(Rules, name) {
			unknown = append(unknown, name)
		}
	}
	for _, name := range Rules {
		if ruleOff(name) {
			off = append(off, name)
		}
	}
	return off, unknown
}

// shortAnswer: a question that wants a form filled in or one line is asked without thinking, also when the model may think. A 40B
// model thought for 70 seconds about each of them, mostly about what the question might mean: a third of the run was over
// before it wrote its first line. Where it acts or writes a file, thinking stays.
func shortAnswer() bool { return !ruleOff("think-to-act") }

func ruleOff(rule string) bool {
	return slices.Contains(strings.FieldsFunc(os.Getenv("UNTILDONE_WITHOUT"), func(r rune) bool { return r == ',' || r == ' ' }), rule)
}

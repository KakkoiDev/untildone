package worker

import (
	"os"
	"strings"
)

// A rule can be switched off, to measure what it is worth by itself:
//
//	UNTILDONE_WITHOUT=closed,sound-plan untildone bench run cases --runs 5 --out without.jsonl
//
// Five rules were once added between two measurements, and the second measurement was no better than the first: nobody could
// say which of them helped and which did harm. A rule that is measured alone can be kept or thrown out for a reason. The
// journal names what is off (`worker_start`, `without`). Not for daily use: each rule is there because a run went wrong without it.
var Rules = []string{"closed", "examples-stay", "sound-plan", "both-ways", "strict-spaces", "right-file", "earned-done", "proven-only", "honest-words", "clean-proposals", "compiles-is-weak", "asked-plan", "users-words", "short-do", "not-the-task", "truth-stays", "folder-input", "first-difference", "no-theory", "straight-to-file", "short-action", "exact-ends", "typed-only", "runs-blood", "only-blood", "mend-line", "blood-reads", "as-told", "text-is-bytes", "job-cards", "given-example", "url-example", "told-example", "final-look", "uses-input", "familiar-calls", "neither-again", "python-first", "parts-first", "mend-parts", "mend-earlier", "mend-later", "unasked-data", "tried-rules", "parts-in-sight", "missing-names", "hidden-error", "scratch-file", "parts-stay", "each-file", "several-stay", "all-in-sight", "last-words", "cut-at-quote", "linux-cat", "right-lines", "progress-earns", "room-to-run", "agreed-parts", "thought-plan", "own-names", "said-pair", "own-markup", "room-to-write", "shown-program", "looked-up", "moved-on", "same-braces", "passed-on", "think-to-act", "act-now", "whole-source", "write-quietly", "search-here", "line-above", "whole-commands", "starts-too", "brief-thought", "file-ends", "exit-code", "shown-test", "blood-checks", "broke-says", "fail-first", "byte-is-text", "package-run", "own-status", "shown-pair", "known-files", "made-before", "heard-first", "saved-output", "tests-stay", "shown-type", "time-share", "another-check", "later-tests", "where-it-stopped", "worked-out", "mended-drafts", "whole-examples", "whole-output", "required-files", "unseen-program", "later-examples", "own-answers", "used-there", "still-broken", "exit-meant", "plain-diff", "all-commands", "case-echo", "silent-refusal", "hinted", "suspects-first", "plan-gaps", "unrun-lines", "unrun-cases", "prose-rules", "plain-cases", "doubt-ends", "hands-free", "mend-not-add", "case-again", "second-case", "script-input", "same-rows", "data-afresh", "shown-refusal", "only-seen", "not-as-it-is", "says-untried", "empty-said", "case-runs-it", "garbled-case", "case-complete", "unasked-input", "linux-sed", "second-programs", "own-proof", "own-step", "words-in-source", "loaded-later", "stale-name", "server-loads", "rest-of-rules", "one-line", "said-otherwise", "own-venv", "test-of-all", "fine-is-fine", "no-blind-draws", "more-to-read", "words-stay", "other-languages", "other-lines", "said-commands", "kept-not-typed", "said-to-its-end", "named-tests", "case-example", "left-out-said", "wishes-counted", "long-line-marked", "started-program", "whole-answer", "lines-missing", "nothing-said", "answer-came", "kept-between", "to-the-end", "asks-for-answer", "same-folder", "aside-stays", "last-starts", "made-stays", "shell-words", "marks-back", "exit-in-test", "second-start", "other-arguments", "blind-write", "small-edits", "own-refusal", "real-data", "looks-on", "closing-thought", "checks-stay", "case-script", "sign-joined", "self-made", "unseen-signs", "piped-refusal", "program-inputs", "kept-as-told", "their-script", "wrapped-lines", "spoken-input", "asked-over-guess", "no-way-around", "not-from-before", "plain-messages", "missed-file", "broke-stays-said", "whole-task", "earlier-part", "checks-in-order", "plain-written", "lines-too-many", "no-session", "other-starts", "no-tests-ran", "other-tests", "brief-fits", "told-refusal", "plain-input", "only-exit", "case-in-folder", "part-is-used", "ordered-away", "name-as-told", "old-output", "not-in-pipe", "rules-go-on", "real-names", "only-the-end", "said-since", "left-example", "yes-counts", "third-judge", "stays-here", "starting-test", "same-way", "filled-in", "yes-seen", "own-example", "example-answer", "plan-places", "proof-stays", "ends-seen", "known-form", "errors-seen", "no-answer", "any-two-answers", "every-suspect", "task-decides", "every-example", "listed-files", "taken-away", "said-gone", "only-gone", "broken-again", "test-what-runs", "said-names", "returned-messages", "shown-thoughts", "thinks-when-stuck", "thinks-after-a-miss", "beside-lists", "asked-size", "untried-counts", "confined", "outside-said"}

// Without is the list of rules that are off, in the order of Rules; a name that is no rule is an error of the caller.
func Without() (off []string, unknown []string) {
	for _, name := range switches() {
		if !isSwitch(name) {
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
// before it wrote its first line. Where it acts, thinking stays.
func shortAnswer() bool { return !ruleOff("think-to-act") }

// writesQuietly: the content of a file is asked without thinking and with its code block opened, also when the model may think. It
// thought when it chose to write. Asked with thinking, a 40B model answered such a question with "<tool_call>" for ever, 4 times
// of 4, once after 83 seconds that had ended in the right decision; asked like this it wrote a program 4 times of 4, in 6 seconds.
func writesQuietly() bool { return !ruleOff("write-quietly") }

// RuleOff is for the rules of the other packages, such as plan-gaps.
func RuleOff(rule string) bool { return ruleOff(rule) }

func ruleOff(rule string) bool { return switchedOff(switches(), rule) }

func switches() []string {
	return strings.FieldsFunc(os.Getenv("UNTILDONE_WITHOUT"), func(r rune) bool { return r == ',' || r == ' ' })
}

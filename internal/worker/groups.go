package worker

import (
	"slices"
	"strings"
)

// Group is a number of rules with one purpose. Each rule is in exactly one, and a new one belongs to an old group or is not needed.
//
// There were 254 rules, each with a cause in some run, nearly none measured alone, and more than anybody can keep in mind: they broke each other.
// A group is switched and measured as a whole: UNTILDONE_WITHOUT=act, or UNTILDONE_WITHOUT=all,+act for the bare core and this one.
type Group struct {
	Name, Does string
	Rules      []string
}

var Groups = []Group{
	{"guard", "What is the person's, and what was finished, stays as it was", strings.Fields("truth-stays folder-input made-stays still-broken blind-write named-tests own-answers program-inputs tests-stay marks-back same-folder aside-stays checks-stay stays-here confined outside-said said-gone only-gone taken-away")},
	{"plan", "The task is cut into steps that fit it, and a big program into parts", strings.Fields("sound-plan asked-plan users-words short-do not-the-task unasked-data given-example parts-first agreed-parts thought-plan own-names own-markup part-is-used started-program last-starts ordered-away name-as-told plan-places listed-files said-names real-names brief-thought")},
	{"sight", "The model is shown what it needs: the whole task, the program it works on, its own last words", strings.Fields("parts-in-sight all-in-sight later-examples not-as-it-is left-out-said wishes-counted long-line-marked whole-task brief-fits broke-stays-said last-words more-to-read scratch-file proven-only")},
	{"act", "The model writes instead of looking and thinking", strings.Fields("shown-thoughts thinks-when-stuck thinks-after-a-miss straight-to-file each-file required-files no-blind-draws short-action typed-only think-to-act act-now write-quietly closing-thought file-ends small-edits mend-parts mend-earlier mend-later used-there missed-file right-file mend-not-add answer-came")},
	{"slips", "Small slips in a command or a file are mended or said, without a turn", strings.Fields("closed linux-sed linux-cat cut-at-quote search-here room-to-run room-to-write own-venv plain-messages same-rows time-share mend-line line-above mended-drafts same-braces")},
	{"explain", "A failing check says what is wrong", strings.Fields("first-difference no-theory missing-names stale-name hidden-error exit-meant earlier-part broke-says whole-commands exit-in-test only-the-end only-exit")},
	{"persist", "Work goes on as long as it gets farther, and nothing that is good is thrown away", strings.Fields("right-lines progress-earns parts-stay several-stay moved-on heard-first another-check earned-done examples-stay server-loads looks-on rules-go-on")},
	{"example", "The example of the person is the check", strings.Fields("both-ways strict-spaces exact-ends url-example told-example neither-again said-pair shown-pair said-otherwise said-commands said-to-its-end wrapped-lines same-way plain-written plain-diff piped-refusal shown-refusal saved-output worked-out whole-examples left-example every-example proof-stays other-starts no-session plan-gaps")},
	{"proof", "A check that proves nothing does not count", strings.Fields("honest-words clean-proposals compiles-is-weak whole-source own-status known-files made-before later-tests only-seen other-languages their-script no-way-around own-proof own-step words-in-source loaded-later other-tests no-tests-ran not-in-pipe not-from-before old-output second-start data-afresh kept-between kept-as-told checks-in-order")},
	{"inputs", "The finished program is tried with other input than the example", strings.Fields("final-look uses-input script-input spoken-input other-arguments other-lines one-line kept-not-typed hands-free empty-said")},
	{"rules", "Each rule of the task is tried with a case", strings.Fields("tried-rules unseen-program whole-output all-commands case-echo silent-refusal hinted suspects-first unrun-lines unrun-cases prose-rules plain-cases doubt-ends case-again second-case says-untried case-runs-it garbled-case case-complete unasked-input second-programs rest-of-rules case-example whole-answer lines-missing nothing-said to-the-end asks-for-answer shell-words own-refusal real-data case-script sign-joined self-made unseen-signs asked-over-guess lines-too-many told-refusal plain-input case-in-folder third-judge filled-in own-example example-answer ends-seen known-form errors-seen no-answer any-two-answers every-suspect task-decides broken-again returned-messages beside-lists asked-size untried-counts")},
	{"rework", "What a person says of the finished work is repaired and kept", strings.Fields("fail-first test-of-all fine-is-fine words-stay said-since yes-counts yes-seen starting-test test-what-runs")},
	{"blood", "Programs in the Blood language", strings.Fields("runs-blood only-blood blood-reads as-told text-is-bytes job-cards familiar-calls python-first shown-program looked-up passed-on starts-too exit-code shown-test blood-checks byte-is-text package-run shown-type where-it-stopped")},
}

// everyRule stands for all groups in UNTILDONE_WITHOUT.
const everyRule = "all"

// groupOf is the name of the group of a rule.
func groupOf(rule string) string {
	for _, g := range Groups {
		if slices.Contains(g.Rules, rule) {
			return g.Name
		}
	}
	return ""
}

// isSwitch: this word may stand in UNTILDONE_WITHOUT: a rule, a group, or all. With a + before it, it stays on whatever else is said.
func isSwitch(word string) bool {
	word = strings.TrimPrefix(word, "+")
	return word == everyRule || slices.Contains(Rules, word) || slices.ContainsFunc(Groups, func(g Group) bool { return g.Name == word })
}

// switchedOff says what the words of UNTILDONE_WITHOUT mean for one rule.
func switchedOff(words []string, rule string) bool {
	group := groupOf(rule)
	on := slices.Contains(words, "+"+rule) || group != "" && slices.Contains(words, "+"+group)
	return !on && (slices.Contains(words, rule) || slices.Contains(words, everyRule) || group != "" && slices.Contains(words, group))
}

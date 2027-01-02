package worker

import (
	"cmp"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule tried-rules. An example proves what it shows. A program of 300 lines printed a whole example rightly, five times out of five,
// and two of the rules in its task were broken: the example did not reach them. So when everything passes, the model goes through the
// rules of the task, one at a time, with the program in front of it, and writes down a case that breaks the rule: commands, and what
// they must print.
//
// Its word is not enough. Asked so, a 40B model finds a case for nearly every rule of a program that is right. So the commands are run,
// and only a difference counts. Then the model sees both outputs without being told which one the program printed, twice, the other way
// round the second time, and says which one the task wants. A case stands when no answer is against it.
//
// What stands is written into the project as rule-1.sh and rule-1.out, and is repaired like a check that fails. It remains the opinion
// of a model: when the repair does not come, the work is unproven, not failed.

const (
	fewestRules  = 3 // of a list; with fewer the sentences are the rules
	mostRules    = 12
	mostCases    = 3
	caseSeconds  = 20.0
	rulesMinutes = 20.0
)

var (
	itemBegins = regexp.MustCompile(`^(?:[-*]|\d+[.)]) +(\S.*)$`)
	// "a.txt is an example, and a.out is what is printed for it" says where things are, and no rule
	tellsOfExample = regexp.MustCompile(`(?i)\b(?:is|are) (?:an? |the )?examples?\b|\bis what (?:is|must be|comes|it) `)
	missesFile     = regexp.MustCompile(`No such file or directory|command not found`)
)

// rulesOf are the points of a list in the task.
func rulesOf(goal string) (rules []string) {
	open := false
	for _, line := range strings.Split(goal, "\n") {
		if m := itemBegins.FindStringSubmatch(line); m != nil {
			rules, open = append(rules, m[1]), true
		} else if open && strings.HasPrefix(line, " ") && py.Strip(line) != "" {
			rules[len(rules)-1] += " " + py.Strip(line)
		} else {
			open = false
		}
	}
	return rules
}

var sentenceStops = regexp.MustCompile(`([.!?])\s+`) // and not at a `;`: what a task says of a program is full of them

// besidesOf are the sentences of a task that stand outside of its lists. The rule beside-lists: a task with a list says rules in sentences too.
// "When END is earlier than START, the work went on past midnight" stood between two lists, only the points of the lists had a case, and a
// program that added one hour and not 24 was a SUCCESS with "6 of the 6 rules in the task". They are rules as in a task without a list
// (sentencesOf), and come after the points. What leads to a list (it ends with `:`), a heading, a table and what stands between ``` are none.
func besidesOf(goal string) (rules []string) {
	var rows []string
	fenced, listed := false, false
	for _, line := range append(strings.Split(goal, "\n"), "") {
		item := itemBegins.MatchString(line) || listed && strings.HasPrefix(line, " ")
		if strings.HasPrefix(line, "```") {
			fenced = !fenced
		} else if !fenced && !item && py.Strip(line) != "" && !strings.ContainsAny(line[:1], "#|") {
			rows, listed = append(rows, line), false
			continue
		}
		listed = item || listed && py.Strip(line) == ""
		for _, sentence := range strings.Split(sentenceStops.ReplaceAllString(flat(strings.Join(rows, " ")), "$1\n"), "\n") { // the paragraph ends here
			if saysARule(sentence) && !strings.HasSuffix(sentence, ":") {
				rules = append(rules, sentence)
			}
		}
		rows = nil
	}
	return rules
}

// saysARule: a sentence says something that can be tried. One of under five words mostly does not ("Write div.py."), and
// "a.txt is an example, and a.out is what is printed for it" says where things are.
func saysARule(sentence string) bool {
	return len(py.Split(sentence)) >= 5 && !tellsOfExample.MatchString(sentence)
}

// sentencesOf are the rules of a task without a list. The rule prose-rules: "a small task says everything in its example" was wrong. Of 50
// small apps the two that ended with a false SUCCESS each broke a sentence that the example does not reach ("each line that is exactly OLD",
// "how many different ones"), and the rules were never tried, because the task had no list.
func sentencesOf(goal string) (rules []string) {
	for _, sentence := range split(sentenceEnd, flat(goal)) {
		if sentence = py.Strip(sentence); saysARule(sentence) {
			rules = append(rules, sentence)
		}
	}
	return rules
}

// What a step that the harness added begins with.
const (
	casesSay  = "The example comes out right, but these rules of the task do not hold yet:"
	waitsSays = "The program of step %d waits for its standard input, which the task does not speak of: in a terminal it stands still. " +
		"Find where it reads the standard input and take that out; everything else stays as it is."
)

// OfCases and OfWaiting are the steps that the harness added for cases of the model and for a program that waits, also when the person has said
// since that the result is right: then they are no guess any more (TakeUp), and their words are still not those of the person.
func OfCases(step *task.Step) bool { return step.Suspected || strings.HasPrefix(step.Text, casesSay) }

func OfWaiting(step *task.Step) bool {
	return step.Waits || strings.HasSuffix(step.Text, waitsSays[strings.Index(waitsSays, " waits"):])
}

// provenRun is the finished step whose program is compared with an example, and the command of the example: the last one, which in a project
// of several steps has the most of the program in it.
//
// The rule own-example: when cases of the model were repaired, the last one was the script of such a case. The rules whose turn came after that were
// judged with this beside them in place of the example of the person, and a case that the example refutes stood: a right program was UNPROVEN.
func (w *Worker) provenRun() (*task.Step, string) {
	steps := slices.Clone(w.state.Steps)
	if !ruleOff("plain-diff") {
		slices.Reverse(steps)
	}
	for _, s := range steps {
		if OfCases(s) && !ruleOff("own-example") {
			continue
		}
		if found := comparedIn(s); s.Status == "done" && len(found) > 0 {
			return s, found[0].command
		}
	}
	return nil, ""
}

// shownAnswer is what the person says comes out of the command of the example: a file, or the first files of a folder. "" when it is not theirs.
//
// The rule example-answer: who judges a case saw the input of the example and not what comes out. The task said "prints `**ROLE:** CONTENT`", the
// example `**user:** Hello!`, and both judges wanted `**USER:**`: the case stood, and a right program was UNPROVEN.
func (w *Worker) shownAnswer(step *task.Step, command string) (out string) {
	began := w.space.Began(filepath.Join(w.store.Dir, "original"))
	theirs := func(name string) bool {
		return !caseFile.MatchString(strings.TrimSuffix(name, ".out")+".sh") && (began != nil && began.File(name) || w.space.IsProtected(name))
	}
	for _, c := range comparedIn(step) {
		answer := filepath.Clean(strings.Trim(c.answer, `'"`))
		if c.command != command || !filepath.IsLocal(answer) || ruleOff("example-answer") {
			continue
		}
		names, most := []string{answer}, 1500
		if isFolder(under(w.space.Root, answer)) {
			names, most = firstOf(keepIf(w.filesOf([]string{answer}), theirs), 8), 400
		}
		for _, name := range names {
			if text, ok := readStrict(under(w.space.Root, name)); ok && theirs(name) {
				out += fmt.Sprintf("\n--- %s\n%s", name, clipHead(text, most))
			}
		}
		if out != "" {
			return "\n\nWHAT COMES OUT THERE, and it is right:" + out
		}
	}
	return ""
}

// tryRules adds a step for the cases that stand. It says whether there is one.
//
// The rule to-the-end: the look at the rules ended after 20 minutes and after 12 rules, and what was left was only named: a SUCCESS that nobody
// could be sure of. Correct comes before fast, so it goes on, round after round, as long as each round leaves fewer rules than the one before.
// What is left even then, or could not be looked at, makes the verdict UNPROVEN (state: `unsure`).
func (w *Worker) tryRules() bool {
	if ruleOff("to-the-end") || ruleOff("rest-of-rules") {
		return w.tryRound()
	}
	w.noLook = false
	for {
		w.brokenAgain()
		before, began := len(w.state.RulesLeft), w.state.RulesTried
		if w.tryRound() {
			return true // the repair comes first; then the look goes on
		}
		if left := len(w.state.RulesLeft); left == 0 || began && left >= before || w.cfg.Over(0) || w.cfg.Left() < 120 {
			break
		}
	}
	if n := len(w.state.RulesLeft); n > 0 {
		w.state.Unsure = fmt.Sprintf("%d %s of the task %s not tried to the end", n, map[bool]string{true: "rule", false: "rules"}[n == 1], map[bool]string{true: "was", false: "were"}[n == 1])
	} else if w.noLook || slices.ContainsFunc(w.state.Looked, func(line string) bool { return strings.HasPrefix(line, notTried) }) {
		w.state.Unsure = "the rules of the task were not tried"
	} else if n := rulesWithoutCase(w.state); n > 0 && !ruleOff("untried-counts") {
		w.state.Unsure = fmt.Sprintf("%s%d %s of the task", noCaseUnsure, n, map[bool]string{true: "rule", false: "rules"}[n == 1])
	} else {
		w.state.Unsure = ""
	}
	w.save()
	return false
}

// The rule untried-counts. A rule for which the model wrote no case, or none that could be run, was named in the report, and the run was a SUCCESS:
// "A and B may be very large" had its case refused twice, and a program that divided as floats was called right. Nobody has tried such a rule, as
// nobody has tried one whose turn did not come, so the verdict is the same: UNPROVEN, and the first line says for how many.
const (
	noCaseSays   = "NOT TRIED: no case could be run for " // in Looked: N of the M rules in the task, and their words
	noCaseUnsure = "no case could be run for "            // in Unsure: N rules of the task
	noCaseYes    = "You said that the result is right, so this does not count: no case could be run for "
)

// rulesWithoutCase is how many rules of the task had no case that could be run, by what the report says of them.
func rulesWithoutCase(state *task.State) (n int) {
	for _, line := range state.Looked {
		if rest, is := strings.CutPrefix(line, noCaseSays); is {
			count, _, _ := strings.Cut(rest, " ")
			one, _ := strconv.Atoi(count)
			n += one
		}
	}
	return n
}

// NoCaseOnly: nobody can be sure of the run only because rules had no case that could be run. Another run does not try these again.
func NoCaseOnly(state *task.State) bool { return strings.HasPrefix(state.Unsure, noCaseUnsure) }

// YesToNoCase: the person has looked at the result and says that it is right (`queue rework ID --accept`). Then the rules for which no case could be
// run do not make it unproven any more, as the cases of the model that it does not pass do not (yes-counts). The report still names them. It says
// whether there were any.
func YesToNoCase(state *task.State) (any bool) {
	for i, line := range state.Looked {
		if rest, is := strings.CutPrefix(line, noCaseSays); is {
			state.Looked[i], any = noCaseYes+rest, true
		}
	}
	if any && NoCaseOnly(state) {
		state.Unsure = ""
	}
	return any
}

// brokenAgain puts the rules in line once more that a case found broken and that were repaired since. The rule broken-again: one point of a task
// often asks for several things, and its first mistake hides the next. Of a site builder the point about the marks in a text was found broken by
// one mistake, that was repaired, and the rule counted as tried: marks within marks were never looked at, a false SUCCESS. Each rule once.
func (w *Worker) brokenAgain() {
	if ruleOff("broken-again") || !w.state.RulesTried || len(w.state.RulesLeft) > 0 {
		return
	}
	var again []string
	rules := w.allRules()
	for _, rule := range rules {
		repaired := func(s *task.Step) bool {
			_, script, told := strings.Cut(s.Text, "\n- "+py.Head(rule, 200)+" (")
			script, _, _ = strings.Cut(script, ")")
			return s.Suspected && s.Status == "done" && told && strings.Contains(s.Check, script) // its text may name a case that is open still
		}
		if !slices.Contains(w.state.RulesAgain, rule) && slices.ContainsFunc(w.state.Steps, repaired) {
			again = append(again, rule)
		}
	}
	if len(again) > 0 {
		w.state.RulesAgain = append(w.state.RulesAgain, again...)
		w.noTurn(again, len(rules), "a mistake in it was repaired, and then nobody looked at it again")
		w.save()
	}
}

// allRules are the points of the task and the sentences beside its lists, or all its sentences when it has no list.
func (w *Worker) allRules() []string {
	rules := rulesOf(w.state.Goal)
	if len(rules) < fewestRules && !ruleOff("prose-rules") {
		return sentencesOf(w.state.Goal)
	} else if len(rules) < fewestRules {
		return nil
	}
	if !ruleOff("beside-lists") {
		rules = append(rules, besidesOf(w.state.Goal)...)
	}
	return rules
}

// RoomForRules is the smallest context window in which the rules of a task are tried.
const RoomForRules = roomToAgree

const (
	notTried = "The rules of the task were NOT tried: "
	noTime   = "there was not enough time left for it (--hours)"
	noRoom   = "the programs are too long for the context window of the model (--ctx)"
)

// TooLongForRules: the rules were not tried because the programs do not fit into the window.
func TooLongForRules(state *task.State) bool { return slices.Contains(state.Looked, notTried+noRoom) }

// LookLeft is how much of the last look at a finished program a run with more time would still do: the rules whose turn did not come, or more
// than all of them when it was not begun. 0: nothing, or time is not what it wants.
func LookLeft(state *task.State) int {
	switch {
	case state.Status != "done":
		return 0
	case state.LookSkipped || slices.Contains(state.Looked, notTried+noTime):
		return 1 + len(state.Goal) // no task has so many rules
	}
	return len(state.RulesLeft)
}

func (w *Worker) tryRound() bool {
	rules := w.allRules()
	step, command := w.provenRun()
	all := len(rules)
	again := w.state.RulesTried && len(w.state.RulesLeft) > 0 && (w.state.RulesBegan <= 2 || w.state.RulesAnew) && !ruleOff("rest-of-rules")
	if again {
		rules = w.state.RulesLeft
	}
	if ruleOff("tried-rules") || w.state.RulesTried && !again || len(rules) == 0 && (len(w.state.Unrun) == 0 || ruleOff("unrun-cases")) || step == nil {
		return false
	}
	// A person who reads SUCCESS has to know that the best search for mistakes was not made.
	untried := func(why string) bool {
		w.noLook = true                                                                                           // the verdict does not hang on whether the reason is named (says-untried)
		if line := notTried + why; !again && !slices.Contains(w.state.Looked, line) && !ruleOff("says-untried") { // again: which ones is said already
			w.state.Looked = append(w.state.Looked, line)
			w.save()
		}
		return false
	}
	if w.cfg.Ctx < roomToAgree {
		return untried(fmt.Sprintf("that needs a context window of %d, and the model had %d (--ctx)", roomToAgree, w.cfg.Ctx))
	}
	if w.cfg.Left() < 120 {
		return untried(noTime)
	}
	programs := keepIf(w.programs(), func(name string) bool { return !isTest(name) && !w.space.IsProtected(name) })
	room := int(float64(w.cfg.Ctx-w.cfg.ReplyTokens-1024)*2.5) - 9000
	code := ""
	for _, name := range programs {
		source, _ := readStrict(under(w.space.Root, name))
		code += fmt.Sprintf("--- %s\n%s\n", name, strings.TrimRight(source, "\n"))
	}
	if len(programs) == 0 {
		return false
	}
	if py.Len(code) > room { // half a program cannot be judged
		return untried(noRoom)
	}
	// Once more when the worker was killed in the middle, and not for ever. Without that a case that stood was forgotten: SUCCESS.
	r := w.goneOn(rules)
	w.forgetCases(r.checks...)
	if r.farther() { // what gets farther each time comes to its end
		w.state.RulesBegan = min(w.state.RulesBegan, 1)
	}
	if w.state.RulesAnew {
		w.state.RulesBegan, w.state.RulesAnew = 0, false
	}
	if w.state.RulesBegan++; w.state.RulesBegan > 2 && again {
		w.forgetCases()
		w.endRound(r)
		w.save()
		return false
	} else if w.state.RulesBegan > 2 { // not noted as tried: the next run of a person tries them
		w.forgetCases()
		w.endRound(r)
		w.state.Looked = append(w.state.Looked, notTried+"the run was interrupted there twice")
		w.save()
		return false
	}
	w.keepRound(r)
	w.save()
	used := command
	for _, word := range pathWord.FindAll(command) {
		if text, ok := readStrict(under(w.space.Root, word)); ok && !slices.Contains(programs, word) {
			used += fmt.Sprintf("\n--- %s\n%s", word, clipHead(text, 1500))
		}
	}
	for _, word := range firstOf(py.Split(command), 20) { // a folder that the example is about
		inside, _ := os.ReadDir(under(w.space.Root, word))
		for _, f := range firstOf(inside, 8) {
			if text, ok := readStrict(filepath.Join(under(w.space.Root, word), f.Name())); ok && filepath.IsLocal(word) && word != "." && !f.IsDir() {
				used += fmt.Sprintf("\n--- %s/%s\n%s", strings.TrimSuffix(word, "/"), f.Name(), clipHead(text, 400))
			}
		}
	}
	blind := fmt.Sprintf("TASK\n%s\n\nHOW IT IS USED\n%s\n\n", w.goalNow(), used+w.shownAnswer(step, command))
	about := fmt.Sprintf("TASK\n%s\n\nTHE PROGRAM\n%s\nHOW IT IS USED\n%s\n\n", w.goalNow(), code, used)
	until := time.Now().Add(time.Duration(min(rulesMinutes*60, w.cfg.Left()/2) * float64(time.Second)))
	if w.casesUntil = until; r.done == 0 {
		w.untried, w.doubted, w.unclear, w.unjudged = nil, nil, nil, nil
	}
	if !again && !r.places {
		r.checks, r.told = w.tryPlaces(about, blind, until)
		r.places = true
		w.further(r)
	}
	checks, told, waiting, tried, broken := r.checks, r.told, r.waiting, r.tried, r.broken
	judged := r.known // also by the first of two cases, when the second could not be run
	// A case whose judges were cut off by the limit of the run was said to hold: a rule that the program broke, the last one, was a SUCCESS.
	cutOff := func(check string, untried int) bool {
		if check != "" || !w.cfg.Over(0) {
			return false
		}
		w.untried = w.untried[:untried]
		return true
	}
	for _, rule := range firstOf(rules, mostRules)[min(tried, mostRules):] {
		if len(checks) >= mostCases || time.Now().After(until) || w.cfg.Over(0) {
			break
		}
		tried++
		var later *[]caseLater
		if !ruleOff("suspects-first") {
			later = &waiting
		}
		untried, others, unjudged := len(w.untried), len(waiting), len(w.unjudged)
		check, tale := w.tryCase(about, blind, rule, "", nil, later, w.freeCase())
		if check != "" {
			checks, told, broken[rule] = append(checks, check), append(told, tale), true
		} else if !slices.ContainsFunc(waiting[others:], func(c caseLater) bool { return c.spare == 0 }) && cutOff(check, untried) {
			tried--
			break
		}
		judged[py.Head(rule, 120)] = len(w.untried) == untried && len(waiting) == others && len(w.unjudged) == unjudged
		r.checks, r.told, r.waiting, r.tried = checks, told, waiting, tried
		w.further(r)
	}
	left, why := rules[tried:], "the time for it was over"
	if len(checks) >= mostCases {
		why = fmt.Sprintf("%d others were found broken before", mostCases)
	} else if tried >= mostRules {
		why = fmt.Sprintf("no more than %d have it in one go", mostRules)
	}
	if len(left) == 0 { // every rule had a case: what ends the look now is known only after the cases that wait
		why = ""
	}
	slices.SortStableFunc(waiting, func(a, b caseLater) int { return cmp.Compare(a.spare, b.spare) })
	for n, c := range waiting {
		if n < r.judged { // by a worker that was killed then
			continue
		}
		same := func(o caseLater) bool {
			return o.spare == 0 && o.rule == c.rule && fmt.Sprint(o.found.Get("commands")) == fmt.Sprint(c.found.Get("commands"))
		}
		// The first case of a rule whose second one was judged, or is the same. When the second could not even be run, the first is all there is of the
		// rule: passed over at the limit, the rule was no longer among those that nobody had come to, and a program that broke it was a SUCCESS.
		if c.spare > 0 && (broken[c.rule] || slices.ContainsFunc(waiting, same)) {
			continue
		}
		if c.spare > 0 && (judged[py.Head(c.rule, 120)] || slices.Contains(left, c.rule)) && (len(checks) >= mostCases || time.Now().After(until) || w.cfg.Over(0)) {
			continue
		}
		if len(checks) >= mostCases || time.Now().After(until) || w.cfg.Over(0) {
			// The program printed what the model expected, and both can be wrong. In a library that was a false SUCCESS 3 of the 12 rules ended here,
			// and the report counted them as tried.
			if ruleOff("rest-of-rules") {
				w.log("rule_tried", "rule", py.Head(c.rule, 120), "case", c.found.Get("case"), "stands", false, "why", "holds")
			} else if !broken[c.rule] {
				w.log("rule_tried", "rule", py.Head(c.rule, 120), "case", c.found.Get("case"), "stands", false, "why", "not judged")
				left, tried = append(slices.Clone(left), c.rule), tried-1
			}
			continue
		}
		untried, unjudged := len(w.untried), len(w.unjudged)
		check, tale := w.tryCase(about, blind, c.rule, "", c.found, nil, w.freeCase())
		if check != "" {
			checks, told, broken[c.rule] = append(checks, check), append(told, tale), true
		} else if c.spare == 0 && cutOff(check, untried) {
			left, tried = append(slices.Clone(left), c.rule), tried-1
		} else if check != "" || !w.cfg.Over(0) { // else the limit of the run cut its judges off
			judged[py.Head(c.rule, 120)] = judged[py.Head(c.rule, 120)] || len(w.untried) == untried && len(w.unjudged) == unjudged
		}
		r.checks, r.told, r.judged = checks, told, n+1
		w.further(r)
	}
	if silent := keepIf(rules, func(rule string) bool { // no answer came about its case, and no other case of it was judged
		name := py.Head(rule, 120)
		return slices.Contains(w.unjudged, name) && !judged[name] && !broken[rule] && !slices.Contains(left, rule)
	}); len(silent) > 0 {
		if len(left) == 0 && time.Now().Before(until) {
			why = "no answer came to what the program must print"
		}
		left, tried = slices.Concat(left, silent), tried-len(silent)
	}
	w.untried = slices.DeleteFunc(unique(w.untried), func(rule string) bool {
		named := func(of string) bool { return py.Head(of, 120) == rule }
		return judged[rule] || slices.ContainsFunc(left, named) || slices.ContainsFunc(rules, func(of string) bool { return broken[of] && named(of) }) // these have a case
	})
	if why == "" && len(checks) >= mostCases {
		why = fmt.Sprintf("%d others were found broken before", mostCases)
	} else if why == "" {
		why = "the time for it was over"
	}
	// In 36 of 62 runs with a real model a case was empty or could not be run, and the report said that its rule had been tried.
	if tried -= len(w.untried); len(rules) > 0 && (tried > 0 || len(told) > 0) {
		of := fmt.Sprintf("%d of the %d rules in the task", tried, all)
		if len(w.state.RulesAgain) > 0 { // else "1 of the 3 rules" stood twice, and who reads it takes them for two different ones
			of = fmt.Sprintf("Once more, after the repair: %d of the rules", tried)
		}
		w.state.Looked = append(w.state.Looked, fmt.Sprintf("%s%s%s", of, ThoughtUpCases, cmp.Or(strings.Join(told, "; "), "none was found broken")))
	}
	if len(w.untried) > 0 {
		w.state.Looked = append(w.state.Looked, fmt.Sprintf("%s%d of the %d rules in the task: %s", noCaseSays, len(w.untried), all, strings.Join(w.untried, "; ")))
	}
	w.noTurn(left, all, why)
	w.state.RulesTried = true
	w.endRound(r)
	w.log("rules_tried", "rules", all, "tried", tried, "broken", len(checks), "untried", len(w.untried), "left", len(left))
	if len(checks) == 0 {
		w.save()
		return false
	}
	for _, script := range ruleCase.FindAllString(strings.Join(checks, " "), -1) { // only now: what a killed worker leaves is no part of a check
		w.guardCase(script, strings.TrimSuffix(script, ".sh")+".out")
	}
	var sure, doubted, open, sureTold, doubtedTold, openTold []string
	for i, check := range checks {
		if slices.Contains(w.unclear, check) {
			open, openTold = append(open, check), append(openTold, told[i])
		} else if slices.Contains(w.doubted, check) {
			doubted, doubtedTold = append(doubted, check), append(doubtedTold, told[i])
		} else {
			sure, sureTold = append(sure, check), append(sureTold, told[i])
		}
	}
	add := func(checks, told []string) *task.Step {
		last := 0
		for _, s := range w.state.Steps {
			last = max(last, s.ID)
		}
		w.store.AddStep(last+1, casesSay+"\n- "+strings.Join(told, "\n- ")+
			"\nRepair the program so that they hold, and everything else stays as it is.", strings.Join(checks, " && "), "model")
		added := w.state.Steps[len(w.state.Steps)-1]
		added.Added, added.Suspected, added.Creates = true, true, programs
		return added
	}
	if len(sure) > 0 {
		add(sure, sureTold)
	}
	// A case with what the task seems to rule out is no reason to change the program, and none to forget the case: two of 25 good ones were
	// doubted as well. It stays, nobody works on it, and the person decides. With such a case a run is never a SUCCESS.
	leave := func(checks, told []string, why string) {
		if len(checks) > 0 {
			step := add(checks, told)
			w.check(step)
			step.Final = true
			w.settle(step, why)
		}
	}
	leave(doubted, doubtedTold, doubtedWhy)
	leave(open, openTold, openWhy) // the same for one about which the answers do not agree
	w.save()
	return true
}

const turnNotCome = "NOT TRIED to the end"

// RulesOfBefore: what was tried of the rules was tried on the program from before the words of a person. What nobody has tried is still not
// tried: without that, a program that broke such a rule was a SUCCESS as soon as the person asked for something else.
func RulesOfBefore(state *task.State) {
	state.Unsure = ""
	if ruleOff("to-the-end") {
		state.RulesLeft = nil
	}
	if slices.ContainsFunc(state.Looked, func(line string) bool { return strings.HasPrefix(line, notTried) }) {
		state.RulesTried = false // an older version noted a look that was given up as made
	}
	state.Looked = keepIf(state.Looked, func(line string) bool { return len(state.RulesLeft) > 0 && strings.HasPrefix(line, turnNotCome) })
}

// goalNow is the task with what the person said since (the rule said-since): the rules are tried after these words too, and a case must not want
// back what the person had changed.
func (w *Worker) goalNow() string {
	goal, said := clipHead(w.state.Goal, 6000), []string{}
	for _, s := range w.state.Steps {
		words := s.Said
		if s.Added && !OfCases(s) && !OfWaiting(s) {
			words = s.Text
		}
		if words != "" && !slices.Contains(said, words) {
			said = append(said, words)
		}
	}
	if len(said) == 0 || ruleOff("said-since") {
		return goal
	}
	return goal + "\n\nSINCE THEN THE PERSON SAID, and it counts before what stands above:\n- " + clipHead(strings.Join(said, "\n- "), 1500)
}

// noTurn keeps the rules that nobody came to, or whose case was run and not judged. The rule rest-of-rules: the look at the rules ends with the third case that stands, and with
// its time. Of a program with many mistakes three were repaired, all checks passed, and it was a SUCCESS: the rules after the third were never
// tried. Of 12 rules in a task of several parts 8 or 9 had their turn, and "8 of the 12 rules: none was found broken" did not say which.
// So they are named, and when the repair is done, or the task is run again, the look goes on with them.
func (w *Worker) noTurn(left []string, all int, why string) {
	if ruleOff("rest-of-rules") {
		return
	}
	w.state.Looked = keepIf(w.state.Looked, func(line string) bool { return !strings.HasPrefix(line, turnNotCome) })
	if w.state.RulesLeft = slices.Clone(left); len(left) == 0 {
		return
	}
	w.state.RulesBegan = 0 // the next round may be killed twice as well
	var names []string
	for _, rule := range left {
		names = append(names, py.Head(rule, 120))
	}
	w.state.Looked = append(w.state.Looked, fmt.Sprintf("%s (%s): %d of the %d rules in the task: %s", turnNotCome, why, len(left), all, strings.Join(names, "; ")))
}

var caseFile = regexp.MustCompile(`^rule-\d+\.sh$`)

const caseNote = "# Start it in the project folder. It works on a copy. What it must print is in "

// forgetCases takes away the files of cases that a worker was killed over: no check uses them, and they were not there when the task began.
func (w *Worker) forgetCases(but ...string) {
	began := w.space.Began(filepath.Join(w.store.Dir, "original"))
	if w.state.RulesBegan == 0 || began == nil {
		return
	}
	for _, path := range w.space.Files() {
		script := w.space.Rel(path)
		if !caseFile.MatchString(script) {
			continue
		}
		answer := strings.TrimSuffix(script, ".sh") + ".out"
		if text, _ := readStrict(path); !strings.Contains(text, caseNote+answer+".\n") {
			continue // what a person calls rule-7.sh is theirs
		}
		for _, name := range []string{answer, script} {
			if !began.File(name) && !w.space.IsProtected(name) &&
				!slices.ContainsFunc(but, func(check string) bool { return strings.Contains(check, name) }) &&
				!slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool { return strings.Contains(s.Check, name) }) {
				os.Remove(under(w.space.Root, name))
			}
		}
	}
}

// freeCase is the first number without files. A task before this one may have left rule-1.sh and rule-1.out in the folder: no case could be
// tried then, and the report said of all rules that none was found broken.
func (w *Worker) freeCase() int {
	n := 1
	for w.exists(fmt.Sprintf("rule-%d.sh", n)) || w.exists(fmt.Sprintf("rule-%d.out", n)) {
		n++
	}
	return n
}

// caseLater is a case of which the program printed what the model expected. The rule suspects-first: to think up a case took a 40B model 50
// seconds, and to ask without the program what it must print one to four minutes more. The time was over after 9 of 12 rules, and the tenth
// was the one that the program broke. So each rule gets its case first, what differs is judged at once, and the rest with the time that is left.
type caseLater struct {
	rule  string
	found *py.Object
	spare int // 1: another case was written for the same rule after this one
}

// ThoughtUpCases stands in Looked before what came of the cases.
const ThoughtUpCases = ", each with a case that the model thought up: "

// tryCase gives the check of a case that stands, and the case in words. The case is thought up, or given; what looks right goes into later.
func (w *Worker) tryCase(about, blind, rule, refused string, given *py.Object, later *[]caseLater, number int) (check, tale string) {
	commandsAre, commandsHow := lines(3, 240, 1, 14), "`commands` are "+
		"shell commands, one per line, that run in a copy of the project folder; they call the program just as in the example, and make every new file they need, under a "+
		"name that is not there yet. "
	shape := object(py.NewObject("case", text(5, 400), "commands", commandsAre, "must_print", lines(0, 200, 0, 24)))
	if !ruleOff("plain-cases") {
		begins := ""
		if start := startOf(blind); start != nil {
			begins = fmt.Sprintf(`, such as ["%s", "%s", ...]`, start[0], start[1])
		}
		shape = object(py.NewObject("case", text(5, 400), "files", caseFiles, "commands", caseCommands, "must_print", lines(0, 200, 0, 24)))
		commandsHow = "`files` are the new files that the case needs, with their whole content; a name may have a folder in it, and the program is not among them: it is there and stays as it is. `commands` are run one after the other, already inside a copy " +
			"of the project folder with the program in it, and call the program directly as it is meant to be used. Each is the list of all its words" + begins + "; a value with spaces in it is one word, and " +
			"nothing of a shell works in it. " +
			// "All is in small letters without punctuation", and the case was a question with a full stop: a repair that nobody asked for.
			"What goes in is as the TASK says that it is: when it says that something does not occur, the case does not have it. "
	}
	hardest := "When you find no such case, take the hardest case of the rule."
	if !ruleOff("plain-input") {
		hardest = "When you find no such case, take one in which everything that the rule says counts." + plainInput
		if aboutSize(rule) {
			hardest += sizeAsked
		}
	}
	prompt := about + "The program is right for this example. It may still break this rule of the task:\n" + rule +
		"\n\nGo through the rule word by word and look in the code for a case that it gets wrong. Then write the case down so that it can be tried: " + commandsHow + "`must_print` is every line that all these commands together print, one after the other, when the program does what the TASK says, not " +
		"what this code does." + endsAreTold(rule) + " " + hardest + refused
	cases := w.forms(request{}, prompt, shape, 1)
	if given != nil {
		cases = slices.Values([]*py.Object{given})
	}
	for found := range cases {
		steps := w.endsOf(rule, w.caseSteps(found, startOf(blind)))
		commands, must := strings.Join(steps, "\n"), strings.TrimRight(strings.Join(stringsOf(found.Get("must_print")), "\n"), "\n")
		script, answer := fmt.Sprintf("rule-%d.sh", number), fmt.Sprintf("rule-%d.out", number)
		// The rule asks-for-answer: a case without what must be printed was given up at once. That was so for most of the rules that stayed untried:
		// in 34 of 47 small apps that were right, at least one.
		if (py.Strip(must) == "" || len(steps) == 0) && refused == "" && given == nil && !ruleOff("asks-for-answer") && !w.cfg.Over(0) && time.Now().Before(w.casesUntil) {
			w.log("case_again_written", "rule", py.Head(rule, 120), "case", found.Get("case"), "commands", commands, "why", "nothing must be printed")
			return w.tryCase(about, blind, rule, fmt.Sprintf("\n\nYou wrote this case before: %s\nIts commands were:\n%s\n\nBut its `must_print` was empty, so nobody could see whether the "+
				"program is right. Write a case in which the program must print something, and give in `must_print` every line of it.", found.Get("case"), commands), nil, later, number)
		}
		if w.exists(script) || w.exists(answer) || py.Strip(must) == "" || len(steps) == 0 {
			w.log("rule_tried", "rule", py.Head(rule, 120), "case", found.Get("case"), "commands", commands, "must", must, "got", "", "stands", false, "why", "cannot be tried")
			w.untried = append(w.untried, py.Head(rule, 120))
			return "", ""
		}
		// A case that only makes a file says nothing about the program: nothing was printed, its answer never came, and a right program was worked
		// on for ten minutes.
		if start := startOf(blind); start != nil && !ruleOff("case-runs-it") && !w.startsIt(commands, start, found) {
			if refused == "" && given == nil && !ruleOff("second-case") && !w.cfg.Over(0) && time.Now().Before(w.casesUntil) {
				w.log("case_again_written", "rule", py.Head(rule, 120), "case", found.Get("case"), "commands", commands, "why", "the program is not started")
				return w.tryCase(about, blind, rule, fmt.Sprintf("\n\nYou wrote this case before: %s\nIts commands were:\n%s\n\nBut none of them starts the program %s.", found.Get("case"), commands, start[1]), nil, later, number)
			}
			w.log("rule_tried", "rule", py.Head(rule, 120), "case", found.Get("case"), "commands", commands, "must", must, "got", "", "stands", false, "why", "the program is not started")
			w.untried = append(w.untried, py.Head(rule, 120))
			return "", ""
		}
		if odd := oddInput(commands, w.state.Goal+"\n"+blind, rule); odd != "" && given == nil {
			if refused == "" && !ruleOff("second-case") && !w.cfg.Over(0) && time.Now().Before(w.casesUntil) {
				w.log("case_again_written", "rule", py.Head(rule, 120), "case", found.Get("case"), "commands", commands, "why", "goes in: "+odd)
				return w.tryCase(about, blind, rule, fmt.Sprintf("\n\nYou wrote this case before: %s\nBut %s goes in there, and nobody would type that. Write a case for this rule with what a person who uses the "+
					"program would give it.", found.Get("case"), odd), nil, later, number)
			}
			w.log("rule_tried", "rule", py.Head(rule, 120), "case", found.Get("case"), "commands", commands, "must", must, "got", "", "stands", false, "why", "goes in: "+odd)
			w.untried = append(w.untried, py.Head(rule, 120))
			return "", ""
		}
		if odd := w.unknownForm(found, startOf(blind)); odd != "" && given == nil {
			if refused == "" && !ruleOff("second-case") && !w.cfg.Over(0) && time.Now().Before(w.casesUntil) {
				w.log("case_again_written", "rule", py.Head(rule, 120), "case", found.Get("case"), "commands", commands, "why", "not the form: "+odd)
				return w.tryCase(about, blind, rule, fmt.Sprintf("\n\nYou wrote this case before: %s\nBut it has %s and the TASK does not say what happens then, so nobody can say what is right. Write a case for this rule "+
					"in which every file that goes in has the form that the TASK gives for it.", found.Get("case"), odd), nil, later, number)
			}
			w.log("rule_tried", "rule", py.Head(rule, 120), "case", found.Get("case"), "commands", commands, "must", must, "got", "", "stands", false, "why", "not the form: "+odd)
			w.untried = append(w.untried, py.Head(rule, 120))
			return "", ""
		}
		if name, folder := w.besideFolder(found); name != "" {
			if refused == "" && given == nil && !ruleOff("second-case") && !w.cfg.Over(0) && time.Now().Before(w.casesUntil) {
				w.log("case_again_written", "rule", py.Head(rule, 120), "case", found.Get("case"), "commands", commands, "why", "its files are not read")
				return w.tryCase(about, blind, rule, fmt.Sprintf("\n\nYou wrote this case before: %s\nIts commands were:\n%s\n\nBut its commands read the folder %s, and %s of the case is not in it: "+
					"the program would see the %s that is there, and nothing of the case. Give the files of the case a new folder, as part of their names, and name that folder in the commands.",
					found.Get("case"), commands, folder, name, filepath.Base(name)), nil, later, number)
			}
			w.log("rule_tried", "rule", py.Head(rule, 120), "case", found.Get("case"), "commands", commands, "must", must, "got", "", "stands", false, "why", "its files are not read")
			w.untried = append(w.untried, py.Head(rule, 120))
			return "", ""
		}
		if w.againstExample(withoutEnds(rule, found), startOf(blind)) {
			w.log("rule_tried", "rule", py.Head(rule, 120), "case", found.Get("case"), "commands", commands, "must", must, "got", "", "stands", false, "why", "the example says otherwise")
			w.untried = append(w.untried, py.Head(rule, 120)) // it was not run, so it says nothing of the rule
			return "", ""
		}
		head := w.caseHead(rule, answer)
		put := func() {
			write(under(w.space.Root, script), head+commands+"\ntrue\n")
			write(under(w.space.Root, answer), must+"\n")
		}
		put()
		kept := false
		defer func() {
			if !kept {
				os.Remove(under(w.space.Root, script))
				os.Remove(under(w.space.Root, answer))
			}
		}()
		check = sameAsCase(script, answer)
		limit := min(caseSeconds, w.cfg.CheckTimeout)
		code, _ := w.space.Prove(check, limit, false)
		ended, printed := w.runCase(script, limit)
		asItWas := commands
		if made := w.selfMade(found, startOf(blind), inOne(printed), must, func(other []string) (int, string) {
			commands = strings.Join(w.endsOf(rule, other), "\n")
			put()
			code, printed := w.runCase(script, limit)
			return code, inOne(printed)
		}); made != nil {
			w.log("case_self_made", "rule", py.Head(rule, 120), "script", script, "said", py.Head(printed[strings.LastIndex("\n"+strings.TrimRight(printed, "\n"), "\n"):], 200))
			found, steps = made, w.endsOf(rule, w.caseSteps(made, startOf(blind)))
			code, _ = w.space.Prove(check, limit, false)
			ended, printed = w.runCase(script, limit)
		} else if commands != asItWas {
			commands = asItWas
			put()
		}
		// The rule second-case. The model is told once what its case did, and writes another.
		again := func(said string) (string, string) {
			kept = true // the other try writes files of the same names, and sees to them itself
			os.Remove(under(w.space.Root, script))
			os.Remove(under(w.space.Root, answer))
			w.log("case_again_written", "rule", py.Head(rule, 120), "case", found.Get("case"), "commands", commands, "why", said)
			return w.tryCase(about, blind, rule, fmt.Sprintf("\n\nYou wrote this case before: %s\nIts commands were:\n%s\n\n%s", found.Get("case"), strings.Join(steps, "\n"), said), nil, later, number)
		}
		mayAgain := refused == "" && given == nil && !ruleOff("second-case") && !w.cfg.Over(0) && time.Now().Before(w.casesUntil)
		if mayAgain && missesFile.MatchString(printed) && !missesFile.MatchString(must) {
			return again("But a file or folder that they name is not there. The words in capitals in the TASK stand for real names: give every file of the case with its content, and use its name in the commands.")
		}
		if mayAgain && notItsKind.MatchString(printed) && !notItsKind.MatchString(must) && !ruleOff("real-data") {
			return again("But a file that they write as text is no real file of its kind, such as a database or a picture: the program could not open it. " +
				"Let the program itself make such a file, with commands of its own in front, and leave that file out.")
		}
		if name := w.neverMade(commands, printed, must); mayAgain && name != "" {
			return again(fmt.Sprintf("But %s is not there: no file of the case has that name, and the program said so. Give every file of the case with its content. "+
				"When the case is about a file that is not there, `must_print` is what the TASK says for that.", name))
		}
		// Who has not seen the program says what it must print (the rule unseen-program); the old way is for a case whose parts differ from run to run.
		var each []string
		alone := false
		w.torn, w.silent = false, false
		if !ruleOff("unseen-program") && ended == 0 && !missesFile.MatchString(printed) {
			whole := commands
			each, alone = eachPrints(len(steps), func(n int) (string, bool) {
				if w.cfg.Over(0) {
					return "", false
				}
				commands = strings.Join(steps[:n], "\n")
				put()
				done, some := w.runCase(script, limit)
				return some, done == 0
			})
			commands = whole
		}
		if alone {
			fails := func(n int) bool {
				commands = strings.Join(steps[:n], "\n") + "\nexit $?"
				put()
				ended, _ := w.runCase(script, limit)
				commands = strings.Join(steps, "\n")
				put()
				return ended != 0
			}
			// A case whose book was never added, for want of quotes around its author, had the right idea. The model is told once what happened.
			for i := range steps {
				if _, own := echoed(steps[i], each[i]); refused != "" || given != nil || own != "" || ruleOff("silent-refusal") || w.cfg.Over(0) || !fails(i+1) {
					continue
				}
				kept = true // as in again
				os.Remove(under(w.space.Root, script))
				os.Remove(under(w.space.Root, answer))
				w.log("case_refused", "rule", py.Head(rule, 120), "command", steps[i])
				return w.tryCase(about, blind, rule, fmt.Sprintf("\n\nYou wrote this case before: %s\nIts commands were:\n%s\n\nBut `%s` ended with an error and printed nothing, "+
					"as when a program is called with the wrong number of values. A value with a space in it needs quotes around it. Write the same case again so that it can be tried.",
					found.Get("case"), strings.Join(steps, "\n"), steps[i]), nil, later, number)
			}
			hint := stringsOf(found.Get("must_print"))
			_, missing := linesMissing(steps, each, hint)
			_, more := linesTooMany(steps, each, hint)
			if at, _ := hinted(steps, each, hint); at == 0 && !missing && !more && later != nil {
				// Of a program that replaced the end of a line as well, a 40B model had worked out in its thoughts that `ba` becomes `bX`; its time to
				// think was over, and it wrote down a case that the program gets right. 28 of 61 cases that held said nothing in this way.
				if mayAgain {
					// The program and the model that read it can be wrong together, so this case is still judged by who has not seen the program,
					// after one case of every rule. Thrown away, it hid a mistake that was found before there was a second case.
					*later = append(*later, caseLater{rule, found, 1})
					return again("The program printed exactly what you say it must print, so this case shows no mistake. When you know of a mistake, write the case in which it shows: " +
						"what the program prints there must differ from what the TASK says. Else take another case, one that nobody would think of.")
				}
				*later = append(*later, caseLater{rule, found, 0})
				return "", ""
			}
			if at, right := w.firstWrong(blind, steps, each, hint, fails); at > 0 {
				commands = strings.Join(steps[:at], "\n")
				must = strings.Join(keepIf(append(slices.Clone(each[:at-1]), right), func(s string) bool { return s != "" }), "\n")
				printed = strings.Join(keepIf(slices.Clone(each[:at]), func(s string) bool { return s != "" }), "\n")
				if code = 1; must == "" && !ruleOff("plain-cases") {
					code = 0 // a program that does nothing would pass that, and a 40B model said so of a case that it had set up wrongly
				}
			} else {
				code = 0
			}
			put()
			// What a program prints is read as text, where a carriage return is the end of a line; the check compares what it really printed.
			if code != 0 && hasUnseeable(must) {
				code, _ = w.space.Prove(check, limit, false)
			}
		}
		if whole := commands; !alone && code != 0 && ended == 0 && len(steps) > 1 && !ruleOff("whole-output") && !w.cfg.Over(0) {
			commands = strings.Join(steps[:len(steps)-1], "\n")
			put()
			done, earlier := w.runCase(script, limit)
			commands = whole
			if full, is := withEarlier(must, printed, earlier); is && done == 0 {
				must = full
			}
			put()
			code, _ = w.space.Prove(check, limit, false)
		}
		if !alone && code != 0 && ended == 0 {
			whole := commands
			for n := 1; n < len(steps) && !w.cfg.Over(0); n++ {
				commands = strings.Join(steps[:n], "\n")
				put()
				done, some := w.runCase(script, limit)
				if short, is := upToHere(must, printed, some); is && done == 0 {
					must, printed = short, some
					break
				}
				commands = whole
			}
			put()
		}
		why := ""
		switch {
		case code == 0 && slices.ContainsFunc(each, notJudged):
			why = "cannot be tried"
		case code == 0 && w.silent:
			why = "not judged"
			w.unjudged = append(w.unjudged, py.Head(rule, 120))
		case code == 0 && w.cfg.Over(0): // perhaps nobody could say what it must print any more
			why = "not judged"
		case code == 0:
			why = "holds"
		case ended != 0:
			why = "cannot be tried"
		case missesFile.MatchString(printed) && !missesFile.MatchString(must): // it forgot to make a file
			why = "cannot be tried"
		case notItsKind.MatchString(printed) && !notItsKind.MatchString(must) && !ruleOff("real-data"): // it typed a text and called it a database
			why = "cannot be tried"
		case !alone && !w.wants(commands, must, strings.TrimRight(printed, "\n")):
			if why = "is not what the task says"; w.silent {
				why = "not judged"
				w.unjudged = append(w.unjudged, py.Head(rule, 120))
			}
		case w.othersAgree(blind, commands, printed, limit):
			why = "other programs for this task print the same"
		}
		if why == "" && w.torn {
			w.unclear = append(w.unclear, check)
			w.log("case_open", "rule", py.Head(rule, 120), "script", script)
		} else if why == "" {
			if sentence, value := w.ruledOut(commands); sentence != "" && !refusesIt(printed, must, value) && !w.hasAnswer(sentence, printed, must) {
				w.doubted = append(w.doubted, check)
				w.log("case_doubted", "rule", py.Head(rule, 120), "script", script, "value", value, "says", sentence)
			}
		}
		kept = why == ""
		w.log("rule_tried", "rule", py.Head(rule, 120), "case", found.Get("case"), "commands", commands, "must", must, "got", py.Head(printed, 1500), "stands", kept, "why", why)
		if why == "cannot be tried" {
			w.untried = append(w.untried, py.Head(rule, 120))
		}
		if !kept {
			return "", ""
		}
		w.firstPrinted(script, strings.TrimRight(printed, "\n"))
		return check, fmt.Sprintf("%s (%s): %v", py.Head(rule, 200), script, found.Get("case")) // brokenAgain reads it
	}
	w.untried = append(w.untried, py.Head(rule, 120)) // no case came
	return "", ""
}

var emptyAround = regexp.MustCompile(`^(?:[ \t\r\f\v]*\n)+|(?:\n[ \t\r\f\v]*)+$`)

// runCase is what the script of a case prints, with the white space in front of its first line and behind its last one. Prove takes that away, and
// from `  3 anna` it made `3 anna`: that was written into the answer, or held beside an answer that was right, and no program could pass.
func (w *Worker) runCase(script string, limit float64) (int, string) {
	const mark = "=== untildone: the case ==="
	code, out := w.space.Prove("echo '"+mark+"'; bash "+script+"; code=$?; echo '"+mark+"'; exit $code", limit, false)
	inside, begun := strings.CutPrefix(out, mark+"\n")
	if end := strings.LastIndex(inside, mark); begun && end >= 0 && strings.HasSuffix(inside, mark) {
		if out = inside[:end]; py.Strip(out) == "" {
			return code, ""
		}
		return code, emptyAround.ReplaceAllString(out, "")
	}
	return code, py.Strip(strings.TrimPrefix(out, mark)) // it was stopped
}

// againstExample is the rule case-example: the case is the command of an example, on the same words and the same contents of files, and it
// expects something else than the file of the person holds. The person is right about that, whatever the model votes. Only a case of one
// command: after others, the same command may well print something else.
func (w *Worker) againstExample(found *py.Object, start []string) bool {
	commands, _ := found.Get("commands").([]any)
	if ruleOff("case-example") || len(commands) != 1 {
		return false
	}
	words := w.started(stringsOf(commands[0]), start)
	if line, ok := commands[0].(string); ok { // the old way: a line of a shell
		words, _ = py.ShlexSplit(line)
	}
	made := map[string]string{}
	files, _ := found.Get("files").([]any)
	for _, one := range files {
		if f, ok := one.(*py.Object); ok {
			if name := filepath.Clean(f.String("name")); !isProgramName(name) || !w.exists(name) {
				made[name] = f.String("content")
			}
		}
	}
	// what a command is, whatever its files are called
	meaning := func(words []string, made map[string]string) (out []string) {
		for _, word := range words {
			text, ok := made[filepath.Clean(word)]
			if !ok && filepath.IsLocal(word) {
				text, ok = readStrict(under(w.space.Root, word))
			}
			if !ok {
				text, ok = w.folderAs(word, made)
			}
			if ok {
				word = "\x00" + strings.TrimRight(text, "\n")
			}
			out = append(out, word)
		}
		return out
	}
	if w.bringsOther(words, made) {
		return false
	}
	tidy := func(text string) string {
		var out []string
		for _, line := range strings.Split(text, "\n") {
			if line = strings.TrimRight(line, " \t\r\f\v"); line != "" {
				out = append(out, line)
			}
		}
		return strings.Join(out, "\n")
	}
	mine, must := meaning(words, made), tidy(strings.Join(stringsOf(found.Get("must_print")), "\n"))
	against := false
	for _, step := range w.state.Steps {
		for _, c := range comparedIn(step) {
			if step.Status != "done" || c.shows(step.Check) != c.command { // a written file: not what is printed
				continue
			}
			theirs, err := py.ShlexSplit(c.command)
			if lines := keepIf(strings.Split(w.scriptOf(c.command), "\n"), func(line string) bool {
				return py.Strip(line) != "" && !strings.HasPrefix(py.Strip(line), "#")
			}); len(lines) == 1 {
				theirs, err = py.ShlexSplit(lines[0])
			}
			answer, ok := readStrict(under(w.space.Root, strings.Trim(c.answer, `'"`)))
			if err != nil || !ok || !slices.Equal(mine, meaning(theirs, nil)) {
				continue
			}
			if tidy(answer) == must {
				return false
			}
			against = true
		}
	}
	return against
}

// folderAs is what is in a folder that a command names, as text: the names in it and their contents. A folder of which the case brings files holds
// only those (P229). Compared by its name alone, every case with other files in the folder of the example was dropped without being run.
func (w *Worker) folderAs(folder string, made map[string]string) (text string, ok bool) {
	folder = filepath.Clean(folder)
	if !filepath.IsLocal(folder) || folder == "." {
		return "", false
	}
	held := map[string]string{}
	top, _, _ := strings.Cut(folder, "/")
	brought := false
	for name, content := range made {
		brought = brought || strings.HasPrefix(name, top+"/")
		if inside, in := strings.CutPrefix(name, folder+"/"); in {
			held[inside] = content
		}
	}
	if !brought {
		if !isFolder(under(w.space.Root, folder)) {
			return "", false
		}
		for _, name := range w.filesOf([]string{folder}) {
			held[strings.TrimPrefix(name, folder+"/")], _ = readStrict(under(w.space.Root, name))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(held)) {
		text += name + "\x00" + strings.TrimRight(held[name], "\n") + "\x00"
	}
	return text, true
}

var listsFolder = regexp.MustCompile(`\b(?:listdir|scandir|iterdir|r?glob|walk|readdir(?:Sync)?|ls|find)\b`)

// bringsOther: the case has files that its command does not name, and that the program may read all the same: one of the project with something
// else in it, a new one that the task or a program speaks of or finds in a folder, or a folder from which one is gone. Then it is not the example.
func (w *Worker) bringsOther(words []string, made map[string]string) bool {
	named := func(name string) bool { // what it holds is compared with what the example names (meaning)
		return slices.ContainsFunc(words, func(word string) bool {
			word = filepath.Clean(word)
			return word == name || word != "." && strings.HasPrefix(name, word+"/")
		})
	}
	texts := []string{w.state.Goal}
	for _, program := range w.programs() {
		source, _ := readStrict(under(w.space.Root, program))
		texts = append(texts, source)
	}
	var folders []string
	for name, content := range made {
		if named(name) {
			continue
		}
		top, _, in := strings.Cut(name, "/")
		if now, there := readStrict(under(w.space.Root, name)); there {
			if strings.TrimRight(now, "\n") != strings.TrimRight(content, "\n") {
				return true
			}
		} else if in && isFolder(under(w.space.Root, top)) || slices.ContainsFunc(texts, func(text string) bool { return speaksIn(text, name) || in && speaksIn(text, top) }) ||
			slices.ContainsFunc(texts[1:], listsFolder.MatchString) {
			return true
		}
		if in {
			folders = append(folders, top+"/")
		}
	}
	return slices.ContainsFunc(w.space.Files(), func(path string) bool { // caseSteps empties the folder first: a file that the case leaves out is gone
		name := w.space.Rel(path)
		_, kept := made[name]
		return !kept && !named(name) && slices.ContainsFunc(folders, func(top string) bool { return strings.HasPrefix(name, top) })
	})
}

// withEarlier puts what the commands before the last one print in front of what must be printed, when that is only for the last command. A
// 40B model asked for `1 Alpha`, `1 Zeta` from the last of seven commands, and the program printed them the wrong way round. Next to the
// output of all seven both looked wrong, the case was dropped, and the run ended with a SUCCESS that was false (the rule whole-output).
// It is only done when must has as many lines as the last command prints, and does not begin like the output of all of them.
func withEarlier(must, printed, earlier string) (string, bool) {
	wanted, got, before := printedLines(must), printedLines(printed), printedLines(earlier)
	if len(wanted) == 0 || len(before) == 0 || len(before)+len(wanted) != len(got) || !slices.Equal(before, got[:len(before)]) || wanted[0] == before[0] {
		return "", false
	}
	return strings.Join(append(slices.Clone(before), wanted...), "\n"), true
}

// upToHere cuts what must be printed after the first command that prints something else, when some is what the commands up to it print. A
// 40B model found a real mistake with its fifth command, and its ninth asked for what the task does not say: no program could pass both.
// It is only cut when both print as many lines, so that it is known which line belongs to which command.
func upToHere(must, printed, some string) (string, bool) {
	wanted, got, part := printedLines(must), printedLines(printed), printedLines(some)
	if len(wanted) != len(got) || len(part) >= len(got) || !slices.Equal(part, got[:len(part)]) || slices.Equal(part, wanted[:len(part)]) {
		return "", false
	}
	return strings.Join(wanted[:len(part)], "\n"), true
}

func lines(least, most, fewest, many int) *py.Object {
	return py.NewObject("type", "array", "items", text(least, most), "minItems", fewest, "maxItems", many)
}

func stringsOf(value any) (out []string) {
	list, _ := value.([]any)
	for _, item := range list {
		if text, ok := item.(string); ok {
			out = append(out, text)
		}
	}
	return out
}

// wants asks twice which of the two outputs the task wants, without saying where they come from.
func (w *Worker) wants(commands, must, got string) bool {
	return w.votes(commands, must, got, "Which output is what the TASK says?") > 0
}

// votes counts how often, of two times, must was called right; 0 when got was once.
func (w *Worker) votes(commands, must, got, question string) int {
	shape := object(py.NewObject("because", text(5, 300), "right", oneOf("A", "B", "neither")))
	votes := 0
	for _, mine := range []string{"A", "B"} {
		a, b := must, got
		if mine == "B" {
			a, b = got, must
		}
		prompt := fmt.Sprintf("TASK\n%s\n\nTwo programs were written for this task. These commands were run with each:\n%s\n\nA printed:\n%s\n\nB printed:\n%s\n\n%s "+
			"Work out each line that is not the same from the words of the task, step by step. `neither` when both are wrong or the task does not decide it.",
			w.goalNow(), commands, clip(a, 2500), clip(b, 2500), question)
		came, tries := false, 2
		if ruleOff("no-answer") {
			tries = 1
		}
		for said := range w.judged(request{}, prompt, shape, tries) {
			came = true
			switch said.Get("right") {
			case mine:
				votes++
			case "neither":
			default:
				return 0
			}
			break
		}
		if !came {
			w.noAnswer(commands)
		}
	}
	return votes
}

// caseHead begins the script of a case. Without a folder for the copy it ends there: `cd ""` stays where it is, and what the case does to its
// copy was done to the files of the person.
func (w *Worker) caseHead(title, answer string) string {
	return "# " + strings.ReplaceAll(title, "\n", " ") + "\n" + caseNote + answer + ".\n" +
		"exec 2>&1\nfolder=$(mktemp -d) || exit 1; trap 'rm -rf \"$folder\"' EXIT\ncp -R ./* \"$folder\"; " + w.hidden() + w.linked() + w.withoutKept() + "cd \"$folder\" || exit 1\n\n"
}

// hidden copies what the person had in the project under a name with a dot in front, which `./*` leaves out. A right program that reads such a
// file printed something else in the copy than in the project, and was worked on for that.
func (w *Worker) hidden() (commands string) {
	if w.store == nil {
		return ""
	}
	began := w.space.Began(filepath.Join(w.store.Dir, "original"))
	if began == nil {
		return ""
	}
	var names []string
	for _, name := range began.Files() {
		if top, _, _ := strings.Cut(name, "/"); strings.HasPrefix(top, ".") && top != ".untildone" && !slices.Contains(names, top) && w.exists(top) {
			names = append(names, top)
		}
	}
	for _, name := range names {
		commands += "cp -R " + py.Quote("./"+name) + ` "$folder"; `
	}
	return commands
}

// linked puts the files themselves into the copy where it has a link that leads out of it: a case wrote through the link into a file of the person.
func (w *Worker) linked() (commands string) {
	for _, name := range firstOf(w.space.LinksOut(), 20) {
		commands += `rm -f -- "$folder"/` + py.Quote(name) + " && cp -RH " + py.Quote("./"+name) + ` "$folder"/` + py.Quote(name) + "; "
	}
	return commands
}

func (w *Worker) guardCase(names ...string) {
	if w.store != nil && exists(filepath.Join(w.store.Dir, "protected", "list.json")) {
		w.keepCase(names...)
	}
}

func (w *Worker) keepCase(names ...string) {
	w.protectAlso(names)
}

// OnlySuspected: all that is not done is the repair of cases that the model thought up.
func OnlySuspected(state *task.State) (ids []int) {
	for _, s := range state.Steps {
		if s.Status == "done" {
			continue
		}
		if !s.Suspected {
			return nil
		}
		ids = append(ids, s.ID)
	}
	return ids
}

// doubtOver: enough of the repair of cases that the model thought up. This is the rule doubt-ends.
//
// A right program printed what is in a folder; the model thought that the name of the folder must come first, which the example of the
// person shows to be wrong. The repair broke the example twelve times in 25 turns, and after 15 minutes the run was called FAILED. The six
// repairs of cases that were right took one to three turns. So there are two attempts, and one more for each further case.
func doubtOver(step *task.Step) bool {
	return guess(step) && (step.Clashes >= mostClashes || step.Attempts-step.Earlier > len(unique(ruleCase.FindAllString(step.Check, -1))))
}

// guess: the step repairs cases that the model thought up. When they pass and the example of the person does not, the guess is wrong: a step
// was let through after five such clashes, and then a right program had been bent to the guess.
func guess(step *task.Step) bool { return step.Suspected && !ruleOff("doubt-ends") }

const mostClashes = 3

// guessedOnly is the rule asked-over-guess: a person asks for something, and all that stands against it are cases that the model thought up. A
// program had been bent to a wrong guess, the person said what they wanted instead, and the guess undid it in every attempt: FAILED. So when a
// second version does what they ask and fails only such cases, it stays, and the cases are left open for the person to look at.
func guessedOnly(step *task.Step, broken []*task.Step) bool {
	asked := !step.Suspected && !step.Waits && (step.Added || step.Said != "" || step.OwnCheck)
	return asked && !ruleOff("asked-over-guess") && !slices.ContainsFunc(broken, func(s *task.Step) bool { return !guess(s) })
}

func (w *Worker) overruled(guesses []*task.Step) {
	for _, s := range guesses {
		s.Status, s.Final = "settled", true
		w.log("settled", "step", s.ID, "why", "what the person asked for goes against it", "empty", false)
	}
}

var ruleCase = regexp.MustCompile(`rule-\d+\.sh`)

// letStand ends the repair of thought-up cases: the program that does what the person has shown stays, and the person sees the cases.
func (w *Worker) letStand(step *task.Step) {
	if start := w.snapshot(step, ""); len(w.brokenBy(step)) > 0 && exists(start) {
		w.backTo(start, w.setAside(step, "-broke"), false)
	}
	step.Final = true
	w.settle(step, "the cases that the model thought up may be wrong")
}

// partPassing gives the cases of a given-up repair that pass now a finished step of their own. The check of all of them ends at the first that does
// not pass, and the report said of every one that it does not come out right, also of a mistake that had been found and repaired.
func (w *Worker) partPassing(step *task.Step) {
	scripts := unique(ruleCase.FindAllString(step.Check, -1))
	if !step.Suspected || len(scripts) < 2 {
		return
	}
	var passing, open, all []string
	for _, script := range scripts {
		check := sameAsCase(script, strings.TrimSuffix(script, ".sh")+".out")
		all = append(all, check)
		if code, _ := w.space.Prove(check, min(caseSeconds, w.cfg.CheckTimeout), false); code == 0 {
			passing = append(passing, check)
		} else {
			open = append(open, check)
		}
	}
	if len(passing) == 0 || len(open) == 0 || strings.Join(all, " && ") != step.Check {
		return
	}
	last := 0
	for _, s := range w.state.Steps {
		last = max(last, s.ID)
	}
	w.store.AddStep(last+1, step.Text, strings.Join(passing, " && "), "model")
	done := w.state.Steps[len(w.state.Steps)-1]
	done.Added, done.Suspected, done.Creates, done.Status = true, true, slices.Clone(step.Creates), "done"
	step.Check = strings.Join(open, " && ")
	w.log("cases_parted", "step", step.ID, "done", done.ID)
}

// firstPrinted keeps what the program printed for a case when that was thought up.
func (w *Worker) firstPrinted(script, printed string) {
	if w.store != nil {
		must(os.MkdirAll(filepath.Join(w.store.Dir, "cases"), 0o777))
		write(filepath.Join(w.store.Dir, "cases", script), printed)
	}
}

// casesAgain looks once more at the cases that the program does not pass although it prints something else than at first (the rule case-again).
// It says whether an answer was corrected.
//
// Of a wrong count in a list, a 40B model said twice what the count must be, and both times gave the lines in the wrong order. The program was
// repaired, printed the right count in the right order, and failed the case for twenty turns. Beside what the program prints now, the two
// answers differ in what was not looked at before. Both ways round it must say that the program is right.
func (w *Worker) casesAgain(step *task.Step) (corrected bool) {
	if !guess(step) || ruleOff("case-again") || w.cfg.Over(0) {
		return false
	}
	for _, script := range unique(ruleCase.FindAllString(step.Check, -1)) {
		answer, kept := strings.TrimSuffix(script, ".sh")+".out", filepath.Join(w.store.Dir, "cases", script)
		wanted, known := readStrict(under(w.space.Root, answer))
		first, seen := readStrict(kept)
		text, there := readStrict(under(w.space.Root, script))
		if !known || !seen || !there {
			continue
		}
		code, printed := w.runCase(script, min(caseSeconds, w.cfg.CheckTimeout))
		wanted, printed = strings.TrimRight(wanted, "\n"), strings.TrimRight(printed, "\n")
		if code != 0 || py.Strip(printed) == "" || printed == wanted || printed == first || crashIn(inOne(printed)) != "" {
			continue
		}
		_, commands, _ := strings.Cut(text, "|| exit 1\n\n")
		question := "Which output is what the TASK says?"
		if a, b := printedLines(printed), printedLines(wanted); slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b))) {
			question = "Both print the same lines, only in another order. Which order does the TASK say?" // told so it was right 4 times of 4, else once of 2
		}
		right := w.votes(strings.TrimSuffix(strings.TrimRight(commands, "\n"), "\ntrue"), printed, wanted, question) == 2
		if w.cfg.Over(0) && !right {
			return corrected // not answered to the end: the next run asks again, and so does a worker that was killed here
		}
		w.firstPrinted(script, printed) // asked once for each output
		w.log("case_again", "step", step.ID, "script", script, "must", wanted, "got", py.Head(printed, 1500), "right", right)
		if right {
			must(w.space.Correct(filepath.Join(w.store.Dir, "protected"), answer, printed+"\n"))
			corrected = true
		}
	}
	return corrected
}

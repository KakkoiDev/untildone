package cli

import (
	"cmp"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/worker"
)

// The verdict is the first line of the report: one word that a person can act on. The exit codes say the same to programs.
//
//	SUCCESS   every check passed at the end, and each of them looked at the result (0)
//	UNPROVEN  finished, but for some step nobody checked more than that a file is there (4)
//	FAILED    some check does not pass, or the run ended before the work did (5, 2)
//
// UNPROVEN is a word of its own because either of the others would be wrong: of six runs that ended so, four were right.
func verdict(state *task.State) (word, why string) {
	var failed, unproven []string
	for _, s := range state.Steps {
		if s.Status != "done" {
			failed = append(failed, fmt.Sprint(s.ID))
		}
	}
	untested, read := worker.Untested(state)
	for _, s := range untested {
		unproven = append(unproven, fmt.Sprint(s.ID))
	}
	switch state.Status {
	case "incomplete":
		return "FAILED", limit(state, steps(failed)+" "+isOrAre(failed)+" done")
	case "finished":
		if len(worker.OnlySuspected(state)) > 0 {
			return "UNPROVEN", "your example comes out right, but the model thought up cases for the rules of the task, and they do not come out right: " + strings.Join(suspects(state), ", ") + ". Look at them yourself"
		}
		left := notPassing(state)
		if left == "" { // the worker died in the last look every time: no check has failed
			left = "every step is done, but the last round, in which every check is run once more, did not come to its end"
		}
		return "FAILED", left + troubled(state)
	case "done":
		if len(unproven) > 0 {
			compared := ""
			if len(state.NotCompared) > 0 {
				compared = ", and no check compares the result with your example " + strings.Join(state.NotCompared, " and ")
			}
			return "UNPROVEN", "everything was made, but nothing tested what " + steps(unproven) + " made" + compared + ". Look at it yourself"
		}
		if len(state.NotCompared) > 0 {
			return "UNPROVEN", "every check passes, but none compares the result with your example " + strings.Join(state.NotCompared, " and ") + ". Look at it yourself"
		}
		if len(state.SameAlways) > 0 {
			return "UNPROVEN", "your example comes out right, but the program prints the same whatever is in " + strings.Join(state.SameAlways, " and ") + ". Try it with another input"
		}
		if len(state.EmptyBreaks) > 0 {
			return "UNPROVEN", "your example comes out right, but the task speaks of an empty file, and the program breaks off when " + strings.Join(state.EmptyBreaks, " and ") + " is empty"
		}
		if state.LookSkipped {
			return "UNPROVEN", "every check passes, but there was not enough time to try the finished program on other input. Run it again or inspect it yourself"
		}
		if state.OnlyOwn {
			by := "the model thought them up itself, so a mistake in what it understood would not show"
			if state.Drafted {
				by = "the model thought them up itself (`untildone draft`), and TASK.md still has the line that says so"
			}
			return "UNPROVEN", "every check passes, but " + by + ". Look at the result yourself"
		}
		if len(state.OwnSteps) > 0 { // something is the person's, but not for these steps (the rule own-step)
			var own []string
			for _, id := range state.OwnSteps {
				own = append(own, fmt.Sprint(id))
			}
			return "UNPROVEN", "every check passes, but only the model's own test proves what " + steps(own) + " made, so a mistake in what it understood would not show. Look at the result yourself"
		}
		if state.Unsure != "" {
			return "UNPROVEN", "every check passes, but " + state.Unsure + ", see below. Look at the result yourself"
		}
		why := "every check passes"
		if len(read) > 0 {
			why += ". Not tested: " + strings.Join(read, " and ") + ", please read it yourself"
		}
		if n := len(state.Unrun); n > 0 {
			why += fmt.Sprintf(". %d %s of the program never came up in a check, see below", n, map[bool]string{true: "message", false: "messages"}[n == 1])
		}
		if n := len(state.RulesLeft); n > 0 {
			why += fmt.Sprintf(". %d %s of the task %s not tried to the end, see below", n, map[bool]string{true: "rule", false: "rules"}[n == 1], map[bool]string{true: "was", false: "were"}[n == 1])
		}
		return "SUCCESS", why
	}
	return "", "" // it works, was stopped, or never began
}

// notPassing names what a run that came to its end left undone. A step without a check has none that does not pass.
func notPassing(state *task.State) string {
	var checked, unchecked []string
	for _, s := range state.Steps {
		switch {
		case s.Status == "done":
		case s.Check == "":
			unchecked = append(unchecked, fmt.Sprint(s.ID))
		default:
			checked = append(checked, fmt.Sprint(s.ID))
		}
	}
	var said []string
	if len(checked) > 0 {
		said = append(said, steps(checked)+" "+doesOrDo(checked)+" not pass "+itsOrTheir(checked))
	}
	if len(unchecked) > 0 {
		said = append(said, steps(unchecked)+" "+one(unchecked, "has", "have")+" no check and "+isOrAre(unchecked)+" not finished")
	}
	return strings.Join(said, ", and ")
}

// limit says which of the two ended a run before its work: the time, or the tries of --attempts. missing: what was not done by then.
func limit(state *task.State, missing string) string {
	why := "it ran out of time or tries before " + missing
	switch {
	case state.RanOut() && state.Config.Share:
		why = "its share of the time in the queue ran out before " + missing + "; the queue goes on with it when it is its turn again"
	case state.RanOut():
		why = "the time you allowed (--hours) ran out before " + missing
	case state.Config.MaxAttempts > 0:
		why = fmt.Sprintf("all the tries that you allowed (--attempts %d) were used before %s", cmp.Or(state.Config.Typed, state.Config.MaxAttempts), missing)
	}
	return why + troubled(state)
}

// troubled: what still stood in the way when the run ended.
func troubled(state *task.State) string {
	if strings.HasPrefix(state.Trouble, "the disk is full") {
		return ", and the disk was full"
	} else if state.Trouble != "" {
		return ", and the model server was not working"
	}
	return ""
}

// suspects are the scripts of the cases that the model thinks are wrong.
func suspects(state *task.State) (names []string) {
	for _, s := range state.Steps {
		if s.Suspected && s.Status != "done" {
			names = append(names, ruleScript.FindAllString(s.Check, -1)...)
		}
	}
	return names
}

var triesUsed = regexp.MustCompile(`^\d+ turns, `)

func turns(n int) string {
	if n == 1 {
		return "1 turn"
	}
	return fmt.Sprintf("%d turns", n)
}

var ruleScript = regexp.MustCompile(`rule-\d+\.sh`)

func steps(ids []string) string {
	if len(ids) == 1 {
		return "step " + ids[0]
	}
	if len(ids) == 0 {
		return "the work"
	}
	return "steps " + strings.Join(ids[:len(ids)-1], ", ") + " and " + ids[len(ids)-1]
}

func one(ids []string, single, many string) string {
	if len(ids) > 1 {
		return many
	}
	return single
}

func isOrAre(ids []string) string    { return one(ids, "was", "were") }
func doesOrDo(ids []string) string   { return one(ids, "does", "do") }
func itsOrTheir(ids []string) string { return one(ids, "its check", "their checks") }

// wentWrong tells, for every step that is not done, what was looked for, what came instead, and why the work on it ended.
func wentWrong(state *task.State, ended map[string]string) (out []string) { // ended: why a step was given up, as the journal has it
	if len(state.Steps) == 0 {
		return []string{"  There is no plan yet: the run ended before the model had made one."}
	}
	for _, s := range state.Steps {
		if s.Status == "done" {
			continue
		}
		out = append(out, fmt.Sprintf("  Step %d: %s", s.ID, py.Head(titleOf(s), 160)))
		switch {
		case s.Status != "settled" && s.Turns == 0 && s.Attempts == 0:
			out = append(out, "    Nobody worked on it: the run ended before.")
			continue
		case s.Status != "settled":
			out = append(out, fmt.Sprintf("    The run ended while it was worked on, after %s.", turns(s.Turns)))
		case s.Empty:
			out = append(out, fmt.Sprintf("    The model made nothing for it in %s.", turns(s.Turns)))
		case s.Check == "":
			out = append(out, fmt.Sprintf("    It has no check, and in %s the model did not say that it is done. The best version was kept.", turns(s.Turns)))
		case s.Turns == 0:
			out = append(out, "    Its check does not pass.")
		default:
			out = append(out, fmt.Sprintf("    Its check did not pass in %s. The best version was kept.", turns(s.Turns)))
		}
		if why := ended[fmt.Sprint(s.ID)]; s.Status == "settled" && why != "" {
			if triesUsed.MatchString(why) { // the journal counts them
				why = "it had used all the tries that one step gets (--effort)"
			}
			out = append(out, "    Why the work on it ended: "+why+".")
		}
		if s.OnlyEnd {
			out = append(out, "    What it compares comes out right. It fails because a command in front of its | ended with an error, which counts here and not in "+
				"your shell. Is the program meant to end so, then the check has to allow it: see below.")
		}
		if s.Clashes > 0 {
			out = append(out, "    What passed its check broke a step that had passed, and was taken back. Perhaps the two ask for things that cannot "+
				"both be true: look at them.")
		}
		if s.Check != "" {
			out = append(out, "    The check: "+py.Head(oneLine(s.Check), 300))
		}
		if said := saidLast(s.LastCheck); len(said) > 0 {
			out = append(out, "    It says:")
			for _, line := range said {
				out = append(out, "      "+line)
			}
		}
		if s.Check != "" && (s.Suspected || worker.ThoughtUp(s)) {
			out = append(out, "    The model thought up this check, so the check itself may be wrong.")
		}
		if worker.WrittenFromWords(s) {
			out = append(out, "    The model wrote this test from your words, so the test may be wrong, or show something else than you meant. If so, say "+
				"one input and the output that you want for it.")
		}
		if strings.Contains(s.LastCheck, worker.OnlyExit) && !s.OnlyEnd { // only a person can change their check
			out = append(out, "    If the program is meant to end with an error there, it is right and this check cannot pass. Write the check so that the "+
				"error is allowed: `{ COMMAND || true; } | ...`")
		}
		if name := notInstalled(s); name != "" { // a repair cannot help with that
			out = append(out, fmt.Sprintf("    %s is not installed on this computer, or not in PATH. Install it first: without it this check cannot pass.", name))
		}
	}
	if len(out) == 0 {
		return []string{"  No step is open. What did not come to its end is the last round, in which every check is run once more."}
	}
	return out
}

var notFound = regexp.MustCompile(`(?m)^\s*bash: (?:line \d+: )?([^/\s:]+): command not found`)

// notInstalled is a program that the check asks for by name, that bash did not find and that is still not there.
func notInstalled(s *task.Step) string {
	for _, found := range notFound.FindAllStringSubmatch(s.LastCheck, -1) {
		if _, err := exec.LookPath(found[1]); err != nil && slices.Contains(strings.Fields(s.Check), found[1]) {
			return found[1]
		}
	}
	return ""
}

// titleOf is what a step is about. The steps that the harness added say to the model what is wrong now; a report is read when that is over.
func titleOf(s *task.Step) string {
	switch {
	case worker.OfCases(s) && ruleScript.MatchString(s.Check):
		return "Repair the program for cases that the model thought up: " + strings.Join(ruleScript.FindAllString(s.Check, -1), ", ")
	case worker.OfWaiting(s):
		return "Repair the program that waited for somebody to type something"
	}
	return firstLine(s.Text)
}

// lastTested is the last finished step that the model tested: of those that made a program which nothing else proves, if there are any, because
// the yes of the person is missing there.
func lastTested(state *task.State) (last *task.Step) {
	for _, s := range state.Steps {
		if s.Status == "done" && s.CheckFrom == "model" && s.Check != "" && (len(state.OwnSteps) == 0 || slices.Contains(state.OwnSteps, s.ID)) {
			last = s
		}
	}
	return last
}

func first(steps []*task.Step, _ []string) []*task.Step { return steps }

// whatWasTested lists what the checks tried, for what is finished: what a person misses there was not tested.
func whatWasTested(root string, state *task.State, same string) (out []string) {
	untested, read := worker.Untested(state)
	for _, s := range state.Steps {
		if s.Status != "done" || s.Check == "" || s.CheckFrom == "none" || s.CheckFrom == "file" || slices.Contains(untested, s) {
			continue
		}
		for _, line := range worker.Tried(root, s) {
			out = append(out, fmt.Sprintf("  Step %d: %s", s.ID, py.Head(oneLine(line), 400)))
		}
	}
	if len(out) == 0 && !slices.ContainsFunc(untested, func(s *task.Step) bool { return onlyLooked(s) != "" }) {
		return nil
	}
	for _, line := range state.Looked {
		out = append(out, "  "+repaired(state, line))
	}
	if len(state.YesTo) > 0 {
		out = append(out, "  You said that the result is right, and nothing else looked at: "+strings.Join(state.YesTo, ", "))
	}
	for _, s := range untested {
		line := fmt.Sprintf("  Step %d: NOT TESTED", s.ID) + onlyLooked(s)
		if s.Unused { // the rule loaded-later
			line += ". No later check that tests something runs or loads this program"
		}
		out = append(out, line)
	}
	for i, p := range state.Unrun {
		if i == mostUnrun {
			out = append(out, fmt.Sprintf("  NOT TESTED, more such messages: %d", len(state.Unrun)-i))
			break
		}
		out = append(out, fmt.Sprintf("  NOT TESTED, no check makes the program say this: %s line %s: %s", p.File, p.Line, py.Head(oneLine(p.Text), 160)))
	}
	if len(read) > 0 {
		out = append(out, "  NOT TESTED, please read it yourself: "+strings.Join(read, ", "))
	}
	if worker.NotVaried(state) {
		out = append(out, "  The program was NOT tried with other input: no check compares what it prints with an example")
	}
	return append(out, "  Nothing else was tried. If something that matters to you is missing here, say it: untildone rework \"...\""+same)
}

// repaired says of a line which of its cases come out right by now. It was written when they did not, and tells what the program did then: a SUCCESS
// said "so the program prints the wrong average". When all of them are right, that stands in front of it.
func repaired(state *task.State, line string) string {
	all, right := ruleScript.FindAllString(line, -1), []string{}
	for _, s := range state.Steps {
		for _, name := range ruleScript.FindAllString(s.Check, -1) {
			if s.Status == "done" && strings.Contains(line, "("+name+")") && !slices.Contains(right, name) {
				right = append(right, name)
			}
		}
	}
	if len(right) == 0 {
		return line
	}
	before, cases, found := strings.Cut(line, worker.ThoughtUpCases)
	if !found || slices.ContainsFunc(all, func(name string) bool { return !slices.Contains(right, name) }) {
		return line + ". Repaired since, and right now: " + strings.Join(right, ", ")
	}
	return before + strings.TrimSuffix(worker.ThoughtUpCases, ": ") + ". Not right at first, and right now: " + cases
}

// onlyLooked says what the check of an unproven step did, when it has one of its own.
func onlyLooked(s *task.Step) string {
	if s.CheckFrom != "user" && s.CheckFrom != "model" {
		return ""
	}
	if s.NoTests {
		return ", its check runs the tests, and there are none: " + py.Head(oneLine(s.Check), 300)
	}
	if worker.OnlyWords(s) {
		return ", its check only looks for words in the text of the program, and does not run it: " + py.Head(oneLine(s.Check), 300)
	}
	return ", its check only looks whether the program is there or can be started: " + py.Head(oneLine(s.Check), 300)
}

const mostUnrun = 6 // messages of the program that no check has seen

const mostSaid = 10 // lines of what a check printed

// saidLast is what a check printed, whole lines, without what is meant for the model: the commands that ran. The end counts most.
func saidLast(text string) []string {
	text, _, _ = strings.Cut(text, "\nThe commands of the check that ran")
	var lines []string
	for n, line := range py.Splitlines(text) {
		if line = strings.TrimRight(line, " \t\r"); py.Strip(line) != "" && !(n == 0 && strings.HasPrefix(line, "exit ")) {
			lines = append(lines, py.Head(line, 240))
		}
	}
	if len(lines) > mostSaid {
		half := mostSaid / 2
		lines = append(append(append([]string{}, lines[:half]...), "..."), lines[len(lines)-half:]...)
	}
	return lines
}

// whatNow is how a person gets it repaired. same: the options that they have to give again.
func whatNow(word string, state *task.State, same string) (out []string) {
	defer func() {
		for i := range out {
			if strings.Contains(out[i], "untildone r") {
				out[i] += same
			}
		}
		if len(out) > 0 && state.Trouble != "" && !strings.HasPrefix(state.Trouble, "the disk is full") && state.Config.ServerCmd == "" {
			what := "  The model server did not answer: first see that it runs"
			if strings.HasPrefix(state.Trouble, "the model server answers") || strings.HasPrefix(state.Trouble, "the model server refuses") {
				what = "  The model server answered, but did not work: first see to that"
			}
			out = append(out, what+", or add to the command: --url ADDRESS")
		}
	}()
	if word == "UNPROVEN" && len(worker.OnlySuspected(state)) > 0 { // first, as in the verdict: what else the last look left open is said of a program that is done
		return []string{"  If these cases are right:       untildone rework",
			"  If they are wrong:              nothing, the program is finished as it is (to have it said for a task of the line: untildone queue rework ID --accept)",
			"  If something else is wrong:     untildone rework \"what should be different\""}
	}
	if word == "UNPROVEN" && len(state.NotCompared)+len(state.SameAlways)+len(state.EmptyBreaks) > 0 && len(first(worker.Untested(state))) == 0 {
		if len(state.NotCompared) > 0 && !worker.RuleOff("yes-seen") {
			out = append(out, "  If you looked and it is right:  nothing, the program is finished as it is (to have it said for a task of the line: untildone queue rework ID --accept)")
		}
		return append(out, "  If something in it is wrong:    untildone rework \"what should be different\"",
			"  Or say what proves it:          untildone rework --step N --check \"COMMAND\"")
	}
	if word == "UNPROVEN" && (state.OnlyOwn || len(state.OwnSteps) > 0) && !state.LookSkipped && len(first(worker.Untested(state))) == 0 {
		if state.Drafted {
			out = append(out, "  If the checks are right:        take that line out of TASK.md, then: untildone run")
		} else if s := lastTested(state); s != nil && !strings.ContainsAny(s.Check, "\n") && len(s.Check) <= 200 {
			out = append(out, fmt.Sprintf("  If this test is right:          untildone rework --step %d --check %s", s.ID, py.Quote(s.Check)))
		}
		return append(out, "  If something in it is wrong:    untildone rework \"what should be different\"",
			"  Or say what proves it:          untildone rework --step N --check \"COMMAND\"")
	}
	if untested, _ := worker.Untested(state); word == "UNPROVEN" && state.Unsure != "" && !state.LookSkipped && len(untested) == 0 && len(worker.OnlySuspected(state)) == 0 {
		if worker.NoCaseOnly(state) { // another run would write no other cases for these rules: it does not try them again
			return append(out, "  If you looked and it is right:  nothing, the program is finished as it is (to have it said for a task of the line: untildone queue rework ID --accept)",
				"  If something in it is wrong:    untildone rework \"what should be different\"")
		}
		try, room := "untildone run", ""
		if state.Config.Ctx < worker.RoomForRules {
			try += fmt.Sprintf(" --ctx %d", worker.RoomForRules)
		} else if worker.TooLongForRules(state) { // the same window would be too small again
			try, room = try+" --ctx N", fmt.Sprintf("    N has to be more than %d: as large as the model and the memory allow", state.Config.Ctx)
		}
		out = append(out, "  To have the rules tried:        "+try)
		if room != "" {
			out = append(out, room)
		}
		return append(out, "  If something in it is wrong:    untildone rework \"what should be different\"")
	}
	if untested, _ := worker.Untested(state); word == "UNPROVEN" && state.LookSkipped && len(untested) == 0 {
		return []string{"  To have it tried:               untildone run",
			"  If something in it is wrong:    untildone rework \"what should be different\""}
	}
	for _, s := range state.Steps {
		if s.OnlyEnd && s.Status != "done" {
			out = append(out, fmt.Sprintf("  If the program of step %d may end so:  untildone rework --step %d --check %s", s.ID, s.ID, py.Quote(cmp.Or(worker.EndsAsItMay(s.Check), "{ COMMAND || true; } | ..."))))
		}
	}
	if len(out) > 0 {
		return append(out, "  If something in it is wrong:    untildone rework \"what should be different\"")
	}
	switch word {
	case "FAILED":
		if !slices.ContainsFunc(state.Steps, func(s *task.Step) bool { return s.Status != "done" }) { // no plan yet, or only the last look is missing
			return []string{"  To go on with it:               untildone run"}
		}
		if state.Status == "incomplete" { // the work was cut off: there is nothing to repair yet
			return []string{"  To go on with it:               untildone run",
				"  If something in it is wrong:    untildone rework \"what should be different\"",
				"  Or say what proves it:          untildone rework --step N --check \"COMMAND\""}
		}
		if stuck(state) { // "more of the same will not help" stands above: it is not offered
			return []string{"  Say what is wrong:              untildone rework \"what should be different\"",
				"  Or say what proves it:          untildone rework --step N --check \"COMMAND\""}
		}
		return []string{"  To have it repaired:            untildone rework",
			"  Better, say what is wrong:      untildone rework \"what should be different\"",
			"  Or say what proves it:          untildone rework --step N --check \"COMMAND\""}
	case "UNPROVEN":
		if untested, _ := worker.Untested(state); !slices.ContainsFunc(untested, worker.Testable) { // the checks are the person's own, or it is no program
			return []string{"  Say what proves it:             untildone rework --step N --check \"COMMAND\"",
				"  If something in it is wrong:    untildone rework \"what should be different\""}
		}
		return []string{"  To have a test written for it:  untildone rework",
			"  If something in it is wrong:    untildone rework \"what should be different\""}
	}
	return nil
}

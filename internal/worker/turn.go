package worker

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/actions"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The second half of a turn: do what the model asked for, look at the check, say what came of it.

// verdict of the check: nil when it did not run.
type verdict = *bool

func passes(v verdict) bool { return v != nil && *v }
func fails(v verdict) bool  { return v != nil && !*v }

// act returns why the attempt is over, "" when it goes on.
func (a *attempt) act(c *call) string {
	step := a.step
	c.brief = describe(c.Action)
	key := a.run(c)
	if len(c.closed) > 0 && c.ok {
		c.result += ". Python could not read it as you wrote it: a bracket, a quote or a colon was missing. It was added, and now there is: " + strings.Join(firstOf(c.closed, 3), "; ")
	}
	before := a.now
	a.now = a.space.Fingerprint()
	c.changed = a.now != before
	if done, there := a.results[key]; there && c.changed && actions.Writes(c.Tool) {
		a.results[key] = result{a.now, done.text, done.ok}
	}
	if thought := flat(c.Get("thought")); c.changed {
		step.LastSaid = ""
	} else if thought != "" && a.cfg.Think != 0 && !ruleOff("last-words") {
		step.LastSaid = py.Head(thought, thoughtKept)
	}
	if a.looks++; c.changed || c.Tool == "done" || c.Tool == "note" {
		a.looks = 0
	}
	if a.still++; c.changed || actions.Writes(c.Tool) { // to write what is there already is a mistake, not hesitation
		a.still = 0
	}
	if a.onlyLooked++; c.changed || !looksOnly(c.Action) {
		a.onlyLooked = 0
	}
	if c.Tool == "write_file" && c.ok && !c.changed && c.wroteAFile() && step.Check != "" && step.LastCheck != "" && !a.offLimits {
		// Told only that nothing changed, 8 of 10 small models answered that the file is right then, and wrote it again.
		c.again = true
		c.result += ". As it is, it FAILS the check: a different content is needed"
		if a.passesAndBreaks(step) {
			c.result = strings.TrimSuffix(c.result, "it FAILS the check: a different content is needed") + "it breaks finished work: a different content is needed"
		}
	}
	if c.changed {
		step.Unsteady = false
	}
	var passed verdict
	// Of a program that is right only now and then, a check that passes after a look says nothing: something has to be changed first.
	if step.Check != "" && (c.changed || !step.Unsteady && (c.again || c.Tool == "done" || c.Tool == "run" && c.ok)) {
		good := a.tryCheck(c)
		if !good {
			a.failure(step)
			good = a.passedSecond()
		}
		passed = &good
		a.now = a.space.Fingerprint()
		a.checked = a.now
		c.changed = c.changed || a.now != before
	}
	if step.Check == "" && (c.changed || c.Tool == "done") {
		if step.LastCheck, _ = a.setRight(step, true); step.LastCheck != "" {
			a.misplaced, passed = step.LastCheck, new(bool)
			a.now = a.space.Fingerprint()
		}
	}
	if a.misplaced != "" && fails(passed) && (actions.Writes(c.Tool) || c.Tool == "delete") {
		a.denied[c.Tool] = true // the same again would only be undone again
	}
	if a.same = ""; c.Tool == "write_file" && !c.changed {
		a.same = c.Get("path")
	}
	var broken []*task.Step
	// The rule still-broken: also when this turn changed nothing. A 40B model broke `late` in one turn, which was not done for that reason; in
	// the next one it only looked, the check of its own step passed as before, and the step was done with `late` still broken.
	if c.changed || passes(passed) && !ruleOff("still-broken") {
		broken = a.brokenBy(step)
		a.broke = broken
		// What the checks of finished work write (a database, a log) is not the model's doing: the next `read_file` counted as a change, and
		// with a check that writes something new each time a model that only looked was never stopped for it.
		looked := a.checked == a.now
		if a.now = a.space.Fingerprint(); looked {
			a.checked = a.now
		}
	}
	if len(broken) > 0 && passes(passed) {
		// Done, but at the cost of something finished: not done. If that keeps happening the checks may contradict each other; then
		// let it through, so that Run sees it and can say so.
		if c.changed {
			step.Clashes++
		}
		c.own = true
		enough := step.Clashes > 4 && !guess(step) // what the person has shown is never given up for a guess
		if step.Clashes >= 2 && guessedOnly(step, broken) {
			a.overruled(broken)
			enough, broken, a.broke = true, nil, nil
		}
		passed = &enough
	}
	better := fails(passed) && len(broken) == 0 && c.changed && farther(step.Score, step.Best)
	worse := fails(passed) && !c.own && c.changed && farther(step.Best, step.Score)
	if better {
		a.gotFarther(step)
		a.log("farther", "step", step.ID, "score", step.Score)
	}
	a.log("turn", with(c.row, "tool", c.Tool, "call", c.brief, "ok", c.ok, "changed", c.changed, "check", passed, "partial", c.Partial)...)
	if passes(passed) || c.Tool == "done" && step.Check == "" && passed == nil {
		return "done"
	}
	a.noteProgress(c, passed)
	how := "failed"
	if c.ok {
		how = "ok"
	}
	a.talk.add(append(c.said, a.message(c, passed, broken, better, worse)),
		fmt.Sprintf("turn %d: %s -> %s: %s", a.turn, c.brief, how, py.Head(flat(c.result), 90)))
	a.save()
	a.kept.TurnOver()
	if guess(a.step) && a.step.Clashes >= mostClashes {
		return "the cases that the model thought up contradict what was right before"
	}
	if a.strikes >= 4 {
		return "it kept repeating the same actions"
	}
	if a.idle >= a.cfg.StallTurns && a.idle >= a.cfg.StallTurns+a.moreToRead() {
		return fmt.Sprintf("%d turns without any new result", a.idle)
	}
	return ""
}

// moreToRead: how many more turns without anything new an attempt has when the program is in more than one file.
//
// The parts of a plan had them, the steps of a person did not (the rule more-to-read). "Add the command late to reports.py and library.py" was four
// looks at the files and the example, then the attempt was over, before it had heard that it has looked enough. The next one knew nothing of what
// was seen and looked at the same again: 18 minutes in the last step of one project. In the saved runs the model changed a file 23 of 32 times when it could go on after
// four such turns, within four more, and never after eight: so three more at most.
func (a *attempt) moreToRead() int {
	if files := a.partFiles(a.step); len(files) > 0 || ruleOff("more-to-read") {
		return len(files)
	}
	if a.still < a.cfg.StallTurns {
		return 0 // it wrote the same again: that is no reading, and the next attempt may change more files (mend-later)
	}
	return min(len(a.together(a.step)), 3)
}

// gotFarther keeps the files as they are now as the best version of the step.
func (w *Worker) gotFarther(step *task.Step) {
	step.Best, step.Cleaned = step.Score, step.Turns
	if !ruleOff("progress-earns") && farther(step.Score, step.Record) {
		// Best is forgotten when a step begins again from its files, the record is not: to be back where it was earns nothing.
		if len(step.Record) > 0 { // nor does the first answer
			step.Farthest = tries(step)
		}
		step.Record = step.Score
	}
	must(w.space.Save(w.snapshot(step, "-best")))
}

// run executes the call, unless it would only repeat an earlier one. It returns the key of the call.
func (a *attempt) run(c *call) string {
	parts := []any{c.Tool, c.Get("content"), c.Get("from_line")}
	args, _ := actions.Args(c.Tool)
	for _, name := range args {
		parts = append(parts, c.Get(name))
	}
	key := digest(parts...)
	earlier, there := a.results[key]
	repeated := there && earlier.files == a.now
	switch {
	case c.Tool == "done":
		c.ok, c.result = true, "The check decides."
	case c.unshown:
		c.result = fmt.Sprintf("error: %s is too long to be written whole: its writer is not shown all of it, and what is in it would be lost. "+
			"Change lines of it with edit_lines, or add to it with append_file.", c.Get("path"))
		a.longFiles, a.denied["write_file"] = true, true
		a.log("unseen_write_refused", "step", a.step.ID, "path", c.Get("path"))
	case actions.Writes(c.Tool) && a.notBlood(c.Get("path")): // nothing is written: the file would be in the wrong language
		c.result = refusedLanguage(c.Get("path"))
		a.log("other_language", "step", a.step.ID, "path", c.Get("path"))
	case c.Tool == "run" && a.tooWide(c.Get("command")) != "":
		c.result = a.tooWide(c.Get("command"))
		a.log("search_refused", "step", a.step.ID, "command", c.Get("command"))
	case c.Tool == "run" && cutAtQuote(c.Get("command")):
		c.result = fmt.Sprintf("error: nothing was run. Your command ended at a double quote, and only this arrived: %s\n"+
			`Inside the JSON write \" for a double quote, or use single quotes in the command.`, py.Strip(c.Get("command")))
		a.log("command_cut", "step", a.step.ID, "command", c.Get("command"))
	case c.Tool == "note":
		c.ok, c.result = true, "Already noted. Now act."
		if fact := py.Head(flat(c.Get("text")), 200); fact != "" && !slices.Contains(a.state.Notes, fact) {
			a.state.Notes = lastOf(append(a.state.Notes, fact), 30)
			c.result = "Noted. Now act."
		}
	case repeated && earlier.ok && c.Tool == "write_file" && c.wroteAFile() && a.step.Check != "" && a.recheckCost < 10:
		c.again, c.ok, c.result = true, true, "you wrote exactly the same content again, and it does not pass"
		if a.passesAndBreaks(a.step) {
			c.result = "you wrote exactly the same content again, and it breaks finished work"
		}
	case a.onlyLooked >= 3 && a.step.Check != "" && looksOnly(c.Action):
		// A step that a command finishes keeps its commands (chmod, git); what only looks has had its three turns.
		a.denied["read_file"] = true
		c.result = "REFUSED: you have looked enough, and looking changes nothing. Change something now: write a file, or run a command that does the work."
	case repeated:
		// Same call, same files: it would give the same answer. Refuse, show the answer, take the tool away.
		a.strikes++
		c.result = "REFUSED: you already did exactly this and nothing changed since. Its result was:\n" + clip(earlier.text, 700) + "\nDo something different now."
		if c.Tool != "run" || a.strikes >= 2 {
			a.denied[c.Tool] = true
		}
		a.log("repeat_refused", "step", a.step.ID, "call", c.brief, "strikes", a.strikes)
	default:
		before := a.changedNow(c)
		a.space.Page = share(a.talk.budget(), 0.2) // what message() shows of a result
		c.ok, c.result = a.space.Act(c.Action)
		// Told "wrote library.py (46 lines)" right under its own places, a 40B model took their marks for lines of the file, and began again from nothing.
		if at := strings.IndexByte(c.result, '\n'); c.ok && c.places > 0 && at > 0 {
			c.result = fmt.Sprintf("changed %d %s of %s, which has %d lines now; <<<<<<<, ======= and >>>>>>> were only marks of your reply and are not in the file",
				c.places, map[bool]string{true: "place", false: "places"}[c.places == 1], c.Get("path"), len(py.Splitlines(c.Get("content")))) + c.result[at:]
		}
		a.spoiled(c, before)
		if first := a.comesFrom(a.step, c.Get("path")); first != "" && !c.ok && c.Tool == "read_file" {
			c.result = "error: " + first
		}
		a.results[key] = result{a.now, c.result, c.ok}
		if c.ok && actions.Writes(c.Tool) && !a.offLimits {
			a.wrote(c)
		}
	}
	return key
}

// wrote remembers what was changed last, and where.
func (a *attempt) wrote(c *call) {
	path, err := a.space.Resolve(c.Get("path"))
	must(err)
	rel := a.space.Rel(path)
	if parts := strings.Split(c.result, "(+):\n"); len(parts) > 1 {
		a.step.LastEdit = "in " + rel + ": " + clip(strings.ReplaceAll(parts[1], "\n", " / "), 260)
	}
	others := keepIf(a.step.Touched, func(name string) bool { return name != rel })
	a.step.Touched = lastOf(append(others, rel), 6)
}

// tryCheck runs the check, and gives a written file that fails it other chances: without what was copied, then in other versions.
func (a *attempt) tryCheck(c *call) bool {
	step := a.step
	passed := a.check(step)
	if !passed {
		if told, now := a.writeAsTold(step); len(told) > 0 {
			passed = now
			c.result += ". Blood could not read it as you wrote it, and its compiler said exactly how to write it. That was done: " + strings.Join(firstOf(told, 6), "; ")
			if path, err := a.space.Resolve(c.Get("path")); err == nil && c.Tool == "write_file" && isFile(path) {
				if now, err := py.ReadText(path); err == nil && now != c.Get("content") {
					c.Set("content", now) // the model sees the file as it is now: it writes again what it sees
					if c.wroteAFile() {
						c.said[2] = block(now)
					}
				}
			}
		}
	}
	if passed || a.misplaced != "" || c.Tool != "write_file" || !c.ok || a.recheckCost >= 10 { // not ok: refused, and something else changed the files
		return passed
	}
	path, err := a.space.Resolve(c.Get("path"))
	must(err)
	if short := a.shorter(c.Get("content")); short != "" {
		score := step.Score
		write(path, short)
		passed = a.check(step)
		keep := passed || farther(step.Score, score)
		a.log("copied_part_left_out", "step", step.ID, "path", c.Get("path"), "check", passed, "kept", keep)
		if keep {
			c.Set("content", short)
			c.result = fmt.Sprintf("wrote %s (%d lines); lines you had copied from other files were left out", c.Get("path"), len(py.Splitlines(short)))
			if c.wroteAFile() {
				c.said[2] = block(short)
			}
		} else {
			write(path, c.Get("content"))
			passed = a.check(step)
		}
	}
	old := false
	if !passed {
		old = a.seenChecks[a.failure(step)]
		passed = a.passedSecond()
	}
	failsTheOldWay := !passed && old
	if failsTheOldWay && c.wroteAFile() && a.recheckCost < 10 && (c.again || step.Attempts > 1 || a.turn > 1) {
		var text string
		c.beside = a.beside(step, c.Get("path"))
		text, passed = a.otherVersions(step, a.talk.system, c.start, c.Action, a.seenChecks)
		if text != c.Get("content") {
			c.said[2] = block(text)
			c.result = fmt.Sprintf("wrote %s (%d lines)", a.space.Rel(path), len(py.Splitlines(text)))
		}
	}
	return passed
}

// passesAndBreaks: the check of the step itself passed the last time, and the work was not taken because it broke a finished step.
func (w *Worker) passesAndBreaks(step *task.Step) bool {
	exit, _, _ := strings.Cut(step.LastCheck, "\n")
	return exit == "exit 0" && len(w.broke) > 0 && w.misplaced == ""
}

// noteProgress: progress is a state of the files or an output of the check that was never seen before.
func (a *attempt) noteProgress(c *call, passed verdict) {
	a.progress = !a.seenStates[a.now]
	a.seenStates[a.now] = true
	if fails(passed) {
		check := a.failure(a.step)
		a.passedSecond() // act has decided already: a pass that was not taken because it broke another step is none for the next turn
		a.progress = a.progress || !a.seenChecks[check]
		a.seenChecks[check] = true
	}
	if a.idle++; a.progress {
		a.idle = 0
	}
	a.acted = a.acted || c.changed || c.Tool == "run"
}

// message is what the model hears about its call.
func (a *attempt) message(c *call, passed verdict, broken []*task.Step, better, worse bool) string {
	budget := a.talk.budget()
	out := "RESULT: " + clip(c.result, share(budget, 0.2))
	if c.own {
		out += fmt.Sprintf("\n\nThe check of this step PASSES now: %s", a.step.Check)
	} else if fails(passed) {
		out += fmt.Sprintf("\n\nCHECK STILL FAILS (%s):\n%s", cmp.Or(a.step.Check, "none"), clip(a.step.LastCheck, share(budget, 0.1)))
		if known := a.library(a.step.LastCheck); known != "" {
			out += "\n\n" + known
		}
		if better {
			out += "\n\nThis got farther than before: keep it, and fix what is left."
		} else if worse {
			out += "\n\nThis is WORSE than an earlier version: the check now stops sooner."
		}
		if c.beside != "" {
			out += "\n\n" + c.beside
		}
	}
	if len(broken) > 0 {
		var ids []int
		var rows []string
		for _, b := range broken {
			ids = append(ids, b.ID)
			rows = append(rows, fmt.Sprintf("step %d (%s), check: %s", b.ID, clip(b.Text, 80), clip(b.Check, 160)))
		}
		a.log("broke", "step", a.step.ID, "broken", ids)
		out += "\n\nWARNING: this BROKE finished work. Repair it: " + strings.Join(rows, "; ")
		// Without what the check said, a 40B model that had left out one conversion guessed for five minutes what it had broken.
		if said := py.Strip(a.brokeSays[broken[0].ID]); said != "" && !ruleOff("broke-says") {
			out += fmt.Sprintf("\nThe check of step %d says:\n%s", broken[0].ID, clip(said, share(budget, 0.1)))
			if known := a.library(said); known != "" {
				out += "\n\n" + known
			}
		}
	}
	if a.looks >= 4 {
		a.denied["read_file"] = true
		out += "\n\nYou have looked enough. Change something now: write or edit a file, or run a command that does the work."
	}
	return out
}

// thoughtKept is how many characters of the last thought the next attempt is told.
const thoughtKept = 300

// cutAtQuote, the rule cut-at-quote: `grep -n "def f" x.py` inside JSON, where the first double quote ends the word: `grep -n ` came. It was run, and the
// model read how grep is used, three times in a row. Nobody ends a command with a blank otherwise.
func cutAtQuote(command string) bool {
	bare := strings.TrimRight(command, " ")
	return !ruleOff("cut-at-quote") && bare != "" && bare != command && !strings.HasSuffix(bare, `\`) && !strings.ContainsAny(bare[len(bare)-1:], "\n;&|")
}

package worker

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// Run works until every check passes together, or the time is up. It returns the final status: done, finished or incomplete.
func (w *Worker) Run() string {
	state := w.state
	var checks []string
	for _, s := range state.Steps {
		if s.CheckFrom == "user" {
			checks = append(checks, s.Check)
		}
	}
	w.lookAround()
	if len(state.YesTo) > 0 && state.YesOf == "" && state.YesSaw != ProgramsIn(w.space.Root) {
		w.yesOver() // changed by hand after the yes: nobody has said that of this program
	}
	if original := filepath.Join(w.store.Dir, "original"); !exists(filepath.Join(original, "list.json")) {
		must(w.space.SaveOriginal(original)) // stays: whatever the model does to a file of yours can be undone
	}
	w.space.Ordered, w.space.Theirs = w.mayChange, state.Theirs
	must(w.space.ProtectFrom(filepath.Join(w.store.Dir, "protected"), checks, state.Protect))
	w.forgetCases() // also when the look at the rules does not come again: a case that nobody judged is no part of the work
	w.yoursStays()
	w.guardOwn()
	w.keep(keepIf(state.Guarded, func(name string) bool { return isFile(under(w.space.Root, name)) && !w.toWrite(name) }))
	if len(state.YesTo) > 0 && state.YesOf == "" { // only now: what is watched over is no part of it
		state.YesOf = w.programsNow()
	}
	if len(state.Steps) == 0 {
		state.Plans++ // counted before the work: a worker that is killed halfway must not start over for ever
		w.save()
		w.Plan(state.Plans <= 3)
		if len(state.Steps) == 0 { // the time was over: the next run asks again
			state.Plans--
			return w.close("incomplete")
		}
	}
	if skip := filepath.Join(w.store.Dir, "skip"); exists(skip) { // the supervisor: the worker crashed on this step every time
		must(os.Remove(skip))
		open := w.open()
		if len(open) == 0 { // all that was left is the last look at the checks
			state.Why = "the worker crashed on the last round of checks again and again, so that round was left out"
			return w.close("finished")
		}
		step := open[max(0, slices.IndexFunc(open, func(s *task.Step) bool { return s.Status == "active" }))]
		step.Final = true
		w.leave(step, "the worker crashed on it again and again")
	}
	for {
		w.lookAround()
		w.leaveOut()
		w.goalInstead()
		open := w.open()
		if len(open) == 0 {
			if status := w.lastLook(); status != "" {
				if w.Doubt && status != "incomplete" {
					w.FindWeakChecks()
				}
				return w.close(status)
			}
			continue
		}
		over := w.cfg.Over(0)
		left := w.withAttempts(open)
		if (over || len(left) == 0) && w.finishPassing(open) { // a later step may have repaired one that has no attempts left
			continue
		}
		if (over || len(left) == 0) && !slices.ContainsFunc(open, func(s *task.Step) bool { return !s.Prove }) { // all were finished before a test was wanted
			for _, step := range open {
				step.Prove, step.Status = false, "done"
			}
			continue
		}
		if open = left; over || len(open) == 0 {
			if ids := OnlySuspected(w.state); len(ids) > 0 && !ruleOff("doubt-ends") && len(w.brokenBy(nil)) == 0 {
				for _, step := range w.open() {
					w.letStand(step)
				}
				return w.close("finished")
			}
			w.StillDone()
			return w.close("incomplete")
		}
		// In order, but a step that has used up its round waits while the others get theirs.
		w.workOn(slices.MinFunc(open, func(a, b *task.Step) int {
			if rounds := a.Turns/w.cfg.RoundTurns - b.Turns/w.cfg.RoundTurns; rounds != 0 {
				return rounds
			}
			return a.ID - b.ID
		}))
	}
}

// StillDone opens the finished steps whose checks fail now. It is for a run that ends without a last look: what an unfinished step has broken, or a
// person has changed since the run before, must not be reported as done.
func (w *Worker) StillDone() {
	w.lookAround()
	for _, step := range w.brokenBy(nil) {
		step.Status = "todo"
		w.log("regressed", "step", step.ID)
	}
}

// lookAround: a folder like dist/ is only looked into when a step or its check names it.
func (w *Worker) lookAround() {
	var texts []string
	for _, step := range w.state.Steps {
		texts = append(texts, step.Text, step.Check)
	}
	w.space.LookAt(texts)
}

// open lists the steps that still need work.
func (w *Worker) open() []*task.Step {
	return slices.DeleteFunc(slices.Clone(w.state.Steps), ended)
}

// finishPassing: the clock or the attempts ran out between the work and its check.
func (w *Worker) finishPassing(open []*task.Step) bool {
	passing := slices.DeleteFunc(slices.Clone(open), func(s *task.Step) bool { return s.Check == "" || w.unsteady(s) || !w.check(s) })
	for _, step := range passing {
		w.hearLater(step) // P635: also when the time is over; the new step is then not done
		w.finish(step, "check")
	}
	return len(passing) > 0
}

// rework takes up again what did not end well, when every step has ended: a step that was given up gets all its tries once more, and a
// step that nobody tested gets a test. At most --rework rounds. A step is given up so that the work goes on, not because there was
// nothing left to try: an 8B model had used a quarter of its four hours when the one step that the others needed was left for good.
//
// A check is never made easier. Only one that the model thought up, and that was dropped because it never passed, is replaced by another
// one of the model (the rule another-check); the report still shows it. A step whose last round got no farther than it was before is left as it is: more of the
// same is only time.
func (w *Worker) rework() bool {
	if w.state.Reworks >= w.cfg.Rework || w.cfg.Left() < 120 {
		return false
	}
	var again, untested []int
	unproven, _ := Untested(w.state)
	for _, s := range w.state.Steps {
		switch {
		case s.Status == "settled" && !s.Final && s.Check != "" && (!s.Suspected || ruleOff("doubt-ends")) && (w.cfg.MaxAttempts <= 0 || s.Attempts-s.Spared < w.cfg.MaxAttempts):
			if s.Rounds > 0 && !farther(s.Best, s.Reached) {
				continue
			}
			s.Status, s.Before, s.Empty = "todo", tries(s), false
			s.Reached = slices.Clone(s.Best)
			s.Rounds++
			again = append(again, s.ID)
		case givenUpForItsCheck(s) && (w.cfg.MaxAttempts <= 0 || s.Attempts-s.Spared < w.cfg.MaxAttempts):
			dropped, said, best := s.Dropped, s.DroppedSaid, slices.Clone(s.Best)
			TakeUp(s, "", "")
			s.Dropped, s.DroppedSaid, s.Reached, s.Rounds = dropped, said, best, 1
			again = append(again, s.ID)
		case slices.Contains(unproven, s) && Provable(s) && s.Rounds == 0 && !s.Ticked && (w.cfg.MaxAttempts <= 0 || s.Attempts < w.cfg.MaxAttempts) && (s.PartOf == "" || s.Apart || ruleOff("mend-parts")): // the program proves its parts
			ProveIt(s)
			s.Rounds = 1
			untested = append(untested, s.ID)
		}
	}
	if len(again)+len(untested) == 0 {
		return false
	}
	w.state.Reworks++
	w.log("once_more", "round", w.state.Reworks, "steps", slices.Concat(again, untested), "untested", untested)
	w.save()
	return true
}

// withAttempts leaves the steps that --attempts still allows to be worked on. A check that passes now and then uses no attempt when
// its step is done again, so that counts too.
func (w *Worker) withAttempts(open []*task.Step) []*task.Step {
	most := w.cfg.MaxAttempts
	return slices.DeleteFunc(slices.Clone(open), func(s *task.Step) bool { return most > 0 && (s.Attempts-s.Spared >= most || s.Regressed > most) })
}

// lastLook runs every check again. It returns the final status, "" when a step has to be done again.
func (w *Worker) lastLook() string {
	state := w.state
	state.LookSkipped = false
	var broken []*task.Step
	for range 2 { // again when the checks themselves changed files: the last one may have undone what the first one saw
		before := w.space.Fingerprint()
		for _, s := range state.Steps {
			files := ""
			if s.Regressed >= 3 {
				files = w.space.Fingerprint()
			}
			said := s.LastCheck
			passes := s.Check == "" && w.stillThere(s) || s.Check != "" && w.check(s)
			if passes && s.Status == "settled" && w.unsteady(s) { // that it passes now is not why it was given up
				s.LastCheck = said
			}
			s.OnlyEnd = s.OnlyEnd && !passes && w.onlyTheEnd(s) // later work may have changed what it compares
			switch {
			case s.Status == "settled": // it had its chance; later work may have repaired it
				if passes && s.Check != "" && !earned(s) { // as in finish: the tests that it did not pass decide
					s.Check, s.CheckFrom, s.LastCheck = s.Dropped, "model", s.DroppedSaid
					passes = w.check(s)
				}
				if passes && s.Check != "" && !w.unsteady(s) {
					s.Status = "done"
				}
			case !passes && w.cfg.Effort > 0 && s.Regressed >= 3:
				why := w.whyBrokenAgain(s)
				s.Final = true
				s.Unsteady, s.WrongWith = true, w.space.Fingerprint() // when it passes later with the same files, nobody has repaired it
				if s.WrongWith != files {                             // the check itself writes files: only the programs can tell of a repair
					s.WrongWith = w.programsNow()
				}
				w.settle(s, why)
			case !passes:
				broken = append(broken, s)
			}
		}
		if len(broken) > 0 || w.space.Fingerprint() == before {
			break
		}
	}
	if len(broken) == 0 {
		w.partsApart()
	}
	if len(broken) == 0 && w.rework() {
		return ""
	}
	// A case that stays open is no reason to stop looking: seven rules were never tried for it, and the program was wrong in one of them.
	givenUp := func(s *task.Step) bool { return s.Status == "settled" && (!s.Suspected || ruleOff("looks-on")) }
	if len(broken) == 0 && !slices.ContainsFunc(state.Steps, givenUp) {
		step, why := w.finalLook()
		if step != nil {
			step.Unsteady, step.WrongWith = true, w.programsNow()
			step.LastCheck += "\n(note: " + why + ")"
		}
		if step != nil && w.cfg.Effort > 0 && step.Regressed >= 3 { // its check passes, so the count above never sees it
			step.Final = true
			w.settle(step, "its program is not right each time that it is run")
		} else if step != nil {
			broken = append(broken, step)
		} else {
			w.noteUnrun()
			if w.handsFree() || w.tryRules() {
				return ""
			}
		}
	}
	if len(broken) == 0 {
		state.Why = ""
		if slices.ContainsFunc(state.Steps, func(s *task.Step) bool { return s.Status == "settled" }) {
			return "finished"
		}
		state.NotCompared = w.notSeen(w.notCompared())
		state.OnlyOwn = w.onlyOwnTests()
		return "done"
	}
	var ids []string
	most := 0
	for _, step := range broken { // a later step undid an earlier one
		step.Status = "todo"
		step.Regressed++
		most = max(most, step.Regressed)
		ids = append(ids, strconv.Itoa(step.ID))
		w.log("regressed", "step", step.ID)
	}
	if most >= 5 && state.Why == "" {
		// Finished five times and broken again by the others each time. Perhaps no amount of work satisfies both. That is for a person
		// to decide, so it is reported in the status, and the work goes on.
		state.Why = "checks contradict each other: finishing the other steps keeps breaking step " + strings.Join(ids, ", ")
		w.log("contradiction", "why", state.Why)
	}
	if w.cfg.Over(0) || len(w.withAttempts(broken)) == 0 { // a check that passes every second time would go on after the limit
		return "incomplete"
	}
	w.save()
	return ""
}

// whyBrokenAgain says why a step that was finished and found broken in the last look, time after time, is given up. "Other steps keep breaking
// it" was said of the only step of a task, whose check passed every second time it was asked. What is known is said: the check failed and
// passed with nothing changed in between (runCheck saw it), or there is no other step, or it is one of the two.
func (w *Worker) whyBrokenAgain(step *task.Step) string {
	switch {
	case strings.Contains(step.LastCheck, notTheSame):
		return "its check does not say the same each time: it failed, and passed when it was run once more with nothing changed"
	case len(w.state.Steps) == 1:
		return "its check passed each time the step was finished, and failed each time that it was run again at the end"
	}
	return "other steps keep breaking it, or its check does not say the same each time"
}

// unsteady: the last look saw this step right and then wrong, and nothing has changed since: no program, or no file at all, where that is what
// was noted. A person can have repaired it between two runs, or the work on another step.
func (w *Worker) unsteady(step *task.Step) bool {
	if step.Unsteady && step.WrongWith != "" && step.WrongWith != w.programsNow() && step.WrongWith != w.space.Fingerprint() {
		step.Unsteady = false
	}
	return step.Unsteady
}

// programsNow stands for the programs of the project as they are.
func (w *Worker) programsNow() string {
	return digestOf(w.space, w.programs(), func(name string) bool { return !w.space.IsProtected(name) })
}

// ProgramsIn is a digest of all programs in a folder, for who looks at them without a worker.
func ProgramsIn(root string) string {
	space, names := workspace.New(root, nil, 0), []string{}
	for _, path := range space.FilesN(100) {
		if name := space.Rel(path); isProgramName(name) {
			names = append(names, name)
		}
	}
	return digestOf(space, names, func(string) bool { return true })
}

func digestOf(space *workspace.Space, names []string, counts func(string) bool) string {
	var all []any
	for _, name := range names {
		if counts(name) {
			text, _ := readStrict(under(space.Root, name))
			all = append(all, name, text)
		}
	}
	return digest(all...)
}

// ownStep makes the words of a person a step at the end, once.
func (w *Worker) ownStep(said string) {
	last := 0
	for _, s := range w.state.Steps {
		if s.Added && (s.Text == said || strings.HasPrefix(s.Text, said+"\n")) {
			return
		}
		last = max(last, s.ID)
	}
	w.store.AddStep(last+1, said, "", "")
	w.state.Steps[len(w.state.Steps)-1].Added = true
}

// hearLater: what a person has just said about a step that passes without work was not heard by anyone. As when nothing failed, it is a
// step of its own. Not when they were said about other steps too, and one of those was worked on with them, or still may be: what was put
// right there made this step pass, and asked for once more nothing could show the mistake, and a right program was FAILED.
func (w *Worker) hearLater(step *task.Step) {
	if Unheard(step) && !slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool {
		return s != step && s.Said == step.Said && (!ended(s) || !Unheard(s))
	}) {
		w.ownStep(step.Said)
	}
}

// workOn gives a step one attempt, or ends it.
func (w *Worker) workOn(step *task.Step) {
	if step.Prove { // it was finished, and a test for it is wanted: without one it stays what it was, and nothing is changed
		check := w.failFirst(step)
		step.Prove = false
		if check == "" {
			step.Status = "done"
			w.save()
			return
		}
		w.settleCheck(step, check, "model")
	}
	if step.Check == "" && step.CheckFrom != "none" {
		w.MakeCheck(step)
		w.leaveOut() // the first moment at which it can be seen
		if w.cfg.Over(0) {
			return
		}
	}
	if step.Check != "" && !w.unsteady(step) && w.check(step) {
		how := "check"
		if step.Turns == 0 {
			how = "already passing"
		}
		w.hearLater(step)
		w.finish(step, how)
		return
	}
	if w.spent(step) { // also here: a worker that is killed again and again never reaches the end of an attempt
		w.leave(step, fmt.Sprintf("%d turns, %d attempts", step.Turns, step.Attempts))
		return
	}
	if step.OnlyEnd = step.Attempts-step.Earlier >= triesForTheEnd && w.onlyTheEnd(step); step.OnlyEnd {
		step.Final = true
		w.settle(step, "what its check compares is right, and more tries do not change how the program ends")
		return
	}
	w.prepare(step)
	outcome := w.tryAttempt(step)
	w.clearScratch(step)
	if outcome == "done" {
		step.Unsteady = false
		how := "model's word"
		if step.Check != "" {
			how = "check"
		}
		w.finish(step, how)
		return
	}
	if outcome == outOfTime && step.Turns == step.Since { // the model never had a chance
		step.Attempts--
		step.Status = "todo"
		w.save()
		return
	}
	step.Unsteady = false
	w.learnFrom(step, outcome)
	w.repair(step)
	w.log("attempt_over", "step", step.ID, "n", step.Attempts, "why", outcome)
	if w.casesAgain(step) && w.check(step) && len(w.brokenBy(step)) == 0 {
		w.finish(step, "check")
		return
	}
	if doubtOver(step) && !w.check(step) {
		w.letStand(step)
		return
	}
	if w.spent(step) && (step.Check == "" || !w.check(step)) {
		w.settle(step, fmt.Sprintf("%d turns, %s other versions", step.Turns, py.G(step.Draws)))
		return
	}
	third := w.cfg.Effort / 3
	if w.cfg.Effort == 0 {
		third = 10
	}
	// The rule heard-first. A check says nothing as long as the language cannot read the program: that is no sign that it is impossible. Of a
	// 40B model that had a type wrong in one line the check was dropped after ten tries, and the step was given up after 108 of 600 seconds.
	if step.CheckFrom == "model" && !ruleOff("heard-first") && refusedAt(step.LastCheck) != nil {
		step.CheckTurn = tries(step)
	}
	// What compares with the example files of the user is not the model's idea: it stays. With it given up after ten tries, an
	// 8B model "finished" a program that printed nothing right, checked only for being there.
	// A test that was seen to fail because of the mistake is no guess either.
	if step.CheckFrom == "model" && !w.shownMistake(step) && !ownTests(step) && (ruleOff("examples-stay") || len(comparisons(step.Check)) == 0) && tries(step)-step.CheckTurn >= float64(third) {
		step.CheckTurn = tries(step)
		if (step.Dropped == "" || step.Dropped == step.Check) && !ruleOff("earned-done") { // the first: tests come before what the model thinks up
			step.Dropped, step.DroppedSaid = step.Check, step.LastCheck
		}
		step.RejectedChecks = append(step.RejectedChecks, step.Check) // its own check may be the impossible part
		step.Check, step.CheckFrom, step.LastCheck = "", "", ""
	}
	w.save()
}

// leave settles a step before an attempt. When a worker died in the middle of the last one, that attempt is put right first, as at the end of every
// other: the best version comes back, and what was finished. The state is saved before, because a check that kills the worker would do it each time.
func (w *Worker) leave(step *task.Step, why string) {
	if step.Status == "active" && step.Saved == step.ID {
		step.Status = "settled"
		w.save()
		step.Status = "active"
		w.clearScratch(step)
		w.repair(step)
	}
	w.settle(step, why)
}

// prepare puts down what the attempt starts from.
//
// The rule parts-stay: a program of several parts is not put back to its first draft. A 40B model had two of three examples right after 19
// minutes; 17 minutes later, without a third one, all its repairs were taken away, and it wrote the three files again. What ended worse than
// the best version goes back to that one at the end of each attempt.
//
// The rule several-stay: nor is a step of a person that is about several programs. mini.py was there at last, and was taken away with a tree.py that did
// not compile; then the check could not even begin.
func (w *Worker) prepare(step *task.Step) {
	task.ClearWay(w.store.Dir)
	w.partsOpen(step)
	if step.Status == "active" && step.Turns > step.Since {
		// The last attempt was cut off after it had done something, which was not enough: go another way, or the same thing happens again.
		step.Fails++
		w.log("interrupted_attempt", "step", step.ID, "n", step.Attempts)
	}
	// Another step has ended since the files were saved. What it made is in neither copy: to go back to one would take it away as something new.
	stale := step.Saved != step.ID
	if step.Status == "active" && !stale && step.Check != "" && len(step.Best) > 0 && farther(step.Score, step.Best) && len(w.brokenBy(step)) == 0 {
		w.gotFarther(step) // the worker died before it had noted that: else the next turn could spoil this version for good
	}
	if stale && step.Turns-step.Cleaned >= w.cfg.CleanTurns {
		step.Cleaned = step.Turns
	}
	if step.Turns-step.Cleaned >= w.cfg.CleanTurns && (ruleOff("parts-stay") || len(w.partFiles(step)) == 0) && (ruleOff("several-stay") || len(w.programsOf(step)) < 2) {
		step.Cleaned = step.Turns
		w.startClean(step)
		if step.Check != "" {
			w.check(step)
		}
	}
	kept := stale && exists(w.snapshot(step, "-best"))
	if aside := w.setAside(step, "-best"); kept && len(step.Best) == 0 && !exists(aside) { // AsItIs: the run may have been stopped in the middle of worse work
		must(os.MkdirAll(filepath.Dir(aside), 0o777))
		must(os.Rename(filepath.Join(w.snapshot(step, "-best"), "files"), aside))
		w.log("best_kept", "step", step.ID, "kept_in", aside)
	}
	if stale {
		step.Best = nil
	}
	fresh := len(step.Best) == 0
	if fresh {
		if step.Best = step.Score; len(step.Best) == 0 {
			step.Best = []int{0, 0, 0}
		}
		must(os.RemoveAll(w.snapshot(step, "-best")))
		must(os.RemoveAll(w.snapshot(step, "-first")))
	}
	if stale {
		if kept { // each attempt ends with the best version, so that is what is there now
			must(w.space.Save(w.snapshot(step, "-best")))
		}
		must(w.space.Save(w.snapshot(step, "")))
		w.start.files = nil
		step.Saved = step.ID
		w.sayFrom(step) // the check ran before the files were known
	}
	if step.Began == "" {
		step.Began = w.space.Fingerprint()
	}
	// What is there now has the score in Best, see firstStays. Not when the step has made nothing yet: "nothing" is no version.
	if fresh && step.Check != "" && farther(step.Best, []int{0, 0, 0}) && len(w.missing(step)) == 0 {
		must(w.space.Save(w.snapshot(step, "-first")))
	}
	if step.Creates == nil {
		if step.Creates = w.missing(step); len(step.Creates) > 0 {
			step.Creates = unique(append(step.Creates, w.stillToCome(step)...))
		}
	}
}

// tryAttempt: a mistake in the harness costs one attempt, never the task.
func (w *Worker) tryAttempt(step *task.Step) (outcome string) {
	defer func() {
		if wrong := recover(); wrong != nil {
			w.log("harness_error", "step", step.ID, "error", py.Head(fmt.Sprintf("%v\n%s", wrong, debug.Stack()), 1500))
			outcome = "an internal error"
		}
	}()
	return w.attempt(step)
}

// learnFrom writes down for the next attempts what this one did not reach.
//
// The rule last-words: and what the model said at its end. A 40B model found out that `else` is a name for the lexer and a sign for the parser, looked
// once more, and its attempt was over; the next one knew only the line of the error, and needed 11 turns to find it again. Only of a model that
// thinks before it acts: the guess of one that does not competes with the facts (no-theory).
func (w *Worker) learnFrom(step *task.Step, outcome string) {
	var last, errors []string
	rows := py.Splitlines(step.LastCheck)
	for _, line := range rows {
		if errorLine.Search(line) != nil {
			errors = append(errors, py.Strip(line))
		}
	}
	for _, line := range lastOf(rows, 3) {
		if py.Strip(line) != "" {
			last = append(last, line)
		}
	}
	if len(errors) > 0 { // of `program | diff - right.txt` the last lines are the right answer, the same every time
		last = lastOf(errors, 2)
	}
	what := fmt.Sprintf("attempt %d ended because %s; ", step.Attempts, outcome)
	if step.LastEdit != "" {
		what = "this change was not enough: " + step.LastEdit + "; "
	}
	step.LastEdit = ""
	if step.LastSaid != "" {
		defer func() {
			step.Tried[len(step.Tried)-1] += "; your last words in it, which nobody has proven: " + step.LastSaid
			step.LastSaid = ""
		}()
	}
	said := "the check then said: " + py.Head(strings.Join(last, " | "), 220)
	if w.passesAndBreaks(step) { // "the check then said: exit 0" does not tell why it was not enough
		said = fmt.Sprintf("the check of this step passed then, but the check of step %d (%s) did not any more, so it was not taken", w.broke[0].ID, py.Head(firstLine(w.broke[0].Text), 80))
	}
	step.Tried = lastOf(append(step.Tried, what+said), 6)
	step.Fails++
	step.Status = "todo"
}

// repair brings back finished work that the attempt broke, and the best version of this step.
func (w *Worker) repair(step *task.Step) {
	task.ClearWay(w.store.Dir)
	if len(w.brokenBy(step)) > 0 { // what was finished comes back; new files of this step stay
		aside := w.setAside(step, "-broke")
		files := w.backTo(w.snapshot(step, ""), aside, false)
		w.log("finished_work_restored", "step", step.ID, "files", firstOf(files, 20), "kept_in", aside)
		// A step without a check has none that could pass and be counted as a clash in its turn. "out.txt must say no", said with rework about a
		// task whose check wants ok: the model wrote no, it was taken back here, and the report said "the model made nothing for it".
		if step.Check == "" {
			step.Clashes++
		}
	}
	best := w.snapshot(step, "-best")
	if step.Check == "" || !exists(best) {
		return
	}
	w.check(step)
	if farther(step.Best, step.Score) { // the next attempt starts from the best there was, not from the last
		aside := w.setAside(step, "-worse")
		files := w.backTo(best, aside, true)
		w.log("back_to_best", "step", step.ID, "files", firstOf(files, 20), "score", step.Best, "was", step.Score, "kept_in", aside)
		w.check(step)
	}
}

// tries counts turns and drawn versions; attempts too, for a worker that never gets to the end of a turn.
func tries(step *task.Step) float64 {
	return max(float64(step.Turns)+step.Draws, float64(step.Attempts))
}

// spent: with an answer a step ends after `effort` tries. Without any it gets three times as long, and then ends too: nothing goes on
// for ever.
func (w *Worker) spent(step *task.Step) bool {
	limit := w.cfg.Effort
	noAnswer := !w.produced(step)
	if limit > 0 && noAnswer {
		limit *= 3
	}
	from := step.Before
	if step.Farthest > from && !ruleOff("progress-earns") { // it got farther: from there on it has its tries again, at most three times as many in all
		from = min(step.Farthest, step.Before+2*float64(limit))
	}
	if noAnswer && limit > 0 && tries(step)-step.Before >= float64(limit) {
		return true // progress cannot extend the no-answer allowance
	}
	return limit > 0 && tries(step)-from >= float64(limit)
}

// produced: is there an answer at all? The files the step asks for exist, and something is different from when it began.
func (w *Worker) produced(step *task.Step) bool {
	if step.Folder != "" && !w.exists(step.Folder) {
		return false
	}
	return len(w.missing(step)) == 0 && w.space.Fingerprint() != step.Began
}

func (w *Worker) close(status string) string {
	w.state.Status = status
	w.state.End(w.cfg.Over(0))
	w.log("end", "status", status)
	w.save()
	return status
}

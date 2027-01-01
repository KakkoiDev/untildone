package worker

import (
	"io/fs"
	"path/filepath"

	"os"
	"slices"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/actions"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rules of the loop together: each of these was right alone and wrong with another one.

// began is an attempt on a step, as after its check has failed.
func began(w *Worker, step *task.Step) *attempt {
	w.check(step)
	w.prepare(step)
	return &attempt{Worker: w, step: step, way: "named", now: w.space.Fingerprint(), talk: newConversation("s", func([]string, int) string { return "b" }, w.cfg.Ctx, w.cfg.ReplyTokens),
		seenStates: map[string]bool{}, seenChecks: map[string]bool{}, results: map[string]result{}, denied: map[string]bool{}, mended: map[string]bool{}}
}

// writes is one turn of it that writes a file, without a model. It returns why the attempt is over, and what the model is told.
func (a *attempt) writes(name, content string) (over, told string) {
	a.turn++
	over = a.act(&call{Action: actions.New("write_file", "", "path", name, "content", content), said: []string{"{}"}, row: py.NewObject()})
	said := a.talk.messages()
	return over, said[len(said)-1].Content
}

func loop(t *testing.T, steps ...task.Item) *Worker {
	w, _ := idle(t, steps, func(_ int, q *asked) answer { return okTo(q) })
	return w
}

// TestTheScratchFileIsNotTheNextFile: a program was written again as it was, and the next file is asked for. With one program that was
// debug.py, the file for trying out: a 40B model that was to repair mentions.py had to write debug.py in every second turn.
func TestTheScratchFileIsNotTheNextFile(t *testing.T) {
	w := loop(t, task.Item{Text: "Repair the program", Check: "false"})
	putFiles(t, w, map[string]string{"a.py": "a = 1\n", "b.py": "b = 1\n"})
	step := w.state.Steps[0]
	step.Suspected = true
	a := began(w, step)
	for _, one := range []struct {
		programs []string
		same     string
		want     []string
	}{{[]string{"a.py"}, "a.py", []string{"a.py", "debug.py"}}, {[]string{"a.py", "b.py"}, "a.py", []string{"b.py", "debug.py"}}, {[]string{"a.py", "b.py"}, "debug.py", []string{"a.py", "b.py"}}} {
		step.Creates, a.same = one.programs, one.same
		if got := a.mayWrite(); !slices.Equal(got, one.want) {
			t.Errorf("%q, and %s was written again: %q", one.programs, one.same, got)
		}
	}
}

// TestAPassThatWasNotTakenIsForgotten: the check of the step passed, and the turn was not taken because it broke another step. That pass
// was kept for later, and the next turn, whose check failed, was called done with it.
func TestAPassThatWasNotTakenIsForgotten(t *testing.T) {
	w := loop(t, task.Item{Text: "one", Check: "grep -q one x.txt"}, task.Item{Text: "two", Check: "grep two x.txt"})
	putFiles(t, w, map[string]string{"x.txt": "one\n"})
	w.state.Steps[0].Status = "done"
	a := began(w, w.state.Steps[1])
	if over, _ := a.writes("x.txt", "two\n"); over != "" {
		t.Fatalf("it broke step 1, and the step is over as %q", over)
	}
	if over, _ := a.writes("x.txt", "one three\n"); over != "" {
		t.Errorf("the check fails, and the step is over as %q", over)
	}
}

// TestAStepThatPassesAndBreaksAnotherIsToldSo, and not that its own check fails, with "exit 0" below it. A 40B model called that
// confusing, and spent its turns on finding out which of the two is true.
func TestAStepThatPassesAndBreaksAnotherIsToldSo(t *testing.T) {
	w := loop(t, task.Item{Text: "one", Check: "grep -q one x.txt"}, task.Item{Text: "two", Check: "test -e x.txt && grep two x.txt"})
	putFiles(t, w, map[string]string{"x.txt": "one\n"})
	w.state.Steps[0].Status = "done"
	_, told := began(w, w.state.Steps[1]).writes("x.txt", "two\n")
	if strings.Contains(told, "CHECK STILL FAILS") || strings.Contains(told, "WORSE") || !strings.Contains(told, "BROKE finished work") {
		t.Errorf("%s", told)
	}
}

// TestWhatAnotherStepMadeStays: two steps take turns. What the second one finished in between was not there when the first one began, nor
// in its best version: it was taken away as something new, at the end of an attempt and when the first step began again.
func TestWhatAnotherStepMadeStays(t *testing.T) {
	for how, cleaned := range map[string]int{"back to the best": 30, "a clean start": 0} {
		w := loop(t, task.Item{Text: "Write a.txt", Check: "grep -q 1 a.txt && grep -q 2 a.txt && grep -q 3 a.txt"}, task.Item{Text: "Write b.txt", Check: "grep -q b b.txt"})
		first, second := w.state.Steps[0], w.state.Steps[1]
		began(w, first).writes("a.txt", "1 2\n")
		first.Turns, first.Cleaned = 30, cleaned

		began(w, second)
		putFiles(t, w, map[string]string{"b.txt": "b\n"})
		w.check(second)
		w.finish(second, "check")

		a := began(w, first)
		if !w.exists("b.txt") {
			t.Errorf("%s: b.txt is gone when the first step goes on", how)
			continue
		}
		a.writes("a.txt", "nothing\n")
		w.repair(first)
		if !w.exists("b.txt") || second.Status != "done" {
			t.Errorf("%s: b.txt is gone after the attempt", how)
		}
	}
}

// TestAnotherCheckHasABestOfItsOwn: how far a check came says nothing about the one that takes its place.
func TestAnotherCheckHasABestOfItsOwn(t *testing.T) {
	w := loop(t, task.Item{Text: "Write a.txt", Check: "grep -q 1 a.txt && grep -q 2 a.txt && grep -q 3 a.txt"})
	step := w.state.Steps[0]
	began(w, step).writes("a.txt", "1 2\n")
	w.settleCheck(step, "grep -q x a.txt && grep -q y a.txt", "model")
	began(w, step).writes("a.txt", "x\n") // farther with the new check, and not as far as the old one had come
	w.repair(step)
	if text := whatIsIn(w, "a.txt"); text != "x\n" {
		t.Errorf("a.txt is %q: the version for the old check came back", text)
	}
}

// TestOnlyAFileIsMissing: the check passes, and one of the files that the step asks for is not there yet. That is farther than any
// version whose check fails, and not the worst of all.
func TestOnlyAFileIsMissing(t *testing.T) {
	w := loop(t, task.Item{Text: "Write a.txt and b.txt", Check: "grep -q 1 a.txt && grep -q 2 a.txt"})
	step := w.state.Steps[0]
	a := began(w, step)
	a.writes("a.txt", "1\n")
	if _, told := a.writes("a.txt", "1 2\n"); strings.Contains(told, "WORSE") || !strings.Contains(told, "Required file missing: b.txt") {
		t.Errorf("%s", told)
	}
	w.repair(step)
	if text := whatIsIn(w, "a.txt"); text != "1 2\n" {
		t.Errorf("the right a.txt was taken away for %q", text)
	}
}

// TestAnAttemptThatBrokeAnotherStepIsRememberedSo: the next attempt read "this change was not enough: ...; the check then said: exit 0".
func TestAnAttemptThatBrokeAnotherStepIsRememberedSo(t *testing.T) {
	w := loop(t, task.Item{Text: "one", Check: "grep -q one x.txt"}, task.Item{Text: "two", Check: "test -e x.txt && grep two x.txt"})
	putFiles(t, w, map[string]string{"x.txt": "one\n"})
	w.state.Steps[0].Status = "done"
	step := w.state.Steps[1]
	a := began(w, step)
	a.writes("x.txt", "two\n")
	a.turn++ // as from the page of the file, not as a tool call
	a.act(&call{Action: actions.New("write_file", "", "path", "x.txt", "content", "two\n"), said: make([]string, 3), row: py.NewObject()})
	said := a.talk.messages()
	if told := said[len(said)-1].Content; strings.Contains(told, "does not pass") || !strings.Contains(told, "it breaks finished work") || !strings.Contains(told, "PASSES now") {
		t.Errorf("the same once more: %s", told)
	}
	w.learnFrom(step, "it kept repeating the same actions")
	if row := step.Tried[len(step.Tried)-1]; strings.Contains(row, "exit 0") || !strings.Contains(row, "the check of step 1 (one) did not any more") {
		t.Error(row)
	}
	a.writes("x.txt", "three\n")
	w.learnFrom(step, "it kept repeating the same actions")
	if row := step.Tried[len(step.Tried)-1]; !strings.Contains(row, "the check then said: ") {
		t.Error(row)
	}
}

// TestAnOrderNotToChangeAFileIsNoOrderToWriteIt: "Do not change go.out" had the words of an order, so the answer was not protected.
func TestAnOrderNotToChangeAFileIsNoOrderToWriteIt(t *testing.T) {
	for said, want := range map[string]bool{
		"Write go.py. Do not change go.out.": false, "Write go.py. Don't edit or change go.out": false, "Write go.py and never write to it or change `go.out`.": false,
		"You must not change go.py or go.out": false, "Write go.py. Change go.out": true, "Do not change go.py. Write go.out.": true, "Do not write go.py, change go.out": true,
		"Do not change go.out before the end. Then update go.out.": true} {
		w := loop(t, task.Item{Text: "x", Check: "false"})
		w.state.Goal = said
		if got := w.toWrite("go.out"); got != want {
			t.Errorf("%s: %v", said, got)
		}
	}
}

// TestWhatThePersonSaysAboutAProtectedFileCounts: the test of a mistake is protected in the next run too. "Change test_a.py" was said to a step
// that is open, and the model could not do it.
func TestWhatThePersonSaysAboutAProtectedFileCounts(t *testing.T) {
	w := loop(t, task.Item{Text: "Repair a.py", Check: "python3 -m pytest test_a.py"})
	if w.toWrite("test_a.py") {
		t.Fatal("nobody ordered it")
	}
	TakeUp(w.state.Steps[0], "The test is wrong. Change test_a.py: it must expect 5.", "")
	if !w.toWrite("test_a.py") {
		t.Error("the person ordered it")
	}
}

// TestAnUnsteadyStepIsLookedAtAgainWhenSomethingChanged: a person can have repaired it, or knows a better check.
func TestAnUnsteadyStepIsLookedAtAgainWhenSomethingChanged(t *testing.T) {
	w := loop(t, task.Item{Text: "Write a.py", Check: "grep -q 1 a.py"})
	putFiles(t, w, map[string]string{"a.py": "1\n"})
	step := w.state.Steps[0]
	for _, seen := range []string{"", w.programsNow(), w.space.Fingerprint()} {
		if step.Unsteady, step.WrongWith = true, seen; !w.unsteady(step) {
			t.Errorf("nothing was changed since %q", seen)
		}
	}
	putFiles(t, w, map[string]string{"a.py": "1 2\n"})
	if w.unsteady(step) {
		t.Error("the file is another one")
	}
	step.Unsteady, step.WrongWith = true, w.programsNow()
	if TakeUp(step, "", "grep -q 2 a.py"); w.unsteady(step) {
		t.Error("the check is another one")
	}
}

// TestALookIsNoWorkOnAnUnsteadyProgram: the last look found the program wrong in one run of several. The model looks at what it prints, the
// check passes by chance after that turn, and the step was done with the program as it was. After three such looks it was given up.
func TestALookIsNoWorkOnAnUnsteadyProgram(t *testing.T) {
	w := loop(t, task.Item{Text: "Write a.txt", Check: "grep -q 1 a.txt"})
	putFiles(t, w, map[string]string{"a.txt": "1\n"})
	step := w.state.Steps[0]
	step.Status, step.Unsteady = "todo", true
	a := began(w, step)
	if over := a.act(&call{Action: actions.New("run", "", "command", "cat a.txt"), said: []string{"{}"}, row: py.NewObject()}); over != "" {
		t.Errorf("nothing was changed, and the step is over as %q", over)
	}
	if over, _ := a.writes("a.txt", "1 2\n"); over != "done" {
		t.Errorf("it was changed and passes, and the step is over as %q", over)
	}
}

// TestAnotherCheckIsNotComparedWithTheRoundBefore: a step got another check in its last round. How far the old one had come was still what
// the new one had to beat, so the step got no more rounds, and the report said that more of the same will not help.
func TestAnotherCheckIsNotComparedWithTheRoundBefore(t *testing.T) {
	w := loop(t, task.Item{Text: "Write a.txt", Check: "grep -q 1 a.txt"})
	w.cfg.Rework = 5
	step := w.state.Steps[0]
	step.Reached, step.Rounds = []int{9, 0, 0}, 1
	w.settleCheck(step, "grep -q x a.txt && grep -q y a.txt", "model")
	step.Best, step.Status = []int{3, 0, 0}, "settled"
	if !w.rework() {
		t.Error("the step with another check is not taken up again")
	}
}

// TestTheBestVersionIsKeptAsideWhenAReworkBeginsFromTheFiles: a run was stopped in the middle of an attempt, whose files were worse than the
// best version. A rework begins from the files as they are, and the best version of hours was deleted.
func TestTheBestVersionIsKeptAsideWhenAReworkBeginsFromTheFiles(t *testing.T) {
	w := loop(t, task.Item{Text: "Write a.txt", Check: "grep -q 1 a.txt && grep -q 2 a.txt && grep -q 3 a.txt"})
	step := w.state.Steps[0]
	began(w, step).writes("a.txt", "1 2\n")
	putFiles(t, w, map[string]string{"a.txt": "draft\n"})
	TakeUp(step, "", "")
	AsItIs(step)
	began(w, step)
	found := false
	must(filepath.WalkDir(filepath.Join(w.store.Dir, "set-aside"), func(path string, d fs.DirEntry, err error) error {
		text, _ := readStrict(path)
		found = found || text == "1 2\n"
		return nil
	}))
	if text := whatIsIn(w, "a.txt"); text != "draft\n" || !found {
		t.Errorf("a.txt is %q; the best version is kept: %v", text, found)
	}
}

// TestTheBestVersionIsKnownAfterAKill: the worker died after a turn that got farther, before that version was copied or in the middle of it. The
// next worker went on from the files, did not know that they were the best, and could not go back to them when the next turn spoiled them.
func TestTheBestVersionIsKnownAfterAKill(t *testing.T) {
	for how, spoil := range map[string]func(*Worker, *task.Step, []int){
		"before the copy": func(w *Worker, step *task.Step, was []int) {
			step.Best, step.Record = was, was
			must(os.RemoveAll(w.snapshot(step, "-best")))
		},
		"in the middle of the copy": func(w *Worker, step *task.Step, was []int) {
			step.Best, step.Record = was, was
			must(os.RemoveAll(w.snapshot(step, "-best") + "/list.json"))
		},
		"before the state": func(_ *Worker, step *task.Step, was []int) { step.Best, step.Record = was, was },
	} {
		w := loop(t, task.Item{Text: "Write a.txt", Check: "grep -q 1 a.txt && grep -q 2 a.txt && grep -q 3 a.txt"})
		step := w.state.Steps[0]
		a := began(w, step)
		was := slices.Clone(step.Best)
		a.writes("a.txt", "1 2\n")
		spoil(w, step, was)
		step.Status = "active"

		began(w, step).writes("a.txt", "nothing\n")
		w.repair(step)
		if text := whatIsIn(w, "a.txt"); text != "1 2\n" {
			t.Errorf("killed %s: a.txt is %q at the end of the attempt", how, text)
		}
	}
}

// TestTheCopiesOfAStepGoAfterItsEndIsSaved: they were deleted first. A worker that died in between left a step that goes on, and what it broke then
// could not be put back.
func TestTheCopiesOfAStepGoAfterItsEndIsSaved(t *testing.T) {
	for how, end := range map[string]func(*Worker, *task.Step){
		"done":     func(w *Worker, step *task.Step) { w.finish(step, "check") },
		"given up": func(w *Worker, step *task.Step) { w.settle(step, "enough") },
	} {
		w := loop(t, task.Item{Text: "Write a.txt", Check: "grep -q 1 a.txt && grep -q 2 a.txt && grep -q 3 a.txt"})
		step, path := w.state.Steps[0], w.store.Path
		began(w, step).writes("a.txt", "1 2\n")
		copies := []string{w.snapshot(step, ""), w.snapshot(step, "-best")}
		w.store.Path = "\x00/state.json" // no system takes this name. "/dev/null/state.json" did: as root, /dev/null got another name and became a folder
		func() {
			defer func() { _ = recover() }() // it dies here
			end(w, step)
		}()
		if !exists(copies[0]) || !exists(copies[1]) {
			t.Errorf("%s: the copies are gone, and the state does not know that the step has ended", how)
		}
		w.store.Path = path
		if end(w, step); exists(copies[0]) || exists(copies[1]) {
			t.Errorf("%s: the copies stay", how)
		}
	}
}

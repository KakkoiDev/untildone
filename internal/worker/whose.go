package worker

import (
	"slices"

	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// What the report says of a check beside its step, for who writes the report without a worker. Nothing here decides a verdict.
//
// `check_from` knows one thing: who put the command together. The comparison with n.out of the person, the strongest proof there is, stood in
// the report as "(the model wrote this check)", while the verdict counted it as the person's (own-proof).

// OfPerson says what of the person a check rests on that the person did not write: the files of theirs that it compares a result with, and
// whether it runs tests of theirs. The answer of a case that the model thought up is nobody's example.
func OfPerson(store *task.Store, space *workspace.Space, step *task.Step) (files []string, tests bool) {
	if step.Check == "" || step.CheckFrom != "model" || OfCases(step) {
		return nil, false
	}
	w := &Worker{store: store, space: space, state: store.State}
	made := w.madeHere()
	for _, c := range comparedIn(step) {
		if name := fileOf(c.answer); w.isOfPerson(name) && !made(name) && !slices.Contains(files, name) {
			files = append(files, name)
		}
	}
	return files, len(files) == 0 && w.runsTestsOfPerson(step)
}

// NotVaried: all is done, a command checks a program, and no check compares what a program prints with an example. Then the look at the finished
// program had nothing to run again and to vary (finalLook), and no rule of the task was tried (provenRun): the check ran, and that was all. The
// report ended in the same "Nothing else was tried" as that of a program that was run six times, varied and asked about its rules.
func NotVaried(state *task.State) bool {
	program := false
	for _, s := range state.Steps {
		if s.Status != "done" || s.Check == "" || s.CheckFrom != "user" && s.CheckFrom != "model" {
			continue
		}
		if len(comparedIn(s)) > 0 {
			return false
		}
		program = program || !Unproven(s) && slices.ContainsFunc(slices.Concat(s.Creates, s.Touched), isProgramName)
	}
	return state.Status == "done" && program
}

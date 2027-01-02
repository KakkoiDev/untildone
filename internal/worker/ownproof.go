package worker

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule own-proof, a decision of the owner (2027-01-01): work that only the tests of the model itself prove is UNPROVEN. Who has understood the
// task wrongly writes the program and its test from the same wrong idea, and both agree.
//
// One proof of the person is enough for the whole work: their check, their example that a check compares with, or their tests. The parts that only
// the model tested are named in the report.

var anyTests = py.Compile(`\b(?:unittest|pytest|blood test)\b`)

// onlyOwnTests: something was tested, and nothing of the person had a part in it.
func (w *Worker) onlyOwnTests() bool {
	if ruleOff("own-proof") {
		return false
	}
	tested := false
	for _, s := range w.state.Steps {
		if s.Status != "done" || s.Check == "" || s.CheckFrom != "user" && s.CheckFrom != "model" {
			continue
		}
		if w.personProves(s) {
			return false
		}
		tested = true
	}
	return tested
}

// personProves: the check of this step is the person's, compares with their example, or runs their tests.
func (w *Worker) personProves(s *task.Step) bool {
	return s.OwnCheck || s.CheckFrom == "user" && !w.state.Drafted || w.comparesWithPerson(s) || w.runsTestsOfPerson(s)
}

// The rule own-step, a decision of the owner (2027-01-03): proof is a matter of each step. One proof of the person was enough for the whole
// work. A task had a check for out.txt and none for its program; the model wrote the average in place of the median, and a test that the
// average passes, and the run was a SUCCESS with "(the model wrote this check)" three lines below.
//
// A step of the task that made a program, and that only a check of the model proves, leaves the run UNPROVEN, unless a later step that
// the person proves runs that program: its check names it, or starts a program, a script or a test that uses it. As in provenElsewhere,
// an earlier step says nothing of what came after it. A step that made no program is as it was, and so is one that came with the work: the
// words of a rework with the test that was written from them, and the cases that the model thought up.
func (w *Worker) onlyOwnSteps() (ids []int) {
	if ruleOff("own-step") || ruleOff("own-proof") {
		return nil
	}
	reached := map[*task.Step]map[string]bool{}
	for _, s := range w.state.Steps {
		if s.Status != "done" || s.Check == "" || s.Added || s.NoWork != "" || s.CheckFrom != "user" && s.CheckFrom != "model" || Unproven(s) || w.personProves(s) {
			continue
		}
		proven := func(program string) bool {
			return slices.ContainsFunc(w.state.Steps, func(later *task.Step) bool {
				if !testsLater(s, later) || !w.personProves(later) {
					return false
				}
				if _, known := reached[later]; !known {
					reached[later] = w.reachedBy(later)
				}
				return w.exercises(later, reached[later], program)
			})
		}
		// Each program that the step names has to be run. Where it names none, one of those that it wrote: the others may be its own trials.
		named, written := w.programsMade(s)
		if len(named) > 0 && !allOf(named, proven) || len(named) == 0 && len(written) > 0 && !slices.ContainsFunc(written, proven) {
			ids = append(ids, s.ID)
		}
	}
	return ids
}

func allOf(names []string, good func(string) bool) bool {
	return !slices.ContainsFunc(names, func(name string) bool { return !good(name) })
}

// programsMade are the programs that a finished step made or changed, and that are still there: those that it names or was to make (named), and when
// there are none, those that it wrote (written). A test is no program that a test has to prove.
func (w *Worker) programsMade(step *task.Step) (named, written []string) {
	isOne := func(name string) bool {
		return isSource(name) && !isTest(name) && !otherTest.MatchString(name) && w.exists(name) && !w.unwritable(name)
	}
	spoken := keepIf(step.Touched, func(name string) bool { return speaksIn(step.Text, name) })
	if named = keepIf(unique(slices.Concat(step.Made, step.Creates, spoken)), isOne); len(named) > 0 {
		return named, nil
	}
	return nil, keepIf(step.Touched, isOne)
}

var (
	checkJoins   = regexp.MustCompile(`&&|\|\|?|;|\n`)
	aLookAtFiles = regexp.MustCompile(`^(?:test|\[\[?|[ef]?grep|diff|cmp|cat|head|tail|wc|ls|stat|file|true|echo|sort|uniq|cut|tr)(?:\s|$)`)
)

// startsSomething: the check does more than look at files that are there.
func startsSomething(check string) bool {
	plain := quotedPart.ReplaceAllString(toNowhere.ReplaceAllString(check, ""), "_")
	return slices.ContainsFunc(checkJoins.Split(plain, -1), func(part string) bool {
		part = strings.Trim(part, " \t(){}!")
		return part != "" && !aLookAtFiles.MatchString(part)
	})
}

// reachedBy are the programs, scripts and tests that the check of a step starts, and what those use. nil when that cannot be said: a program
// loads files by names that it works out, and then all count as used, as in partsApart.
//
// A test that the model wrote is no witness of the person, unless the person themselves said to run it.
func (w *Worker) reachedBy(step *task.Step) map[string]bool {
	own, made := step.OwnCheck || step.CheckFrom == "user" && !w.state.Drafted, w.madeHere()
	isATest := func(name string) bool { return isTest(name) || otherTest.MatchString(name) }
	var sources, tests, next []string
	for _, path := range w.space.FilesN(300) {
		name := w.space.Rel(path)
		if !isSource(name) || isATest(name) && !own && made(name) {
			continue
		}
		sources = append(sources, name)
		if isATest(name) {
			tests = append(tests, name)
		}
		if usesProgram(name).Search(step.Check) != nil {
			next = append(next, name)
		}
	}
	if anyTests.Search(step.Check) != nil && !slices.ContainsFunc(next, isATest) { // `python3 -m pytest -q`: all of them
		next = append(next, tests...)
	}
	next = append(next, keepIf(w.testsOfLanguage(step.Check), func(name string) bool { return slices.Contains(sources, name) })...)
	reached := map[string]bool{}
	for len(next) > 0 {
		name := next[0]
		if next = next[1:]; reached[name] {
			continue
		}
		reached[name] = true
		if isProgramName(name) && !isBlood(name) {
			used := w.uses(name)
			if used == nil {
				return nil
			}
			for other := range used {
				reached[other] = true
			}
		}
		// `bash run.sh`, and run.sh says `python3 main.py`: a program of another kind is started by its whole name
		text, _ := readStrict(under(w.space.Root, name))
		for _, other := range sources {
			if !reached[other] && filepath.Ext(other) != filepath.Ext(name) && speaksIn(text, other) {
				next = append(next, other)
			}
		}
	}
	return reached
}

// exercises: the check of this later step runs the program. The files of a package of Blood see each other without a word, and a project in a
// language that is compiled is built by one command that names no file: there any check counts that starts something.
func (w *Worker) exercises(later *task.Step, reached map[string]bool, program string) bool {
	if usesProgram(program).Search(later.Check) != nil {
		return true
	}
	if isBlood(program) || !isProgramName(program) {
		return startsSomething(later.Check)
	}
	return reached == nil || reached[program]
}

func (w *Worker) comparesWithPerson(s *task.Step) bool {
	return slices.ContainsFunc(comparedIn(s), func(c compared) bool { return w.isOfPerson(fileOf(c.answer)) })
}

// runsTestsOfPerson: the check starts tests, and a file with tests was there before the work and is as it was.
func (w *Worker) runsTestsOfPerson(s *task.Step) bool {
	made := w.madeHere()
	named := keepIf(pathWord.FindAll(s.Check), func(name string) bool { return isTest(filepath.Clean(name)) && w.exists(name) })
	if len(named) == 0 && anyTests.Search(s.Check) != nil {
		for _, path := range w.space.Files() {
			if name := w.space.Rel(path); isTest(name) {
				named = append(named, name)
			}
		}
	}
	if !byPackage.MatchString(s.Check) || !made("package.json") {
		named = append(named, w.testsOfLanguage(s.Check)...)
	}
	return slices.ContainsFunc(named, func(name string) bool { return !made(strings.TrimPrefix(name, "./")) })
}

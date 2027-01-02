package worker

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/actions"
	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule fail-first. A person says what is wrong with a result that passed all its checks. Whatever the model proposes to look for
// is there already, so nothing would prove the repair, and it could only end as UNPROVEN. So the mistake is first caught in a test:
// one that runs, and fails, on the program as it is. Then nobody may change it, and the step is done when all tests pass.
//
// The same for a step that is finished and that nothing has tested (UNPROVEN), when a person asks for more work on it: a test is
// written for what the step says. The program may be right, so this test may pass at once.
//
// A test that does not compile or cannot find its function fails too, and shows nothing. Those are told apart by what is printed.

const failTries = 4

const mostTested = 6 // files of the program that the model sees when it writes the test of what a person says

var (
	bloodTests    = regexp.MustCompile(`failed=([0-9]+) skipped=[0-9]+ refused=([0-9]+)`)
	defines       = regexp.MustCompile(`(?m)^\s*(?:pub\s+)?(?:async\s+)?(?:fn|def|class)\s+(?:\w+\.)*(\w+)`)
	hasTest       = regexp.MustCompile(`(?m)^test "|^\s*def test|assert`)
	cannotRunTest = regexp.MustCompile(`SyntaxError|IndentationError|ImportError|ModuleNotFoundError|NameError|AttributeError|\berrors=[1-9]|(?m)^ERROR `)
)

// showsMistake: the tests ran, and one of them failed at what it asserts.
func showsMistake(name string, code int, output string) bool {
	if code == 0 {
		return false
	}
	if isBlood(name) {
		m := bloodTests.FindStringSubmatch(output)
		return m != nil && m[1] != "0" && m[2] == "0"
	}
	return strings.Contains(output, "AssertionError") && !cannotRunTest.MatchString(output)
}

// failFirst writes such a test and gives the check of the step, "" when there is no program to test or no test came that shows it.
func (w *Worker) failFirst(step *task.Step) string {
	if !step.Added && !step.Prove || ruleOff("fail-first") || onlyGone(step.Text) {
		return ""
	}
	program := ""
	names := w.spoken(step.Text)
	if !step.Prove { // a test of another program would prove nothing about what this step made
		names = append(names, w.programs()...)
	}
	// The rule test-of-all. A program of several files was shown by one of them, the first: of a shop whose amounts were wrong in money.py the
	// model saw only main.py, and a test of money.py was refused for calling no function of it.
	idle := w.nobodyUses(step)
	var shown []string
	for _, name := range names {
		if tested(name) && !slices.Contains(idle, name) && !isTest(name) && w.exists(name) && (isBlood(name) || strings.HasSuffix(name, ".py")) && !slices.Contains(shown, name) {
			shown = append(shown, name)
		}
	}
	if len(shown) == 0 {
		return ""
	}
	program = shown[0]
	if step.Prove || ruleOff("test-of-all") {
		shown = shown[:1]
	}
	shown = firstOf(shown, mostTested)
	name := w.newTest(step, program)
	check := runsTests(name)
	if name == "" || check == "" {
		return ""
	}
	limit := min(60, w.cfg.CheckTimeout)
	if isBlood(name) { // it runs all tests of the package: they have to be right before, or nothing is known about the new one
		if code, output := w.space.Prove(inPackage(name, "blood test"), limit, false); code != 0 && !(strings.Contains(output, "picked=0") && strings.Contains(output, "refused=0")) {
			return ""
		}
	}
	source, left := "", 6000 // of all files: the share of one that is short goes to the others
	about := fmt.Sprintf("TASK\n%s\n\n", clipHead(w.state.Goal, 2000))
	for n, file := range shown {
		text, _ := readStrict(under(w.space.Root, file))
		head := "THE PROGRAM"
		if n > 0 {
			head = "ANOTHER FILE OF THE PROGRAM"
		}
		part := clipHead(text, left/(len(shown)-n))
		about += fmt.Sprintf("%s %s\n%s\n\n", head, file, part)
		source, left = source+text+"\n", left-len(part)
	}
	calls := program
	if len(shown) > 1 {
		calls = "the program"
	}
	if shown := w.testExample(check); shown != "" {
		about += shown + "\n\n"
	}
	if step.Prove {
		about += fmt.Sprintf("WHAT IT HAS TO DO\n%s\n\nWrite %s with ONE test that shows whether it does that.", clipHead(step.Text, longestAsked), name)
	} else {
		about += fmt.Sprintf("THE PERSON LOOKED AT THE RESULT AND SAYS\n%s\n\nWrite %s with ONE test that shows this mistake. It must run, and FAIL with the program as it is now; "+
			"it passes when the mistake is repaired. Do not repair the program.", clipHead(step.Text, longestAsked), name)
	}
	about += fmt.Sprintf(" The test calls a function of %s with a small input and compares with the right result. The file holds the test only: nothing of the program is repeated in it.", calls)
	if first, _, _ := strings.Cut(source, "\n"); isBlood(name) && strings.HasPrefix(first, "namespace ") {
		about += " The first line is: " + py.Strip(first)
	}
	step.Trying = name
	w.save()
	defer func() { step.Trying = "" }() // saved with the check that the step gets now
	file, last := under(w.space.Root, name), ""
	for n := range failTries {
		if w.cfg.Over(0) {
			break
		}
		reply, err := w.ask(request{messages: []llm.Message{{Role: "system", Content: writer}, {Role: "user", Content: about + last + oneBlock}},
			temperature: 0.3 + 0.2*float64(n), seed: w.seed(step.ID, step.Turns, "ff", n), quiet: true})
		if err != nil {
			break
		}
		text, partial := actions.Body(reply.Text, cutBy(reply) != "", "")
		if text = actions.Unescaped(name, text); partial || py.Strip(text) == "" {
			continue
		}
		why := missesPoint(source, text)
		if why == noCall && !ruleOff("starting-test") && starts(text, shown) { // what is wrong can be in no function: the lines below them
			why = ""
		}
		for _, name := range idle {
			if why == "" && usesProgram(name).Search(text) != nil {
				why = fmt.Sprintf("It tests %s, and the program does not use that file: what is in it changes nothing in what the person sees. Test %s.", name, strings.Join(shown, " or "))
			}
		}
		code, output, good := 1, "", false
		if why == "" {
			write(file, strings.TrimRight(text, "\n")+"\n")
			code, output = w.space.Prove(check, limit, false)
			good = showsMistake(name, code, output) || step.Prove && code == 0
		}
		w.log("failing_test", "step", step.ID, "path", name, "shows", good, "says", py.Tail(cmp.Or(why, output), 600))
		if good {
			if w.store != nil && exists(filepath.Join(w.store.Dir, "protected", "list.json")) {
				w.protectAlso([]string{name})
			}
			return check
		}
		if why == "" {
			why = "It could not run:"
		}
		if code == 0 {
			why = "It PASSES already, so it does not show the mistake. Take another input."
		}
		last = fmt.Sprintf("\n\nYOUR LAST VERSION\n%s\n\n%s\n%s\n\n", clipHead(text, 2000), why, clip(output, 1500))
	}
	os.Remove(file)
	return ""
}

var startedPython = regexp.MustCompile(`\bpython3? +(?:-[uBEsSO]+ +)*(?:\./)?([\w./-]+\.py)\b`)

// nobodyUses are the programs that what the person starts does not use, nor anything that it uses. The rule test-what-runs: a site builder had
// its own copy of a function in site.py, and the part marks.py that was made for it lay unused beside it. The person said which line came out
// wrong, the test called the function in marks.py, that was repaired, the test passed: SUCCESS, and the line came out wrong as before. What the
// person names is no such file. None when it cannot be said what is started, or what it uses.
func (w *Worker) nobodyUses(step *task.Step) (idle []string) {
	if step.Prove || ruleOff("test-what-runs") {
		return nil
	}
	programs := keepIf(w.programs(), func(name string) bool { return strings.HasSuffix(name, ".py") && !isTest(name) })
	started := map[string]bool{}
	note := func(text string) {
		for _, m := range startedPython.FindAllStringSubmatch(text, -1) {
			started[filepath.Clean(m[1])] = true
		}
	}
	note(step.Text)
	for _, s := range w.state.Steps {
		note(s.Check)
	}
	for _, path := range w.space.FilesN(300) { // also by a script: `bash post.sh | diff - post.out`
		if filepath.Ext(path) == ".sh" {
			text, _ := readStrict(path)
			note(text)
		}
	}
	used := map[string]bool{}
	for _, name := range programs {
		if !started[name] && !w.startedBy(name) {
			continue
		}
		uses := w.uses(name)
		if uses == nil {
			return nil
		}
		for other := range uses {
			used[other] = true
		}
	}
	if len(used) == 0 {
		return nil
	}
	said := w.spoken(step.Text)
	return keepIf(programs, func(name string) bool { return !used[name] && !slices.Contains(said, name) })
}

// missesPoint says why a test cannot show anything, before it is run: a 40B model gave the whole program again when it was asked for its
// test, and `assert true` passes with any program.
func missesPoint(program, test string) string {
	if !hasTest.MatchString(test) {
		return "There is no test in it. Write only the test, not the program."
	}
	functions := defines.FindAllStringSubmatch(program, -1)
	if len(functions) == 0 {
		return ""
	}
	for _, f := range functions {
		if regexp.MustCompile(`\b` + f[1] + `\b`).MatchString(test) {
			return ""
		}
	}
	return noCall
}

const noCall = "It calls no function of the program, so it says nothing about it."

var runsOther = regexp.MustCompile(`\b(?:subprocess|runpy)\.\w+\s*\(|\bos\.(?:system|popen)\s*\(`)

// starts: the test runs one of these files as a program, as a person does.
func starts(test string, files []string) bool {
	return runsOther.MatchString(test) && slices.ContainsFunc(files, func(file string) bool {
		name := filepath.Base(file)
		return regexp.MustCompile(`\b` + regexp.QuoteMeta(name) + `\b`).MatchString(test)
	})
}

// shownMistake: the check of the step is a test that was written for it here, and that was seen to run. It is not given up as an idea of
// the model that may be impossible: a right test was, after ten tries, and the four minutes that were left went into nothing.
func (w *Worker) shownMistake(step *task.Step) bool {
	return !ruleOff("fail-first") && testOfWords.MatchString(step.Check)
}

var testOfWords = regexp.MustCompile(`\b(?:test_rework_\d+(?:_\d+)?\.py|rework_\d+(?:_\d+)?_tests\.blood)\b`)

// newTest is the name of the file, "" when a test of this step was given up: another is not made.
//
// A file of that name can be there already: of the person, or of a step of an earlier task, or from before the steps of TASK.md were changed,
// when this number was another step's. It was written over, and deleted when no test came. So the next free name is taken; only what a stopped
// run began to write for this step is written again.
func (w *Worker) newTest(step *task.Step, program string) string {
	form := "test_rework_%d%s.py"
	if isBlood(program) {
		form = "rework_%d%s_tests.blood"
	}
	for n, again := 1, ""; ; n++ {
		if n > 1 {
			again = fmt.Sprintf("_%d", n)
		}
		name := filepath.Join(filepath.Dir(program), fmt.Sprintf(form, step.ID, again))
		if slices.Contains(step.RejectedChecks, runsTests(name)) {
			return ""
		}
		if _, err := os.Lstat(under(w.space.Root, name)); err != nil || name == step.Trying && !w.space.IsProtected(name) {
			return name
		}
	}
}

func (w *Worker) programs() (names []string) {
	for _, path := range w.space.FilesN(100) {
		if name := w.space.Rel(path); isProgramName(name) {
			names = append(names, name)
		}
	}
	return names
}

package worker

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule shown-pair: "page.md and page.html are an example" is a fact about two files of the person, and the task often says in the
// command which of them goes in. A 40B model, asked which of the two the program reads, said "neither" 10 times of 10 for a task with
// `blood run md2html.blood -- FILE.md` in it. So nothing was compared with the example; page.md became a step, "Write page.md", and was
// written over in two runs of three; and a page with two mistakes was a success.

var (
	callsExample = regexp.MustCompile(`(?i)\b(?:examples?|samples?|shows?|exemples?|exemplos?|ejemplos?|esempi[oi]?|beispiele?|voorbeeld(?:en)?)\b|例|見本|サンプル|示例|样例|예시|예제|пример`)
	inBackticks  = regexp.MustCompile("`([^`\n]+)`")
)

// calledExample: a sentence of the task names both files and says that they show something, and none orders one of them.
func (w *Worker) calledExample(a, b string) bool {
	if ruleOff("shown-pair") || w.ordered(a) || w.ordered(b) {
		return false
	}
	return slices.ContainsFunc(split(sentenceEnd, w.state.Goal), func(sentence string) bool {
		return strings.Contains(sentence, filepath.Base(a)) && strings.Contains(sentence, filepath.Base(b)) && callsExample.MatchString(sentence)
	})
}

// givenTo: the task shows a command that starts a program with a file of the kind of input, and none with one of the kind of answer.
func (w *Worker) givenTo(input, answer string) bool {
	if !w.calledExample(input, answer) {
		return false
	}
	found := false
	for _, m := range inBackticks.FindAllStringSubmatch(w.state.Goal, -1) {
		words := strings.Fields(m[1])
		if !slices.ContainsFunc(words, isProgramName) {
			continue
		}
		for _, word := range words {
			switch filepath.Ext(strings.Trim(word, `<>[]"'`)) {
			case filepath.Ext(answer):
				return false
			case filepath.Ext(input):
				found = true
			}
		}
	}
	return found
}

// keepExamples protects the files that the task calls an example, also when no check compares with them.
func (w *Worker) keepExamples(found []example) {
	for _, e := range found {
		if w.calledExample(e.input, e.answer) {
			w.keep([]string{e.input, e.answer})
		}
	}
}

// notSeen takes out what the person has looked at (the rule yes-seen). Their yes is for the program that they saw: when it has changed since, by a
// repair or by hand, nobody has seen what it prints now.
func (w *Worker) notSeen(names []string) []string {
	if len(w.state.YesTo) > 0 && w.state.YesOf != w.programsNow() {
		w.yesOver()
	}
	return slices.DeleteFunc(names, func(name string) bool { return slices.Contains(w.state.YesTo, name) })
}

func (w *Worker) yesOver() {
	w.log("yes_over", "to", w.state.YesTo)
	w.state.YesTo, w.state.YesOf, w.state.YesSaw = nil, "", ""
}

// notCompared are the examples of the person that no passing check compared.
func (w *Worker) notCompared() (missing []string) {
	var checked []compared
	var own []string // checks of the person
	var all []string // every check that passed
	for _, s := range w.state.Steps {
		if s.Status == "done" {
			all = append(all, s.Check)
			for _, run := range bashRun.FindAllString(s.Check, -1) { // `bash all.sh` may go over the folder
				all = append(all, w.scriptOf(run))
			}
			checked = append(checked, comparisons(s.Check)...)
			if s.CheckFrom == "user" {
				own = append(own, s.Check)
			}
		}
	}
	matches := func(input, answer string) bool {
		if slices.ContainsFunc(own, func(check string) bool { return ownComparison(check, input, answer) }) {
			return true
		}
		return slices.ContainsFunc(checked, func(c compared) bool {
			if fileOf(c.answer) != answer {
				return false
			}
			words, err := py.ShlexSplit(c.command)
			if err != nil {
				return false
			}
			return slices.ContainsFunc(words, func(word string) bool {
				return strings.TrimPrefix(word, "file://$PWD/") == input
			})
		})
	}
	looked := func(e example) bool { return matches(e.input, e.answer) || e.either && matches(e.answer, e.input) }
	pairs := w.allPairs()
	seen := map[string]bool{} // the kinds of examples of a folder that a check compares one of (the rule every-example)
	for _, e := range pairs {
		if !ruleOff("every-example") && filepath.Dir(e.input) != "." && looked(e) && !goesOver(all, filepath.Dir(e.input)) {
			seen[e.kind()] = true
		}
	}
	for _, e := range pairs { // every pair, also those beyond the three that go into a check
		if !w.calledExample(e.input, e.answer) && (!seen[e.kind()] || w.ordered(e.input) || w.ordered(e.answer)) || looked(e) {
			continue
		}
		missing = append(missing, e.input, e.answer)
	}
	return append(missing, w.leftBeside(missing)...)
}

var bashRun = regexp.MustCompile(`\bbash [\w./-]+`)

// goesOver: a check goes over the files of the folder by itself (`for f in examples/*.mini`), so which of them it compares is not to be read from it.
func goesOver(checks []string, folder string) bool {
	over := regexp.MustCompile(`(?:^|[\s"'=(/])` + py.Literal(folder) + `/[^\s"';|&]*[$*?{\[]`)
	return slices.ContainsFunc(checks, over.MatchString)
}

// leftBeside is the rule left-example: a folder has what must be printed for several commands, the task names the files in it, and the check that
// was made compares some of them. A program that was wrong in another one was a SUCCESS, and nothing said that nobody had looked at that file. Only
// what the task names counts. A check that goes over the files of the folder by itself looks at all of them.
func (w *Worker) leftBeside(known []string) (missing []string) {
	if ruleOff("left-example") {
		return nil
	}
	checks, folders, made, answers, commands := "", []string{}, map[string]bool{}, map[string]bool{}, ""
	for _, s := range w.state.Steps {
		for _, name := range slices.Concat(s.Creates, s.Touched) {
			made[name] = true
		}
		if s.Status != "done" {
			continue
		}
		checks += s.Check + "\n"
		for _, c := range comparedIn(s) {
			commands += c.command + "\n" + w.scriptOf(c.command) + "\n"
			if name := fileOf(c.answer); w.exists(name) && filepath.Dir(name) != "." {
				answers[filepath.Dir(name)+filepath.Ext(name)] = true
				if !slices.Contains(folders, filepath.Dir(name)) {
					folders = append(folders, filepath.Dir(name))
				}
			}
		}
	}
	checks += commands
	for _, folder := range folders {
		if strings.Contains(commands, folder+"/") { // what goes in is there as well: another file may be read without being named
			continue
		}
		if regexp.MustCompile(`(?:^|[\s"'=(/])` + py.Literal(folder) + `(?:/?(?:[\s"');|&]|$)|/\S*[$*?{\[])`).MatchString(checks) {
			continue
		}
		inside, _ := os.ReadDir(under(w.space.Root, folder))
		for _, f := range inside {
			name := filepath.Join(folder, f.Name())
			named := regexp.MustCompile(`(?:^|[^\w.-])` + py.Literal(f.Name()) + `(?:[^\w.-]|[.-]?(?:\W|$))`)
			if f.Type().IsRegular() && answers[folder+filepath.Ext(name)] && !made[name] && !isProgramName(name) && named.MatchString(w.state.Goal) && !named.MatchString(checks) && !slices.Contains(known, name) && !w.ordered(name) {
				missing = append(missing, name)
			}
		}
	}
	return missing
}

// StillToCompare is the rule proof-stays. The report named examples that nothing was compared with, the person gave a check for them, and it took the place
// of the one that compared the others: the next report named those, and a right program was UNPROVEN for ever. When the finished step compares with
// files that the new check does not name, the new one is a step of its own, which says these words. "": it takes the place of the old one, as ever.
// So it is when the new check names none of the missing examples: `bash all.sh` looks at all of them by itself, and with the old check beside it they were
// still said to be compared by nobody.
func StillToCompare(state *task.State, step *task.Step, check string) string {
	named := func(name string) bool {
		return regexp.MustCompile(`(?:^|[^\w.-])` + py.Literal(name) + `(?:[^\w.-]|$)`).MatchString(check)
	}
	isMissing := func(name string) bool { return named(name) || named(filepath.Base(name)) }
	if ruleOff("proof-stays") || step.Status != "done" || !slices.ContainsFunc(state.NotCompared, isMissing) ||
		!slices.ContainsFunc(comparedIn(step), func(c compared) bool { return !named(fileOf(c.answer)) }) {
		return ""
	}
	return "These examples have to come out right, too: " + strings.Join(state.NotCompared, ", ")
}

// ownComparison: a check of the person that names both files of an example and compares, in whatever form people write that.
func ownComparison(check, input, answer string) bool {
	names := pathWord.FindAll(check)
	has := func(name string) bool {
		for _, word := range names {
			if strings.TrimPrefix(word, "./") == name {
				return true
			}
		}
		return false
	}
	return has(input) && has(answer) && compares.MatchString(check)
}

var compares = regexp.MustCompile(`\b(?:diff|cmp|comm)\b|=\s*"?\$\((?:cat |< ?)|"?\$\((?:cat |< ?)[^)]*\)"?\s*=`)

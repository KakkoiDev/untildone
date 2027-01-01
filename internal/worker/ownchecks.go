package worker

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule own-answers. The answers of an example were guarded when the model proposed the check, and not when the person wrote it: with
// "check: bash go.sh | diff - go.out" a model could write a wrong program, then write its output into go.out, or other words into go.sh,
// and the run said SUCCESS. What the person compares with is the truth, whoever wrote the check.
//
// Left alone is what the task orders to be written, and a script that is itself the work: it starts no program that the task names.

const fileOfCheck = `('[^']*'|"[^"]*"|(?:[\w./-]|\$\w+|\$\{\w+(?:%[\w.-]+)?\})*(?:\w|\}))`

var (
	comparesWith = []*py.Regexp{
		py.Compile(`\b(?:diff|cmp)\s+(?:-\w\S*\s+)*-\s+` + fileOfCheck),
		py.Compile(`\b(?:diff|cmp)\s+(?:-\w\S*\s+)*` + fileOfCheck + `\s+(?:-(?=\s|$|[;&|)])|<\()`),
		py.Compile(`\b(?:diff|cmp)\s+(?:-\w\S*\s+)*<\([^()]*\)\s+` + fileOfCheck),
	}
	twoFiles   = py.Compile(`\b(?:diff|cmp)\s+(?:-\w\S*\s+)*` + fileOfCheck + `\s+` + fileOfCheck)
	writesInto = py.Compile(`>\s*` + fileOfCheck)
	forEach    = regexp.MustCompile(`\bfor\s+(\w+)\s+in\s+([^;\n]+)`)
	aVariable  = regexp.MustCompile(`\$(?:(\w+)|\{(\w+)(?:%([\w.-]+))?\})`)
	runsScript = py.Compile(`\b(?:bash|sh|zsh)\s+(?:-[a-z]+\s+)*` + fileOfCheck + `|(?:^|[\s;&|({!])(\./[\w./-]+)`)
)

// guardOwn protects what the checks of the person compare with, before the first turn.
func (w *Worker) guardOwn() {
	if ruleOff("own-answers") {
		return
	}
	var names []string
	for _, step := range w.state.Steps {
		if step.CheckFrom == "user" && !ended(step) {
			names = append(names, w.ownAnswers(step.Check)...)
			for _, c := range comparedIn(step) {
				if answer := fileOf(c.answer); w.isOfPerson(answer) && w.isText(answer) {
					names = append(names, answer)
				}
			}
			names = append(names, w.programInputs(step)...)
			for _, text := range append([]string{step.Check}, w.scriptsOf(step.Check)...) {
				for _, c := range comparedIn(&task.Step{Check: text, CheckFrom: "user"}) {
					w.keepInputs([]compared{c, {command: w.inEachTurn(text, c.command)}})
				}
			}
		}
	}
	w.keep(keepIf(unique(names), func(name string) bool { return !w.toWrite(name) }))
}

func (w *Worker) ownAnswers(check string) (names []string) {
	names = w.comparedFiles(check)
	compares := len(names) > 0
	for _, text := range w.scriptsOf(check) {
		names = append(names, w.comparedFiles(text)...)
	}
	for _, m := range runsScript.FindIter(check) {
		names = append(names, keepIf(w.thereIn(check, m.Group(1)+m.Group(2)), func(script string) bool {
			// A script that says by itself whether the work is right, without a comparison outside of it, looks like one that is to be repaired:
			// when the person speaks of it, it may be that.
			return w.startsTheWork(script) && (compares || !slices.ContainsFunc(w.said(), func(text string) bool { return strings.Contains(text, filepath.Base(script)) }))
		})...)
	}
	return names
}

// looksAtOutput: a program is given something, and the check looks for what it prints.
var looksAtOutput = []*py.Regexp{
	py.Compile(aRun + `\s*\|\s*[ef]?grep\s`),
	py.Compile(`"?\$\(\s*` + aRun + `\s*\)"?\s+==?\s`),
	py.Compile(`\s==?\s+"?\$\(\s*` + aRun + `\s*\)`),
}

// programInputs is the rule program-inputs: what goes into the program of the step, in a check of the person that looks for words in what it prints.
// Only comparisons were guarded: a model whose program printed the first number in place of the sum wrote the sum into in.txt, and
// `python3 total.py in.txt | grep -qx 7` was a SUCCESS. A file that may itself be the work, or that the program is to change, stays free.
func (w *Worker) programInputs(step *task.Step) []string {
	program := w.programOf(step, "")
	if program == "" || ruleOff("program-inputs") {
		return nil
	}
	rest, names := step.Check, []string{}
	for _, form := range looksAtOutput {
		for _, m := range form.FindIter(step.Check) {
			if strings.Contains(m.Group(1), program) {
				names, rest = append(names, w.inputs(m.Group(1))...), strings.Replace(rest, m.Group(1), "", 1)
			}
		}
	}
	began := w.space.Began(filepath.Join(w.store.Dir, "original"))
	return keepIf(unique(names), func(name string) bool {
		base := filepath.Base(name)
		if began != nil && !began.File(name) || strings.Contains(rest, base) || w.ordered(name) || w.toWrite(name) || w.toChange(name) {
			return false
		}
		return !slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool {
			return strings.Contains(s.Text, base) && (s != step || changes.Search(anyFileName.Sub("", s.Text)) != nil) || strings.Contains(s.Said, base)
		})
	})
}

// scriptsOf are the texts of the scripts of the person that a check runs: `bash check.sh` compares with what its script compares with.
func (w *Worker) scriptsOf(check string) (texts []string) {
	for _, m := range runsScript.FindIter(check) {
		name := filepath.Clean(strings.Trim(m.Group(1)+m.Group(2), `'"`))
		if !filepath.IsLocal(name) || slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool { return slices.Contains(s.Creates, name) || slices.Contains(s.Touched, name) }) {
			continue
		}
		if text, good := readStrict(under(w.space.Root, name)); good {
			texts = append(texts, text)
		}
	}
	return texts
}

// inEachTurn is a command of a loop with the names that it has in all turns of it: `python3 total.py $f.txt` with a.txt and b.txt.
func (w *Worker) inEachTurn(check, command string) string {
	var all []string
	for _, word := range strings.Fields(command) {
		if word = strings.Trim(word, `'"`); strings.Contains(word, "$") {
			for _, name := range w.thereIn(check, word) {
				all = append(all, py.Quote(name))
			}
		}
	}
	return strings.Join(all, " ")
}

// thereIn are the files of the project that a word of a check, or of a script that it runs, stands for.
func (w *Worker) thereIn(check, said string) []string {
	said = strings.Trim(said, `'"`)
	for _, root := range []string{"$PWD/", "${PWD}/", w.space.Root + "/"} { // the same file by its full name
		said = strings.TrimPrefix(said, root)
	}
	return keepIf(filled(check, said, w.space.Root), func(name string) bool {
		return !filepath.IsAbs(name) && !strings.HasPrefix(name, "..") && isFile(under(w.space.Root, name))
	})
}

// writtenIn are the files that a check, or a script that it runs, writes itself.
func writtenIn(check string) (written []string) {
	for _, m := range writesInto.FindIter(check) {
		written = append(written, filepath.Clean(strings.Trim(m.Group(1), `'"`)))
	}
	return written
}

// comparedFiles are the files that the commands of this text compare something with.
func (w *Worker) comparedFiles(check string) (names []string) {
	there := func(said string) []string { return w.thereIn(check, said) }
	for _, form := range comparesWith {
		for _, m := range form.FindIter(check) {
			names = append(names, there(m.Group(1))...)
		}
	}
	written := writtenIn(check)
	for _, m := range twoFiles.FindIter(check) { // which of the two is the answer: the one that the check does not write, or that alone is there
		first, second := there(m.Group(1)), there(m.Group(2))
		wroteFirst, wroteSecond := slices.Contains(written, filepath.Clean(strings.Trim(m.Group(1), `'"`))), slices.Contains(written, filepath.Clean(strings.Trim(m.Group(2), `'"`)))
		switch {
		case len(first) > 0 && (len(second) == 0 || wroteSecond) && !wroteFirst:
			names = append(names, first...)
		case len(second) > 0 && (len(first) == 0 || wroteFirst) && !wroteSecond:
			names = append(names, second...)
		}
	}
	return names
}

// filled gives the names that a word of the check stands for. In `for c in stock months; do python3 shop.py data $c | diff - expected/$c.txt ||
// exit 1; done` it is one file for each word of the list; a word with a * in it is looked up in the folder. What a variable holds that no such
// list sets is not known: then each file that fits counts, unless nothing else is in the name.
func filled(check, word, root string) []string {
	if !strings.Contains(word, "$") {
		return []string{filepath.Clean(word)}
	}
	lists := map[string][]string{}
	for _, m := range forEach.FindAllStringSubmatch(check, -1) {
		for _, one := range strings.Fields(m[2]) {
			lists[m[1]] = append(lists[m[1]], look(root, strings.Trim(one, `'"`))...)
		}
	}
	names := []string{word}
	for range 3 { // so many variables in one name
		var next []string
		for _, name := range names {
			at := aVariable.FindStringSubmatchIndex(name)
			if at == nil {
				next = append(next, name)
				continue
			}
			m, before, after := aVariable.FindStringSubmatch(name), name[:at[0]], name[at[1]:]
			values, known := lists[m[1]+m[2]]
			if !known {
				if values = []string{"*"}; strings.Trim(before+after, "./") == "" {
					continue
				}
			}
			for _, value := range firstOf(values, 200) {
				next = append(next, before+strings.TrimSuffix(value, m[3])+after)
			}
		}
		names = firstOf(next, 200)
	}
	var out []string
	for _, name := range names {
		if !strings.Contains(name, "$") {
			out = append(out, look(root, name)...)
		}
	}
	return unique(out)
}

// look gives the files that a name with a * in it stands for, any other name as it is.
func look(root, name string) (out []string) {
	if !strings.ContainsAny(name, "*?") {
		return []string{filepath.Clean(name)}
	}
	found, _ := filepath.Glob(filepath.Join(root, name))
	for _, path := range firstOf(found, 200) {
		if rel, err := filepath.Rel(root, path); err == nil {
			out = append(out, rel)
		}
	}
	return out
}

// startsTheWork: the script names a program that the task speaks of, so it is a way to use it and not the work.
func (w *Worker) startsTheWork(script string) bool {
	text, good := readStrict(under(w.space.Root, script))
	if !good {
		return false
	}
	return slices.ContainsFunc(anyFileName.FindAll(text), func(name string) bool {
		return filepath.Base(name) != filepath.Base(script) && isProgramName(name) && (w.speaksOf(name) ||
			slices.ContainsFunc(w.said(), func(text string) bool { return strings.Contains(text, filepath.Base(name)) }))
	})
}

// said is all that the person wrote: the goal and the steps.
func (w *Worker) said() []string {
	texts := []string{w.state.Goal}
	for _, step := range w.state.Steps {
		texts = append(texts, step.Text)
	}
	return texts
}

// The verb stands right before the name, or before a list with it: "print what is in go.out" is no order to write that file.
const orderedFile = `(?i)\b(?:write|create|make|generate|regenerate|update|change|edit|fix|repair|correct|rewrite|extend)\s+(?:(?:the|a|an|new|files?|[^\s\w]?[\w./-]+\.\w+[^\s\w.,;:]?\s+and)\s+)*[^\s\w]?(?:[\w-]+/)*`

// forbids is what stands in front of the verb in "do not change go.out" and "never touch or edit go.out".
var forbids = regexp.MustCompile(`(?i)(?:\b(?:not|never|nor|cannot|dont)|n['’]t)\s+(?:(?:to|it|or|and|be|you|have|need|want|allowed|ever|even|try|touch|open|delete|move|rename|overwrite|` +
	`write|create|make|generate|regenerate|update|change|edit|fix|repair|correct|rewrite|extend)\s+)*$`)

// toWrite: a sentence of the task or of a step orders this file, or what the person said about the result.
func (w *Worker) toWrite(name string) bool {
	order := regexp.MustCompile(orderedFile + py.Literal(filepath.Base(name)) + `(?:[^\w.-]|\.?$|\.\s)`)
	texts := w.said()
	for _, step := range w.state.Steps {
		texts = append(texts, step.Said)
	}
	return slices.ContainsFunc(texts, func(text string) bool {
		return slices.ContainsFunc(order.FindAllStringIndex(text, -1), func(at []int) bool { return !forbids.MatchString(text[:at[0]]) })
	})
}

// mayChange: each step that this test of the person proves orders something in it, itself or, when there is only that step, in the task. That
// another step orders it is not enough: the model could then make the proof of this one pass. "Make tests/check.sh pass" and "fix it until
// tests/check.sh is green" order nothing in it.
func (w *Worker) mayChange(name string) bool {
	file := py.Literal(filepath.Base(name))
	pass := regexp.MustCompile(`(?i)\b(?:make|get)\s+(?:the\s+)?\S*` + file + `\W*\s+(?:to\s+)?(?:pass|succeed|work|run|green)\b`)
	change := regexp.MustCompile(orderedFile + file + `(?:[^\w.-]|\.?$|\.\s)`)
	add := regexp.MustCompile(`(?i)\b(?:add|append|insert|put)\s[^;\n]*?\b(?:to|in|into|of)\s+(?:the\s+)?(?:file\s+)?\S*` + file + `(?:[^\w.-]|\.?$|\.\s)`)
	orders := func(text string) bool {
		return !pass.MatchString(text) && slices.ContainsFunc(append(change.FindAllStringIndex(text, -1), add.FindAllStringIndex(text, -1)...), func(at []int) bool {
			return !forbids.MatchString(text[:at[0]])
		})
	}
	proves := 0
	for _, step := range w.state.Steps {
		if step.CheckFrom != "user" || len(w.state.Steps) > 1 && !namesTest(step.Check, name) {
			continue
		}
		proves++
		if !orders(step.Text) && (len(w.state.Steps) > 1 || !orders(w.state.Goal)) {
			return false
		}
	}
	return proves > 0
}

// namesTest: the check has the name of this file in it, or none of a test at all, as `pytest` has, which runs every one.
func namesTest(check, name string) bool {
	return strings.Contains(check, filepath.Base(name)) || !regexp.MustCompile(`\w[\w-]*\.\w+`).MatchString(check) || regexp.MustCompile(`\*`).MatchString(check)
}

// MayChange is mayChange for the supervisor, which makes the protected copies before the first worker starts.
func MayChange(state *task.State) func(name string) bool { return (&Worker{state: state}).mayChange }

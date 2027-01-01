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

// The rule uses-input: one example can always be passed by a program that has the answer of the example typed into it. A 40B model that
// could not make its program work in 11 turns wrote the four lines of answers.txt into it, and the run ended with SUCCESS.
//
// The program is run once more with nothing in the files that go in. When it still prints the whole answer, with words in it that only
// those files hold, it did not get them from there.

// wordsOf a text: of one letter or digit there is one in most answers.
var wordsOf = regexp.MustCompile(`[\pL\pN]{2,}`)

// inputs are the texts of the person that a command gets.
func (w *Worker) inputs(command string) (names []string) {
	words, err := py.ShlexSplit(command)
	if err != nil {
		return nil
	}
	for _, name := range words {
		name = strings.TrimPrefix(name, "file://$PWD/")
		if w.isOfPerson(name) && !w.writtenByCheck(name) && !filepath.IsAbs(name) && filepath.IsLocal(name) && w.isText(name) && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	for _, name := range w.namedInScript(command) {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

// scriptOf is the text of the script of the person that a command starts, "" when it starts something else.
func (w *Worker) scriptOf(command string) string {
	words, err := py.ShlexSplit(command)
	if err != nil || len(words) < 2 || words[0] != "bash" || ruleOff("script-input") || ruleCase.MatchString(words[1]) || !filepath.IsLocal(words[1]) ||
		slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool {
			return slices.Contains(s.Creates, words[1]) || slices.Contains(s.Touched, words[1])
		}) {
		return ""
	}
	text, _ := readStrict(under(w.space.Root, words[1]))
	return text
}

// namedInScript, the rule script-input: "example.out is what is printed for `bash example.sh`" is an example as well, and what goes in stands in
// the script. Nothing was seen there: the typed answer that is no program for `python3 last.py n.txt` was a SUCCESS for a script with that line.
//
// Only what was there when the task began: a file that the program made in the script is not what goes in.
func (w *Worker) namedInScript(command string) (names []string) {
	script := w.scriptOf(command)
	if script == "" {
		return nil
	}
	began := w.space.Began(filepath.Join(w.store.Dir, "original"))
	for _, name := range pathWord.FindAll(script) {
		name = strings.TrimPrefix(name, "./")
		if began != nil && began.File(name) && w.isOfPerson(name) && filepath.IsLocal(name) && w.isText(name) && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

// stillHas: nobody wrote the file anew or took it away since it got this text. A script that begins with `rm -f list.txt` does not need what was in it.
func stillHas(path, text string) bool {
	now, err := os.ReadFile(path)
	return err == nil && string(now) == text
}

const mostFed = 20 // texts of a folder that goes in

// goesInto are the files and folders of the person that a command gets, and all texts in them.
func (w *Worker) goesInto(command string) (names, texts []string) {
	names = w.inputs(command)
	texts = slices.Clone(names)
	words, err := py.ShlexSplit(command)
	if err != nil {
		return names, texts
	}
	for _, name := range words {
		if !w.isOfPerson(name) || filepath.IsAbs(name) || !filepath.IsLocal(name) || !isFolder(under(w.space.Root, name)) || slices.Contains(names, name) {
			continue
		}
		held := keepIf(w.filesOf([]string{name}), func(file string) bool { return w.isText(file) && !isProgramName(file) })
		if len(held) > 0 && len(held) <= mostFed {
			names, texts = append(names, name), append(texts, held...)
		}
	}
	return names, unique(texts)
}

// typedIn is what to tell the model when the program of a check that passes does not use what goes in, else "".
func (w *Worker) typedIn(step *task.Step) string {
	found := comparedIn(step)
	if len(found) == 0 || ruleOff("uses-input") {
		return ""
	}
	key := step.Check + "\x00" + w.space.Fingerprint()
	if said, known := w.typed[key]; known {
		return said
	}
	said := ""
	for _, c := range found {
		if names, texts := w.goesInto(c.command); len(names) > 0 && !shownRefusal(w.asRun(step), c) && w.printsWithout(c.shows(step.Check), texts) {
			said = "The program does not use what goes in: with nothing in " + strings.Join(names, " and ") + " it still prints the same answer. " +
				"The answer of the example is typed into the program, and it will be wrong for every other input. " +
				"Take the typed answer out. Work the answer out from what is in " + strings.Join(names, " and ") + "."
			w.log("typed_in", "step", step.ID, "files", names)
			break
		}
	}
	w.typed = map[string]string{key: said}
	return said
}

// printsWithout: the command prints the same with these files empty, and words that stand in them are in what it prints.
func (w *Worker) printsWithout(command string, names []string) bool {
	folder := filepath.Join(w.store.Dir, "without-input")
	defer os.RemoveAll(folder)
	twin, err := w.space.Twin(folder)
	if err != nil {
		return false
	}
	held := map[string][]string{}
	own := wordsOf.FindAllString(w.state.Goal+"\n"+w.scriptOf(command), -1) // "prints `no mistakes`": that `no` is in the file too says nothing
	for _, name := range names {
		path := under(twin.Root, name)
		text, err := os.ReadFile(path)
		if err != nil || !twin.Holds(path) {
			return false
		}
		held[name] = wordsOf.FindAllString(string(text), -1)
	}
	code, printed := twin.Run(command, w.lookFor(), false)
	printed = py.Strip(printed)
	from := func(names []string) bool { // something in the answer is from these files: "ok" and "404" may be the words of the program
		return slices.ContainsFunc(wordsOf.FindAllString(printed, -1), func(word string) bool {
			return !slices.Contains(own, word) && slices.ContainsFunc(names, func(name string) bool { return slices.Contains(held[name], word) })
		})
	}
	if code != 0 || !from(names) {
		return false
	}
	for _, name := range names {
		if os.WriteFile(under(twin.Root, name), nil, 0o666) != nil {
			return false
		}
	}
	code, without := twin.Run(command, w.lookFor(), false)
	return code == 0 && py.Strip(without) == printed && from(keepIf(names, func(name string) bool { return stillHas(under(twin.Root, name), "") })) &&
		!w.remembers(folder, command, names, printed)
}

// remembers is the rule kept-not-typed. A program that keeps what it was given, as the task wants, still has it when the files are empty: the check itself
// had run it before. A right one was told to take out an answer that was not typed in, until the step was given up. So it is asked again on the data
// of the beginning: it remembers when it prints this there with what is in the files, and something else without.
func (w *Worker) remembers(folder, command string, names []string, printed string) bool {
	if ruleOff("kept-not-typed") {
		return false
	}
	made, changed := w.leftOver()
	changed = keepIf(changed, func(name string) bool { return !slices.Contains(names, name) })
	if len(made)+len(changed) == 0 {
		return false
	}
	for _, full := range []bool{true, false} {
		twin := w.asItBegan(folder, made, changed)
		if twin == nil {
			return false
		}
		for _, name := range names {
			if !full && os.WriteFile(under(twin.Root, name), nil, 0o666) != nil {
				return false
			}
		}
		code, said := twin.Run(command, w.lookFor(), false)
		if same := code == 0 && py.Strip(said) == printed; same != full {
			return false
		}
	}
	return true
}

package worker

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule other-arguments. What goes into `python3 roman.py 14` is the 14, and no file: nothing was varied there, and a program that is nothing
// but the typed answer was a SUCCESS. It runs on other arguments too, and when it prints the same for all of them, nothing shows that it reads them.

var wholeNumber = regexp.MustCompile(`^-?\d+$`)

// othersFor are other values for an argument. A number stays one: a program that only looks whether it is one and then prints a typed answer
// would seem to follow a text that is none. Small ones come first, because a large one can take for ever.
func othersFor(argument string) (out []string) {
	if wholeNumber.MatchString(argument) {
		for _, v := range append([]string{"1", "2", "3", "10"}, otherLines(argument)[0].text) {
			if v = strings.TrimSpace(v); v != argument && !slices.Contains(out, v) {
				out = append(out, v)
			}
		}
		return out
	}
	for _, v := range otherLines(argument) {
		out = append(out, strings.TrimSuffix(v.text, "\n"))
	}
	return out
}

// standsFor is how a task writes what goes in: `python3 roman.py N`, `python3 hello.py <name>`.
var standsFor = regexp.MustCompile(`^(?:[A-Z][A-Z0-9_]*|<[^<>]+>|\{[^{}]+\})$`)

// startEnds is the place of the last word that only starts the program: sum.py in `python3 sum.py 14`, and with the rule other-starts also ./sum in
// `./sum 14`, the point in `go run . 14` and the -- in `cargo run -q -- 14`. -1: not known.
func startEnds(words []string) int {
	if ruleOff("other-starts") {
		return slices.IndexFunc(words, isProgramName)
	}
	if at := slices.IndexFunc(words, isSource); at >= 0 {
		return at
	}
	switch {
	case len(words) > 0 && strings.HasPrefix(words[0], "./"):
		return 0
	case len(words) > 2 && words[0] == "go" && words[1] == "run":
		return 2
	case len(words) > 2 && words[0] == "cargo" && words[1] == "run":
		return slices.Index(words, "--")
	}
	return -1
}

// given are the places of the arguments that can be another value: not an option or its value, and not the name of a file. A word is one only when
// the task has a standsFor there or the program prints it again: the `list` of `todo.py list` says what to do, and a right program may do that
// for every other word too.
func (w *Worker) given(step *task.Step, words []string, printed string) (at []int) {
	start := startEnds(words)
	if start < 0 {
		return nil
	}
	var usages [][]string
	for _, span := range inBackticks.FindAllStringSubmatch(w.state.Goal+"\n"+step.Text, -1) {
		if usage := strings.Fields(span[1]); len(usage) == len(words) && slices.Equal(usage[:start+1], words[:start+1]) {
			usages = append(usages, usage)
		}
	}
	for n := start + 1; n < len(words); n++ {
		word, before := words[n], words[n-1]
		number := wholeNumber.MatchString(word)
		if strings.TrimSpace(word) == "" || strings.ContainsAny(word, "<>|&;/\n") || strings.HasPrefix(word, "-") && !number ||
			strings.HasPrefix(before, "-") && !wholeNumber.MatchString(before) || w.exists(word) ||
			strings.ContainsFunc(filepath.Ext(word), unicode.IsLetter) {
			continue
		}
		if number || slices.Contains(wordsOf.FindAllString(printed, -1), word) || slices.ContainsFunc(usages, func(usage []string) bool { return standsFor.MatchString(usage[n]) }) {
			at = append(at, n)
		}
	}
	return at
}

// otherArguments is what to say of a program that prints the same whatever its arguments are, else "".
func (w *Worker) otherArguments(step *task.Step, found []compared, until time.Time) string {
	if ruleOff("other-arguments") || ruleOff("uses-input") {
		return ""
	}
	var answers []string
	for _, c := range found {
		text, _ := readStrict(under(w.space.Root, c.answer))
		answers = append(answers, py.Strip(text))
	}
	if len(answers) == 0 || slices.ContainsFunc(answers, func(answer string) bool { return answer != answers[0] }) { // two examples with two answers: it does follow what goes in
		return ""
	}
	c := found[0]
	words, err := py.ShlexSplit(c.command)
	if err == nil && w.scriptOf(c.command) != "" && c.shows(step.Check) == c.command && !shownRefusal(step.Check, c) {
		return w.otherInScript(step, c, words[1], answers[0], until)
	}
	beside := len(w.inputs(c.command)) > 0 // the rule beside-files: a file goes in, and other arguments too
	if err != nil || beside && ruleOff("beside-files") || w.scriptOf(c.command) != "" || c.shows(step.Check) != c.command || shownRefusal(step.Check, c) {
		return ""
	}
	places := w.given(step, words, answers[0])
	if len(places) == 0 {
		return ""
	}
	folder := filepath.Join(w.store.Dir, "other-arguments")
	defer os.RemoveAll(folder)
	twin, err := w.space.Twin(folder)
	if err != nil {
		return ""
	}
	code, usual := twin.Run(c.command, w.lookFor(), false)
	if code != 0 || py.Strip(usual) == "" || answersInItsWords(strings.ReplaceAll(w.state.Goal, c.command, ""), usual) {
		return ""
	}
	for _, n := range places {
		for _, other := range othersFor(words[n]) {
			if time.Now().After(until) {
				return ""
			}
			changed := slices.Clone(words)
			changed[n] = other
			for i, word := range changed {
				changed[i] = py.Quote(word)
			}
			if code, said := twin.Run(strings.Join(changed, " "), w.lookFor(), false); code != 0 || said != usual {
				return ""
			}
		}
	}
	w.state.SameAlways = []string{"the arguments of `" + c.command + "`"}
	if beside {
		var changed []string
		for _, n := range places {
			changed = append(changed, "`"+words[n]+"`")
		}
		w.state.SameAlways = []string{"the place of " + strings.Join(changed, " and ") + " in `" + c.command + "`"}
	}
	return fmt.Sprintf("Step %d: whatever is in %s, the program prints the same", step.ID, w.state.SameAlways[0])
}

// otherInScript is the same for an example that a script of the person shows (the rule script-arguments): `python3 todo.py add tea` and
// `python3 todo.py list` in try.sh, and "1 tea" in try.out. No file goes in, so nothing was varied, and a program that prints the typed answer for
// `list` was a SUCCESS. Each argument in a line of plain words is changed as above, one at a time, in a copy of the script. Only when the answer
// holds one of these words: what `put tea` and `count` print may well be the same for every word.
func (w *Worker) otherInScript(step *task.Step, c compared, name, answer string, until time.Time) string {
	if ruleOff("script-arguments") {
		return ""
	}
	type place struct{ line, word int }
	var places []place
	lines, shown := strings.Split(w.scriptOf(c.command), "\n"), false
	in := wordsOf.FindAllString(answer, -1)
	for n, line := range lines {
		words, err := py.ShlexSplit(line)
		if err != nil || strings.Join(words, " ") != strings.TrimSpace(line) { // written again as it is, with one word changed: no quote may get lost
			continue
		}
		for _, at := range w.given(step, words, answer) {
			places, shown = append(places, place{n, at}), shown || slices.Contains(in, words[at])
		}
	}
	if !shown {
		return ""
	}
	folder := filepath.Join(w.store.Dir, "other-arguments")
	defer os.RemoveAll(folder)
	twin, err := w.space.Twin(folder)
	if err != nil {
		return ""
	}
	code, usual := twin.Run(c.command, w.lookFor(), false)
	if code != 0 || py.Strip(usual) == "" || answersInItsWords(w.state.Goal, usual) {
		return ""
	}
	for _, p := range places {
		words := strings.Fields(lines[p.line])
		for _, other := range othersFor(words[p.word]) {
			if time.Now().After(until) {
				return ""
			}
			changed := slices.Clone(lines)
			changed[p.line] = strings.Join(slices.Concat(words[:p.word], []string{py.Quote(other)}, words[p.word+1:]), " ")
			if os.WriteFile(under(twin.Root, name), []byte(strings.Join(changed, "\n")), 0o666) != nil {
				return ""
			}
			if code, said := twin.Run(c.command, w.lookFor(), false); code != 0 || said != usual {
				return ""
			}
		}
	}
	w.state.SameAlways = []string{"the arguments in " + name}
	return fmt.Sprintf("Step %d: whatever is in %s, the program prints the same", step.ID, w.state.SameAlways[0])
}

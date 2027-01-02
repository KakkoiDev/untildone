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
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// The rule final-look is the end of a run that is done: the finished program itself, as a person would use it. It is not built again. It
// runs several times on the example of the person, because a program that is right once in three times is not right; and it runs on
// variations of the example, because the first thing a person does is give it another file.
//
// Only the example decides: nobody said what must come out for a variation, so a crash there is told and does not make the work fail.

const (
	timesAgain   = 5
	lookSeconds  = 10 // for one run of the program
	largestInput = 200_000
)

var allLooks = 90.0 // seconds for all runs of the program together

// crashes are the words with which a program dies, and not the message of a program that says what is wrong with its input.
var crashes = regexp.MustCompile(`(?m)^(?:blood trap: (.*)|(?:[\w.]*(?:Error|Exception)): .*|Segmentation fault.*|panic: .*)$`)

// A program in Python also dies of what has no message, as `next` of an empty file does: the last line is then `StopIteration` alone.
var traceback = regexp.MustCompile(`(?m)^Traceback \(most recent call last\):\n(?:(?:[ \t].*)?\n)+(\S.*)$`)

// "Error: milk is there already" is how a program refuses in its own words, and also the last line of an uncaught Error in JavaScript or of an
// Exception in Python. Only those two print how they got there.
var (
	plainError = regexp.MustCompile(`^(?:Error|Exception): `)
	cameFrom   = regexp.MustCompile(`(?m)^Traceback \(most recent call last\):|^\s+at \S`)
)

// crashIn is the line with which a program has died in what it printed, else "".
func crashIn(said string) string {
	for _, m := range crashes.FindAllString(said, -1) {
		if !plainError.MatchString(m) || cameFrom.MatchString(said) {
			return m
		}
	}
	if m := traceback.FindStringSubmatch(said); m != nil {
		return m[1]
	}
	return ""
}

// lookFor is the time for one run: of a slow program more than of the others. One that slept for eleven seconds and then printed a typed answer was
// a SUCCESS, because it had no time to show that it never looks at its input.
func (w *Worker) lookFor() float64 { return max(lookSeconds, min(2*w.recheckCost, 60)) }

const onlyFirst = "with only its first line"

type variation struct {
	name, text string
	probe      bool // made up only to see whether the answer follows what goes in: a crash on it says nothing
}

// variations of a text: what a person will sooner or later put into the file.
func variations(text string) (out []variation) {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	last := lines[len(lines)-1]
	add := func(name string, lines ...string) {
		changed := strings.Join(lines, "\n")
		if len(lines) > 0 {
			changed += "\n"
		}
		if changed != text && !slices.ContainsFunc(out, func(v variation) bool { return v.text == changed }) {
			out = append(out, variation{name: name, text: changed})
		}
	}
	add("empty")
	add(onlyFirst, lines[0])
	add("with an empty line at the end", append(slices.Clone(lines), "")...)
	add("with its last line twice", append(slices.Clone(lines), last)...)
	if words := strings.Fields(last); len(words) > 1 {
		add("with a last line that ends too early", append(slices.Clone(lines[:len(lines)-1]), words[0])...)
	}
	return out
}

// otherLines is the rule one-line. A text of one line is its own first line, so nothing but the empty file said anything about a program that
// types the answer in and prints it whenever the file is not empty, and it was a SUCCESS. Such a line is changed in what it says instead.
func otherLines(text string) (out []variation) {
	line := strings.TrimRight(text, "\n")
	words := strings.Fields(line)
	if len(words) == 0 || strings.Contains(line, "\n") {
		return nil
	}
	add := func(name, changed string) {
		if changed != line && py.Strip(changed) != "" { // half of `7` is nothing, and nothing is the empty file again
			out = append(out, variation{name, changed + "\n", true})
		}
	}
	next := func(r, first rune, n rune) rune { return first + (r-first+1)%n }
	digits := strings.ContainsAny(line, "0123456789") // the letters are then the names that the program looks for
	add("with other digits or letters", strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9':
			return next(r, '0', 10)
		case !digits && r >= 'a' && r <= 'z':
			return next(r, 'a', 26)
		case !digits && r >= 'A' && r <= 'Z':
			return next(r, 'A', 26)
		}
		return r
	}, line))
	add("with only its last word", words[len(words)-1])
	add("twice on its line", line+" "+line)
	// and in its shape: brackets and dots have no other letters, and a line of them is balanced twice as well
	letters := []rune(line)
	add("without its last character", string(letters[:len(letters)-1]))
	add("with only its first half", string(letters[:len(letters)/2]))
	backwards := slices.Clone(letters)
	slices.Reverse(backwards)
	add("backwards", string(backwards))
	return out
}

// otherTexts is the rule other-lines: a text of several lines, changed in what it says. An empty line, the last line twice and the first line
// alone are still the same title, the same column names, the same set of words: a right program printed the same for all of them, and the person
// was told that it prints the same "whatever is in" the file. First the words that the answer took from the text are others, then all
// digits or letters, then each line stands twice on its line, then the text ends too early.
//
// Before all that, each word that no program names is another, longer one: of a page with other words in its tags as well nothing is left that a right
// program finds, and one that prints how long the title is was said to print the same whatever is in the page.
func otherTexts(text, printed, programs string) (out []string) {
	body := strings.TrimRight(text, "\n")
	if !strings.Contains(body, "\n") {
		return nil // otherLines
	}
	next := func(r rune) rune {
		switch {
		case r >= '0' && r <= '9':
			return '0' + (r-'0'+1)%10
		case r >= 'a' && r <= 'z':
			return 'a' + (r-'a'+1)%26
		case r >= 'A' && r <= 'Z':
			return 'A' + (r-'A'+1)%26
		}
		return r
	}
	shown := anyWord.FindAllString(strings.ToLower(printed), -1)
	twice := strings.Split(body, "\n")
	for n, line := range twice {
		twice[n] = line + " " + line
	}
	letters := []rune(body)
	named := map[string]bool{}
	for _, word := range anyWord.FindAllString(strings.ToLower(programs), -1) {
		named[word] = true
	}
	for _, changed := range []string{
		anyWord.ReplaceAllStringFunc(body, func(word string) string {
			if named[strings.ToLower(word)] {
				return word
			}
			return word + word
		}),
		anyWord.ReplaceAllStringFunc(body, func(word string) string {
			if slices.Contains(shown, strings.ToLower(word)) {
				return strings.Map(next, word)
			}
			return word
		}),
		strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return next(r)
			}
			return r
		}, body),
		strings.Map(next, body),
		strings.Join(twice, "\n"),
		string(letters[:len(letters)-1]),
		string(letters[:len(letters)/2]),
	} {
		if changed += "\n"; changed != text && !slices.Contains(out, changed) {
			out = append(out, changed)
		}
	}
	return out
}

var anyWord = regexp.MustCompile(`[\pL\pN]+`)

// answersInItsWords: the answer is one of a few words that the task itself names, as `yes`, `valid` or `not balanced` are. A right program
// gives such a word for most other lines as well, so that it stays the same says nothing. An answer with a number in it is never one.
func answersInItsWords(task, printed string) bool {
	words := anyWord.FindAllString(strings.ToLower(printed), -1)
	named := anyWord.FindAllString(strings.ToLower(task), -1)
	return len(words) > 0 && len(words) <= 3 && !slices.ContainsFunc(words, func(word string) bool {
		return !strings.ContainsFunc(word, unicode.IsLetter) || !slices.Contains(named, word)
	})
}

// ofEmpty: the task says what is to happen with an empty file, so that is no case that nobody asked about.
var ofEmpty = regexp.MustCompile(`(?i)\bempty (?:[\w.]+ )?(?:files?|inputs?|documents?|texts?)\b|\b(?:file|input|[\w-]+\.\w+) (?:is|are|may be|can be) empty\b|空の?(?:ファイル|入力)|(?:ファイル|入力)が空`)

// finalLook tries the finished program and writes down what it saw. It returns the step whose program does not always give the answer of
// the example.
func (w *Worker) finalLook() (unsteady *task.Step, why string) {
	if ruleOff("final-look") {
		return nil, ""
	}
	// What was seen of the rules of the task is not seen again (they are tried once): it stays in the report.
	w.state.Looked = keepIf(w.state.Looked, func(line string) bool { return w.state.RulesTried && !strings.HasPrefix(line, "Step ") })
	w.state.SameAlways, w.state.EmptyBreaks = nil, nil
	if w.cfg.Left() < allLooks {
		w.state.LookSkipped = slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool {
			return s.Status == "done" && len(comparedIn(s)) > 0
		})
		return nil, ""
	}
	until := time.Now().Add(time.Duration(allLooks * float64(time.Second)))
	for _, step := range w.state.Steps {
		found := comparedIn(step)
		if step.Status != "done" || len(found) == 0 {
			continue
		}
		again, started := 0, time.Now()
		for again < timesAgain && time.Now().Before(until) {
			said := step.LastCheck
			if !w.measure(step) {
				if w.cfg.Over(0) && strings.HasPrefix(step.LastCheck, "exit 124\n") && strings.Contains(step.LastCheck, "[stopped after ") { // the limit of the run cut it off, which says nothing
					step.LastCheck, until, w.state.LookSkipped = said, time.Now(), true
					break
				}
				w.state.Looked = append(w.state.Looked, fmt.Sprintf("Step %d: the program does not always give the same answer: it was right %d times and then wrong", step.ID, again+1))
				unsteady, why = step, "with the same files and the same input the check passed before. The program is right in one run and wrong in another run: "+
					"find what is not the same each time"
				break
			}
			again++
		}
		if unsteady != step {
			line := fmt.Sprintf("Step %d: the example %d times more: right each time, %.1f s for each", step.ID, again, time.Since(started).Seconds()/float64(max(again, 1)))
			if again == 0 {
				line = fmt.Sprintf("Step %d: there was no time to run the example again", step.ID)
			} else if again < timesAgain {
				line += fmt.Sprintf("; there was no time for the other %d", timesAgain-again)
			}
			w.state.Looked = append(w.state.Looked, line)
		}
		if unsteady == nil {
			if why = w.secondStart(step, found, until); why != "" {
				w.state.Looked = append(w.state.Looked, fmt.Sprintf("Step %d: %s", step.ID, why))
				unsteady = step
			}
		}
		if unsteady == nil {
			if line := w.otherArguments(step, found, until); line != "" {
				w.state.Looked = append(w.state.Looked, line)
			}
			for _, c := range found {
				// The runs of the example may have taken all the time. Of a slow program nobody knew then whether it uses what goes in, and that was no
				// reason against a SUCCESS: so there is always time for its own run, the five variations and two of otherTexts.
				enough := time.Now().Add(time.Duration(8 * min(w.recheckCost, 60) * float64(time.Second)))
				if enough.Before(until) {
					enough = until
				}
				for _, line := range w.vary(step.ID, w.asRun(step), c, enough) {
					if !slices.Contains(w.state.Looked, line) {
						w.state.Looked = append(w.state.Looked, line)
					}
				}
			}
		}
	}
	if len(w.state.Looked) > 0 {
		w.log("final_look", "steady", unsteady == nil, "saw", w.state.Looked)
		w.save()
	}
	return unsteady, why
}

// A command out of `for c in sum max; do python3 calc.py data $c | diff - $c.out || exit 1; done` has no $c when it runs alone. Of a right
// program that then prints how it is called, the report said that it prints the same whatever goes in.
var (
	variable = regexp.MustCompile(`\$\{?([A-Za-z_]\w*)`)
	bareWord = regexp.MustCompile(`^[\w./-]+$`)
)

// inLoop gives the variables of a command the first value that they have in the loops of its check. missing: the name of one that gets its value
// there in another way.
func inLoop(check, command string) (begin, missing string) {
	var names []string
	for _, m := range variable.FindAllStringSubmatch(command, -1) {
		name := m[1]
		if slices.Contains(names, name) || !regexp.MustCompile(`\bfor\s+`+name+`\b|\b`+name+`=|\bread\b[^;|&]*\b`+name+`\b`).MatchString(check) {
			continue // not one of the check: from the environment
		}
		names = append(names, name)
		loop := regexp.MustCompile(`\bfor\s+` + name + `\s+in\s+([^\s;]+)`).FindStringSubmatch(check)
		if loop == nil || !bareWord.MatchString(loop[1]) {
			return "", name
		}
		begin += name + "=" + loop[1] + "; "
	}
	return begin, ""
}

// wrote: of a program that writes its answer, whether it wrote one. What is heard else is `cat`, which does not find the file, and that was taken for
// another answer: a typed one that is written only when a word of the example is there was a SUCCESS.
func wrote(twin *workspace.Space, c compared, check string) bool {
	to, _ := c.writes(check)
	if to == "" {
		return true
	}
	_, err := os.Stat(under(twin.Root, fileOf(to)))
	return err == nil
}

// withoutEarlier is the copy for the variations without what earlier runs of the example have left in the project, and what takes that away again before
// each run. Of a right program that says `error: new.txt is there already`, as the task wants it, every variation found the new.txt of the
// example, so it said the same each time: "the program prints the same whatever is in in.txt", UNPROVEN. Only when a script of the person
// gives its answer without these files: it may need one that another program has made.
func (w *Worker) withoutEarlier(twin *workspace.Space, folder string, c compared, command string, limit float64) (*workspace.Space, func()) {
	made, changed := w.leftOver()
	made = append(made, w.leftFolders(made)...)
	answer, known := readStrict(under(w.space.Root, strings.Trim(c.answer, `'"`)))
	if w.scriptOf(c.command) == "" || len(made)+len(changed) == 0 || !known {
		return twin, func() {}
	}
	began := w.asItBegan(folder, made, changed)
	if began != nil {
		data := map[string][]byte{} // what the person had in the files that programs change
		for _, name := range changed {
			data[name], _ = os.ReadFile(under(began.Root, name))
		}
		if _, said := began.Run(command, limit, false); withoutEmpty(said) == withoutEmpty(strings.TrimSpace(answer)) {
			anew := func() {
				for _, name := range made { // the folders come last
					os.Remove(under(began.Root, name))
				}
				for name, text := range data {
					_ = os.WriteFile(under(began.Root, name), text, 0o666)
				}
			}
			anew()
			return began, anew
		}
	}
	if whole, err := w.space.Twin(folder); err == nil {
		return whole, func() {}
	}
	return twin, func() {}
}

// vary runs a command of an example on variations of each text that goes in, in a copy of the project: what the program writes there
// spoils nothing.
func (w *Worker) vary(id int, check string, c compared, until time.Time) (saw []string) {
	folder := filepath.Join(w.store.Dir, "final-look")
	defer os.RemoveAll(folder)
	twin, err := w.space.Twin(folder)
	if err != nil {
		return nil
	}
	names, texts := w.goesInto(c.command)
	tried, same, whole, late := 0, 0, true, false
	limit := w.lookFor()
	begin, missing := inLoop(check, c.command)
	if missing != "" {
		return []string{fmt.Sprintf("Step %d: it could not be tried on other input: only in the whole check does `%s` get a value for $%s", id, c.command, missing)}
	}
	command := begin + c.shows(check)
	twin, anew := w.withoutEarlier(twin, folder, c, command, limit)
	ended, usual := twin.Run(command, limit, false)
	refuses := shownRefusal(check, c)
	if stoppedLate(ended, usual) && w.cfg.Over(0) {
		w.state.LookSkipped = true
		return []string{fmt.Sprintf("Step %d: there was no time to try it on other input", id)}
	}
	if ended != 0 && !refuses && len(names) > 0 { // what it needs is not in the copy, or it is slow: nothing that it does there says anything
		if !stoppedLate(ended, usual) {
			return []string{fmt.Sprintf("Step %d: it could not be tried on other input: alone in a copy of the project, `%s` ends with exit code %d", id, c.command, ended)}
		}
		return []string{fmt.Sprintf("Step %d: it could not be tried on other input: with the example itself it does not come to its end in a copy of the project in %.0f s", id, limit)}
	}
	for _, name := range texts {
		was, err := os.ReadFile(under(twin.Root, name))
		if err != nil || !twin.Holds(under(twin.Root, name)) {
			whole = false
			continue
		}
		tries := variations(string(was))
		if len(was) > largestInput { // five runs on all of it take too long; nothing and the first line do not
			first, _, _ := strings.Cut(string(was), "\n")
			tries = []variation{{name: "empty"}, {name: onlyFirst, text: first + "\n"}}
		}
		var others []variation
		if !ruleOff("one-line") {
			others = otherLines(string(was))
		}
		if len(others) > 0 { // right after the empty file, and without the "first line", which is the text itself
			tries = slices.Concat([]variation{{name: "empty"}}, others, slices.DeleteFunc(variations(string(was)), func(v variation) bool { return v.text == "" }))
		}
		bare, guarded, firstOnly, probed := false, false, false, 0
		for _, v := range tries {
			if time.Now().After(until) {
				whole, late = false, true
				break
			}
			if anew(); os.WriteFile(under(twin.Root, name), []byte(v.text), 0o666) != nil {
				break
			}
			code, said := twin.Run(command, limit, false)
			if stoppedLate(code, said) && w.cfg.Over(0) { // not by its own limit
				whole, late = false, true
				break
			}
			if w.scriptOf(c.command) == "" || stillHas(under(twin.Root, name), v.text) {
				tried++
				if v.probe {
					probed++
				}
				switch alike := said == usual && py.Strip(said) != ""; {
				case alike:
					same++
					firstOnly = firstOnly || v.name == onlyFirst
				case v.text == "" && len(others) > 0:
					bare = true
				case v.text == "":
					guarded = true
				}
			}
			if m := crashIn(said); code != 0 && m != "" && !v.probe {
				saw = append(saw, fmt.Sprintf("Step %d: %s %s: it crashes: %s", id, name, v.name, py.Head(m, 200)))
				if v.text == "" && ofEmpty.MatchString(w.state.Goal) && !ruleOff("empty-said") {
					w.state.EmptyBreaks = append(w.state.EmptyBreaks, name)
				}
			} else if stoppedLate(code, said) && !v.probe {
				saw = append(saw, fmt.Sprintf("Step %d: %s %s: it did not end in %.0f s", id, name, v.name, limit))
			}
		}
		_ = os.WriteFile(under(twin.Root, name), was, 0o666)
		// that the empty file gives another answer is no more than for the first line alone, below
		if bare && probed == len(others) && !answersInItsWords(w.state.Goal, usual) {
			same++
		}
		// A program that prints a typed answer when there is anything at all in the file is no better than one that never looks: when it prints the
		// same for the first line alone, the empty file does not count. Each text has its own: a program of two files may ask of both.
		if guarded && firstOnly {
			same++
		}
	}
	// A program that lists the names in a folder prints the same whatever is in the files: one more file is another input.
	for _, name := range names {
		at := under(twin.Root, name)
		if held := keepIf(texts, func(file string) bool { return strings.HasPrefix(file, filepath.Clean(name)+"/") }); isFolder(at) && len(held) > 0 && !time.Now().After(until) {
			anew()
			more := under(twin.Root, filepath.Join(filepath.Dir(held[0]), "one-more"+filepath.Ext(held[0])))
			if text, err := os.ReadFile(under(twin.Root, held[0])); err == nil && os.WriteFile(more, text, 0o666) == nil {
				if _, said := twin.Run(command, limit, false); said == usual && py.Strip(said) != "" {
					same++
				}
				tried++
				os.Remove(more)
			}
		}
	}
	// Before that is said of it, the texts say something else. Only another answer counts: nothing printed, or a crash, can come from a typed one too.
	follows := func() bool {
		if ruleOff("other-lines") {
			return false
		}
		programs := ""
		for _, name := range w.programs() {
			text, _ := readStrict(under(w.space.Root, name))
			programs += text + "\n"
		}
		for _, name := range texts {
			path := under(twin.Root, name)
			was, err := os.ReadFile(path)
			if err != nil || !twin.Holds(path) {
				continue
			}
			for _, text := range otherTexts(string(was), usual, programs) {
				if anew(); time.Now().After(until) || os.WriteFile(path, []byte(text), 0o666) != nil {
					break
				}
				code, said := twin.Run(command, limit, false)
				if py.Strip(said) != "" && said != usual && crashIn(said) == "" && !stoppedLate(code, said) && wrote(twin, c, check) && (w.scriptOf(c.command) == "" || stillHas(path, text)) {
					return true
				}
			}
			_ = os.WriteFile(path, was, 0o666)
		}
		return false
	}
	if tried > 1 && same >= tried && !(refuses && w.showsAnswer()) && (whole || len(texts) == len(names)) && !ruleOff("uses-input") && !follows() { // "ok" for all of them may be right; that it is, the example does not show
		w.state.SameAlways = names
		saw = append(saw, fmt.Sprintf("Step %d: whatever is in %s, the program prints the same", id, strings.Join(names, " and ")))
	}
	if tried > 0 && len(saw) == 0 {
		saw = append(saw, fmt.Sprintf("Step %d: %d variations of what goes in (empty, one line only, a line twice and the like): no crash", id, tried))
	}
	if late { // P687: a short list of variations looked like all of them
		saw = append(saw, fmt.Sprintf("Step %d: not all variations of what goes in were tried: there was no time for the others", id))
	}
	return saw
}

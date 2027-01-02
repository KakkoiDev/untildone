package worker

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// Which files a step is about.

// named lists the files the step itself talks about: those still missing, else those it may change.
func (w *Worker) named(step *task.Step) []string {
	if missing := w.missing(step); len(missing) > 0 {
		return missing
	}
	// The person says "put it into a function of main.blood, and test that" about a step that writes the tests: both files are to be
	// changed. Offered only the tests, the model was told that and could not do it.
	if told := keepIf(w.spoken(step.Said), w.exists); len(told) > 0 {
		return unique(append(told, w.spoken(step.Text)...))
	}
	names := w.ofStep(step)
	// "Write demo.py using cart.py": demo.py stays the file to work on once it exists, and cart.py is finished work
	if made := keepIf(step.Creates, func(name string) bool { return slices.Contains(names, name) }); len(made) > 0 {
		return unique(append(w.usedThere(step, made, names), made...))
	}
	return names
}

var moduleMissed = regexp.MustCompile(`(?:No module named|Cannot find module) '([^']+)'`)

// As Python and Node say it, and sh. A name without an ending is none of a program that is written here.
var programMissed = regexp.MustCompile(`(?:can't open file|Cannot find module|cannot open) '?([^'\n]+?\.\w+)'?(?::|$|\n)`)

// stillToWrite is the next program that is missing and that only has to be written: of a step that makes several, and what the check of this one starts.
//
// The rule each-file. Which action comes next has one answer then, as at the start of a step that makes one file (straightTo). A 40B model was to
// write lexer.py, tree.py, runner.py and mini.py. It was asked for the first one, which came in 13 seconds, and then what it wants to do: it read the
// task and the examples, over and over. After 77 turns in three steps there was no mini.py, which every check starts.
func (w *Worker) stillToWrite(step *task.Step) []string {
	if ruleOff("each-file") || step.Suspected || step.Aim.Gone != "" || takesAway.Search(step.Text) != nil {
		return nil
	}
	files := w.leftOut(step)
	if len(w.programsOf(step)) > 1 { // a step for one file begins with it, and then the model says what follows from the result
		files = append(append(files, w.missing(step)...), w.listed(step)...)
	}
	owing := w.owing(step)
	// In the order of the step, which puts the parts before the program that uses them; what another step left out comes last.
	named := w.spoken(step.Text)
	slices.SortStableFunc(files, func(a, b string) int { return placeIn(named, a) - placeIn(named, b) })
	return keepIf(unique(files), func(name string) bool {
		return isProgramName(name) && !w.exists(name) && !slices.ContainsFunc(owing, func(o arrival) bool { return slices.Contains(o.to, name) })
	})
}

// leftOut are the programs that the check of this step starts, and that a step before was to make and did not. Only these: a module that a later
// step makes may be written now (missed), and is not ordered.
func (w *Worker) leftOut(step *task.Step) (names []string) {
	for _, m := range programMissed.FindAllStringSubmatch(step.LastCheck, -1) {
		for _, other := range w.state.Steps {
			if other == step {
				break
			}
			names = append(names, keepIf(w.absent(w.spoken(other.Text)), func(name string) bool { return ended(other) && filepath.Base(name) == filepath.Base(m[1]) })...)
		}
	}
	return names
}

func placeIn(names []string, name string) int {
	if at := slices.Index(names, name); at >= 0 {
		return at
	}
	return len(names)
}

// programsOf are the programs that a step names and that it makes or works on.
func (w *Worker) programsOf(step *task.Step) []string {
	return keepIf(unique(w.spoken(step.Text)), func(name string) bool { return isProgramName(name) && !isTest(name) })
}

// missed is the rule missed-file: the files of other steps that are not there, and that the program of this one asks for already, as the check
// says. The site.py of a 4-file program imported pages.py, which a later step makes. Only the files of this step could be named, so for
// 5 turns the model said that it writes pages.py now, and wrote posts.py once more.
func (w *Worker) missed(step *task.Step) []string {
	if ruleOff("missed-file") {
		return nil
	}
	var wanted []string
	for _, m := range moduleMissed.FindAllStringSubmatch(step.LastCheck, -1) {
		wanted = append(wanted, filepath.Base(strings.ReplaceAll(strings.TrimSuffix(strings.TrimSuffix(m[1], ".js"), ".mjs"), ".", "/")))
	}
	if len(wanted) == 0 {
		return nil
	}
	var out []string
	for _, other := range w.state.Steps {
		if other != step {
			out = append(out, keepIf(w.absent(w.spoken(other.Text)), func(name string) bool {
				return isProgramName(name) && slices.Contains(wanted, strings.TrimSuffix(filepath.Base(name), filepath.Ext(name)))
			})...)
		}
	}
	return unique(out)
}

// stillToCome are the programs that the step names and that are not there. "Write posts.py, which reads the posts, blocks.py, which turns text
// into HTML, and site.py" plainly orders the first one only (toMake). When that was there, the two others could not be written, for as long as
// the step lasted. Nothing asks for them here: they may be written. Not when another step makes them, or when this one takes something away.
func (w *Worker) stillToCome(step *task.Step) []string {
	if takesAway.Search(step.Text) != nil {
		return nil
	}
	return keepIf(w.absent(w.spoken(step.Text)), func(name string) bool {
		return isProgramName(name) && !slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool { return s != step && slices.Contains(asksFor(s.Text), name) })
	})
}

// listed is the rule listed-files: those of them that the step orders all the same, one after the other and each with words of its own. The check
// passed without rules.py, so the step was done, and a SUCCESS did not say that a file of the task was never written.
func (w *Worker) listed(step *task.Step) []string {
	if ruleOff("listed-files") {
		return nil
	}
	names := listed(step.Text)
	return keepIf(w.stillToCome(step), func(name string) bool { return slices.Contains(names, name) })
}

// usedThere, the rule used-there: "Write rules.py and use it in library.py" names two files to change. Once rules.py was there, only that one
// counted: a 40B model was told that nothing calls it, and was asked nine times which line of rules.py is wrong. As long as nothing calls
// what the step made, the programs that it names and that are there are to be changed too, and they come first; what was changed so stays.
func (w *Worker) usedThere(step *task.Step, made, names []string) []string {
	if ruleOff("used-there") || step.Check == "" {
		return nil
	}
	others := keepIf(names, func(name string) bool { return !slices.Contains(made, name) && isProgramName(name) && w.exists(name) })
	if len(others) == 0 || slices.ContainsFunc(made, func(name string) bool { return w.idle(step, name) }) {
		return others
	}
	return keepIf(others, func(name string) bool { return slices.Contains(step.Touched, name) })
}

// idle: nothing uses this program of the step. The check does not name it, and no other program of the project has its name in it, or the
// last check said that nothing calls what is in it.
func (w *Worker) idle(step *task.Step, name string) bool {
	if !isProgramName(name) || !w.exists(name) {
		return false
	}
	if strings.Contains(step.LastCheck, "\n"+name+" defines ") && strings.Contains(step.LastCheck, nothingCalls+name+" itself") {
		return true
	}
	word := usesProgram(name)
	if word.Search(step.Check) != nil {
		return false
	}
	return !slices.ContainsFunc(w.space.FilesN(300), func(path string) bool {
		rel := w.space.Rel(path)
		if rel == name || !isProgramName(rel) {
			return false
		}
		text, good := readStrict(path)
		return good && word.Search(text) != nil
	})
}

// together are the programs of this run that a step with a check works on and that use each other: those it names or has changed, and what
// was made in the same run and uses one of them or is used by it. None when it is one program alone. It is for the steps of a person, where no
// plan of untildone says what the parts of a program are; where one does, partFiles has them.
func (w *Worker) together(step *task.Step) []string {
	if step.Check == "" {
		return nil
	}
	good := func(name string) bool { return isProgramName(name) && !isTest(name) && w.exists(name) }
	texts := map[string]string{}
	for _, s := range w.state.Steps {
		for _, name := range keepIf(append(slices.Clone(s.Creates), s.Touched...), good) {
			texts[name], _ = readStrict(under(w.space.Root, name))
		}
	}
	files := keepIf(unique(append(w.named(step), step.Touched...)), func(name string) bool { _, made := texts[name]; return made })
	var out []string
	for name := range texts {
		for _, other := range files {
			if name != other && (usesProgram(name).Search(texts[other]) != nil || usesProgram(other).Search(texts[name]) != nil) {
				out = append(out, name, other)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// usesProgram finds the use of a program in a check or in another program. Of a Python file the bare word says nothing: `python3 trip.py data
// balance | diff - expected/balance.txt` asks for a command and does not use balance.py, and a list of commands in trip.py does not either.
func usesProgram(name string) *py.Regexp {
	word := `(?<!\w)` + py.Escape(strings.TrimSuffix(filepath.Base(name), filepath.Ext(name)))
	if filepath.Ext(name) != ".py" {
		return py.Compile(word + `(?!\w)`)
	}
	return py.Compile(word + `\.py(?!\w)|\b(?:import\w*|from)\b[^\n;|]*` + word + `(?!\w)|\s-m\s*(?:[\w.]+\.)?` + word + `(?!\w)`)
}

const nothingCalls = ", and nothing calls it: not "

// spoken lists the file names in a text that may be written.
func (w *Worker) spoken(text string) []string {
	return keepIf(unique(fileNames(text)), func(name string) bool { return !w.unwritable(name) })
}

// writable lists the files a write may name: the existing ones that are not part of the check, and those the step talks about.
func (w *Worker) writable(step *task.Step) []string {
	names := append(fileNames(step.Text), anyFileName.FindAll(step.Check)...)
	for _, path := range w.space.FilesN(300) {
		names = append(names, w.space.Rel(path))
	}
	return firstOf(keepIf(unique(names), func(name string) bool { return !w.unwritable(name) }), 40)
}

// unwritable: would this write be refused anyway? Then do not spend a reply on its content.
func (w *Worker) unwritable(name string) bool {
	path, err := w.space.Resolve(name)
	return err != nil || w.space.IsProtected(w.space.Rel(path))
}

func (w *Worker) exists(name string) bool { return exists(under(w.space.Root, name)) }

func (w *Worker) absent(names []string) []string {
	return keepIf(names, func(name string) bool { return !w.exists(name) })
}

// ofStep are the files that the step is about. What a person says of a finished result (`rework "..."`) names files as examples too: the address
// in `<a href="u.html">`, the input of a command. The rule said-names: of those words, a name that is not there counts only when they say to
// make it. Else u.html was the file of the step: the model was made to write it into the project, and the report warned that the step also
// passes when u.html is empty.
func (w *Worker) ofStep(step *task.Step) []string {
	names := w.spoken(step.Text)
	if !step.Added || step.Suspected || step.Waits || ruleOff("said-names") {
		return names
	}
	made := toMake(step.Text)
	return keepIf(names, func(name string) bool {
		return w.exists(name) || slices.ContainsFunc(made, func(o output) bool { return o.name == name })
	})
}

// missing is what the step asks to make and is not there. In "Make main.py stop writing debug.log" that is not debug.log.
func (w *Worker) missing(step *task.Step) []string {
	names := w.ofStep(step)
	absent, made := w.absent(names), toMake(step.Text)
	asked := keepIf(absent, func(name string) bool {
		return slices.ContainsFunc(made, func(o output) bool { return o.name == name })
	})
	if len(asked) == 0 && len(absent) == len(names) { // nothing that it names is there
		return absent
	}
	return asked
}

// notMade is what the step plainly asks to make and is not there, for a verdict. Unlike missing it never names what the step deletes or
// moves away: "Delete a.tmp" was done, and reported as FAILED for want of a.tmp (the rule required-files).
func (w *Worker) notMade(step *task.Step) []string {
	if ruleOff("required-files") {
		return nil
	}
	made := toMake(step.Text)
	whole := len(w.state.Steps) == 1 && takesAway.Search(step.Text) == nil // the step is the task: the program that it starts is what it is for
	listed := w.listed(step)
	return keepIf(w.absent(w.spoken(step.Text)), func(name string) bool {
		return (whole && w.startedBy(name) || slices.ContainsFunc(made, func(o output) bool { return o.name == name }) || slices.Contains(listed, name)) &&
			!slices.ContainsFunc(w.carried(step), func(a arrival) bool { return a.from == name }) && !w.takenLater(step, name)
	})
}

// keepIf gives the names for which it is true, never nil.
func keepIf(names []string, good func(string) bool) []string {
	out := []string{}
	for _, name := range names {
		if good(name) {
			out = append(out, name)
		}
	}
	return out
}

// readStrict reads a file that is text; false for any other.
func readStrict(path string) (string, bool) {
	if !isFile(path) { // a pipe that a command made is waited on for ever, by this worker and by every one after it
		return "", false
	}
	raw, err := os.ReadFile(path)
	if err != nil || !utf8.Valid(raw) {
		return "", false
	}
	return py.Newlines(string(raw)), true
}

// linesOf are the lines of a file, none if there is no such file.
func linesOf(path string) []string {
	if !isFile(path) {
		return nil
	}
	text, _ := py.ReadText(path)
	return py.Splitlines(text)
}

func write(path, text string) { must(os.WriteFile(path, []byte(text), 0o666)) }

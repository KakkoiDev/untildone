package worker

import (
	"fmt"
	"iter"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/actions"
	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// Planning: only when the assignment has no steps or no checks.

var (
	emptyWord = py.Compile(`\bempty\b`, py.I)
	fillsIt   = py.Compile(`\b(cop(y|ies)|mov(e|es)|put|save|collect)\b`, py.I)
	theTask   = py.Compile(`(?<![\w/.-])TASK\.md\b`)
	manyLines = py.Compile(`\|\||;|\n`)
)

func text(least, most int) *py.Object {
	return py.NewObject("type", "string", "minLength", least, "maxLength", most)
}

func oneOf(names ...string) *py.Object { return py.NewObject("type", "string", "enum", names) }

func someWords() *py.Object {
	return py.NewObject("type", "array", "items", text(2, 40), "minItems", 1, "maxItems", 2)
}

// structured gives the objects that the model answers with, one per try, until the caller is satisfied.
func (w *Worker) structured(prompt string, schema *py.Object, tries int) iter.Seq[*py.Object] {
	return w.forms(request{quiet: shortAnswer()}, prompt, schema, tries)
}

// decide asks a question whose answer the whole run hangs on: with a short thought, where the model may think (the rule brief-thought).
// Which of two example files goes in? A 40B model that had to answer at once took the one that was named first: right 47 times
// of 60, on ten tasks. Asked again it guessed again. With 256 tokens of thought it was right 28 times of 30, in 5 seconds; without
// a limit it thought for 70. A wrong answer is a check that no program can pass, or no check at all: a program that printed each
// value as its own name was "done".
func (w *Worker) decide(prompt string, schema *py.Object) iter.Seq[*py.Object] {
	if ruleOff("brief-thought") {
		return w.structured(prompt, schema, 1)
	}
	return w.forms(request{brief: true}, prompt, schema, 1)
}

func (w *Worker) forms(how request, prompt string, schema *py.Object, tries int) iter.Seq[*py.Object] {
	return func(yield func(*py.Object) bool) {
		for n := range tries {
			reply, err := llm.Reply{}, error(nil)
			for range fittings { // a prompt that did not fit was not read by anybody: that is no try
				reply, err = w.ask(request{messages: dialog("You plan work precisely. Reply with JSON only.", prompt, ""), schema: schema, quiet: how.quiet, brief: how.brief,
					temperature: min(1, 0.2+float64(0.2*float64(n))), seed: int64(n + 1)})
				if err == nil {
					break
				}
				prompt = shorter(prompt)
			}
			if err != nil {
				return
			}
			if value := actions.FirstObject(reply.Text); value.Len() > 0 && !yield(value) {
				return
			}
		}
	}
}

// shorter is a prompt of half the length. What is asked stands in its last paragraph, and stays whole: cut like any other text, the question had the
// hole in its middle.
func shorter(prompt string) string {
	most, at := py.Len(prompt)/2, strings.LastIndex(prompt, "\n\n")
	if at < 0 || py.Len(prompt[at:]) > most*3/4 {
		return clipHead(prompt, most)
	}
	return clipHead(prompt[:at], most-py.Len(prompt[at:])) + prompt[at:]
}

// part is a step of a plan: one file, what to do, the check that the harness wrote.
type part struct {
	key, do, check string
	thereOnly      bool   // the check says only that the file is there
	asked          string // the thing in the words of the task, as the model gives them
	partOf         string // the program that this one is a part of
	away           bool   // it only deletes a file
	given          string // the files of the user that the step names, one per line, when it names nothing else
}

// Plan makes 1-6 steps of a goal without steps, one per file. If the model cannot plan, or is not asked, the goal itself is the one step.
//
// The model only says which file, what to do and which words must be in it. The commands are written here: asked for shell
// commands, a 1.7B model checked `index.html` for a page it had called `tea.html`.
func (w *Worker) Plan(ask bool) {
	// "Says exactly what to put in it" asked for the program, and an 8B model wrote one, in one go, until the limit cut it in the
	// middle of a line. Of 51 sentences that it wrote in plans instead, 48 have at most 170 characters; the others say the task again.
	do, longest := "is one plain sentence that says what the file must do or hold, not the text of the file itself", 170
	if ruleOff("short-do") {
		do, longest = "says exactly what to put in it", 300
	}
	item := object(py.NewObject("asked", text(3, 80), "file", text(3, 80), "do", text(20, longest), "contains", someWords()))
	shape := object(py.NewObject("steps", py.NewObject("type", "array", "items", item, "minItems", 1, "maxItems", 6)))
	about := fmt.Sprintf("TASK\n%s\n\nFILES NOW\n%s\n\n", clipHead(w.state.Goal, 6000), w.space.Listing(40)) + w.inWhatLanguage()
	rest := "`do` " + do + ", and `contains` is one or two short words that will surely be in the finished file " +
		"and are not in it now. A file that the task only reads gets no step. No steps for planning."
	// Neither question finds everything: the first forgets the script whose result is asked for, the second a page's stylesheet. The
	// plan with more of what the task speaks of is the more complete one.
	var steps []part
	said := map[string]bool{} // both questions may name the same thing that is no step
	for _, prompt := range []string{
		about + "Which files must be written or changed to do this task? Give one step for each file, in the order to make " +
			"them, as few as possible. `asked` is the thing in the words of the task, `file` is its name, " + rest,
		about + "Go through the task from its first word to its last. For every thing it asks to make or change (a script, a " +
			"page, a result, a document, a test), give one step: `asked` is that thing in the words of the task, `file` is the " +
			"file it goes in. A script and the result it saves are two things. " + rest,
	} {
		var found []part
		if ask {
			for value := range w.forms(request{quiet: shortAnswer() && ruleOff("thought-plan"), brief: shortAnswer() && !ruleOff("thought-plan")}, prompt, shape, 2) {
				if found = w.notAPlace(w.notTheTask(w.sound(w.asTheTaskNames(planned(value.Get("steps"))), said), said), said); len(found) > 0 {
					break
				}
			}
		}
		if w.better(found, steps) {
			steps = found
		}
	}
	if ask && w.cfg.Over(0) {
		return // no answer is not the same as a model that cannot plan
	}
	if ruleOff("truth-stays") {
		for _, step := range slices.Clone(steps) {
			given := strings.Split(step.given, "\n")
			if step.given == "" {
				given = nil
			}
			if isFile(under(w.space.Root, step.key)) {
				given = []string{step.key}
			}
			if len(given) > 0 && len(steps) > 1 && !slices.ContainsFunc(given, func(name string) bool { return !w.onlyRead(name) }) { // an input is not a thing to write
				w.log("input_file", "path", strings.Join(given, ", "))
				steps = slices.DeleteFunc(steps, func(s part) bool { return s == step })
			}
		}
	} else { // which of these files cannot change is seen when the checks are made (leaveOut); the model is not asked
		for n, step := range steps {
			if step.given == "" && isFile(under(w.space.Root, step.key)) {
				steps[n].given = filepath.Clean(step.key)
			}
			steps[n] = byItsName(steps[n])
		}
	}
	if len(steps) > 0 {
		steps = append(steps, w.forgotten(steps)...)
		steps = w.takenAway(w.inUsersWords(append(steps, w.unplanned(steps)...)))
	}
	steps, program := w.partsFirst(steps)
	steps = w.nobodyAsked(steps, w.starts(steps))
	var agreed agreement
	if program != "" && ask {
		w.ownNames(steps, program)
		agreed = w.agree(keepParts(steps, program), program)
	}
	w.state.Agreed = agreed.text
	steps = w.examplesLast(testsLast(steps))
	parts := len(keepParts(steps, program)) // what stands behind the program is no part of it: the example of the program says nothing of a run.sh
	for n := range steps {
		if check := runsTests(steps[n].key); check != "" {
			steps[n].check = check
		} else if n < parts && steps[n].given == "" && isProgramName(steps[n].key) {
			steps[n].check, steps[n].thereOnly, steps[n].partOf = itReads(steps[n].key)+agreed.defines(steps[n].key), true, program
		} else if isProgramName(steps[n].key) {
			steps[n].check = "" // MakeCheck asks for a command that runs it
		} else if !ruleOff("honest-words") {
			steps[n].check, steps[n].thereOnly = w.isThere(steps[n]), true
		}
	}
	names := []string{}
	for _, step := range steps {
		names = append(names, step.do)
	}
	fallback := len(steps) == 0
	if fallback {
		steps = []part{{do: w.state.Goal}}
	}
	for n, step := range steps {
		check, source := step.check, "model"
		if step.thereOnly {
			source = "file"
		}
		if check == "" || w.onlyMentions(check) != "" || w.judge(check) != "" {
			check, source = "", ""
		}
		w.store.AddStep(n+1, step.do, check, source)
		w.state.Steps[n].PartOf, w.state.Steps[n].Away = step.partOf, step.away
		if step.given != "" && !ruleOff("truth-stays") {
			w.state.Steps[n].Given = strings.Split(step.given, "\n")
		}
	}
	w.log("plan", "steps", names, "fallback", fallback)
	w.save()
}

// isThere is the check of a planned step whose text does not say plainly that it makes its file ("python3 count.py > out.txt"): that
// the file is there. "" when the text says it (makes finds it, MakeCheck asks nothing), and when there is nothing to wait for.
//
// The words that the plan says will be in the file are not looked for. They are a guess, and a guess is no truth to measure a file
// with: in 13 runs of an 8B model, none of the 27 checks from words told a right file from a wrong one. A right stats.txt failed
// because "access.log" was not in it. 16 passed: 7 because untildone itself had put a line with the word into the file, 2 in another
// version that it had drawn, 2 because the model gave in and added the word, and 5 at once, for wrong programs and spoiled files too.
// Words of the task are no better: a right total.txt holds a number, not "total" and "sales".
func (w *Worker) isThere(step part) string {
	if step.key == step.do || w.exists(step.key) || w.unwritable(step.key) || len(toMake(step.do)) > 0 || len(fileNames(step.key)) > 1 {
		return ""
	}
	if emptyWord.Search(step.do) != nil {
		return "test -e " + py.Quote(step.key)
	}
	return itReads(step.key)
}

// sound leaves out the steps of a plan whose file is no file, and marks those that name files of the user. Six apps planned by
// an 8B model had "Write prices.in" (the example it was given, in examples/), "Write data/orders.csv, data/orders.json", "Write
// find command", "Write output file" and "Write FILES NOW" (a heading of the question) among their steps; each cost its turns and
// came to nothing, and because the plan with more new files is taken for the more complete one, such a plan was preferred.
//
// A file of the user is not left out here: whether there is anything to do for it is seen when the checks are made (leaveOut).
// "Fix index.html and index.css" names two files of the user too.
// notTheTask leaves out a step for the file that holds the task. That file lies in the project, so the model sees it among the
// files, and an 8B model planned "Write TASK.md: read the source markdown file" in one app and "Write task.md" with five orders in
// another, each with a check of its own. Which file the task is, the harness knows without asking. A task that speaks of the file
// by its name means it, and keeps the step.
func (w *Worker) notTheTask(steps []part, said map[string]bool) (out []part) {
	if ruleOff("not-the-task") || theTask.Search(w.state.Goal) != nil {
		return steps
	}
	for _, step := range steps {
		if step.key != step.do && strings.EqualFold(filepath.Clean(step.key), "TASK.md") {
			if !said[step.key] {
				said[step.key] = true
				w.log("not_a_file", "name", step.key)
			}
			continue
		}
		out = append(out, step)
	}
	return out
}

// notAPlace, the rule plan-places, leaves out a step for a file whose name is a place in a command of the task: with "`python3 site.py SOURCE
// TARGET` writes the pages into the folder TARGET", a plan had the steps TARGET/NAME.html and TARGET/index.html. They were written, beside the
// program that makes the real ones, nothing could test them, and a right program was UNPROVEN. A file that the task orders by this name, or a
// folder of this name that is there, is meant as it is written.
func (w *Worker) notAPlace(steps []part, said map[string]bool) (out []part) {
	if ruleOff("plan-places") {
		return steps
	}
	places := map[string]bool{}
	for _, m := range inBackticks.FindAllStringSubmatch(w.state.Goal, -1) {
		words := strings.Fields(m[1])
		if at := slices.IndexFunc(words, isProgramName); at >= 0 {
			for _, word := range keepIf(words[at+1:], placeholder.MatchString) {
				places[strings.Trim(word, "<[]>.")] = true
			}
		}
	}
	for _, step := range steps {
		first, _, inside := strings.Cut(step.key, "/")
		if !inside {
			first = strings.TrimSuffix(first, filepath.Ext(first))
		}
		if step.key == step.do || !places[first] && !places[step.key] || w.exists(step.key) || inside && w.exists(first) || w.toBeWritten(step.key) {
			out = append(out, step)
		} else if !said[step.key] {
			said[step.key] = true
			w.log("not_a_file", "name", step.key)
		}
	}
	return out
}

func (w *Worker) sound(steps []part, said map[string]bool) (out []part) {
	if ruleOff("sound-plan") {
		return steps
	}
	twin := map[string]bool{}
	for _, names := range w.twins() {
		twin[names[0]], twin[names[1]] = true, true
	}
	for _, step := range steps {
		if step.key == step.do { // a step without a file
			out = append(out, step)
			continue
		}
		// One name, or a list of names. "my notes.txt" is one name; "a.csv, Makefile" and "prices.in prices.out" are lists.
		names := []string{step.key}
		if list := strings.Split(step.key, ","); len(list) > 1 {
			names = nil
			for _, name := range list {
				if name = py.Strip(name); name != "" {
					names = append(names, name)
				}
			}
		} else if list := strings.Fields(step.key); !w.exists(step.key) && len(list) > 1 &&
			!slices.ContainsFunc(list, func(name string) bool { return hasEnding.Search(name) == nil }) {
			names = list
		}
		var there []string
		for _, name := range names {
			name = filepath.Clean(name)
			// examples/prices.in, named without its folder. Only for the example files: index.html, asked for at the top, is
			// not the docs/index.html that happens to be there, and "is docs/index.html only read?" would take its step away.
			if found := w.theOneCalled(name); found != "" && twin[found] {
				name = found
			}
			if isFile(under(w.space.Root, name)) || !ruleOff("said-pair") && w.isOfPerson(name) && w.calledExample(name, name) {
				there = append(there, name)
			}
		}
		// Words that say what a thing is, where its name was asked: no word of it has an ending, and no such file is there.
		words := strings.Fields(step.key)
		switch {
		case len(names) == 1 && len(words) > 1 && !w.exists(step.key) && !slices.ContainsFunc(words, func(word string) bool { return hasEnding.Search(word) != nil }):
			if !said[step.key] {
				said[step.key] = true
				w.log("not_a_file", "name", step.key)
			}
		case len(there) == len(names):
			step.given = strings.Join(there, "\n")
			out = append(out, step)
		default:
			out = append(out, step)
		}
	}
	return out
}

var hasEnding = py.Compile(`\.\w{1,8}$`)

// theOneCalled is the file of the user that has this name in some folder, if there is exactly one and none here.
func (w *Worker) theOneCalled(name string) string {
	if w.exists(name) || strings.Contains(name, "/") {
		return ""
	}
	var found []string
	for _, path := range w.space.FilesN(300) {
		if filepath.Base(path) == name {
			found = append(found, w.space.Rel(path))
		}
	}
	if len(found) != 1 {
		return ""
	}
	return found[0]
}

func (w *Worker) newFiles(steps []part) int {
	count := 0
	for _, step := range steps {
		if !isFile(under(w.space.Root, step.key)) {
			count++
		}
	}
	return count
}

// planned reads the steps of a plan; the same file twice is one step. A server without schemas may give anything: plain sentences
// count, what is no list does not.
func planned(rows any) []part {
	var steps []part
	list, _ := rows.([]any)
	for _, one := range list {
		row, _ := one.(*py.Object)
		if sentence, is := one.(string); is {
			row = py.NewObject("do", sentence)
		}
		do := words(row.Get("do"))
		if do == "" {
			continue
		}
		name := bareName(strings.TrimLeft(words(row.Get("file")), "/"))
		if name != "" {
			name = filepath.Clean(name) // "./a.py" and "a.py" are one file, and get one step
		}
		if !strings.Contains(do, name) {
			do = fmt.Sprintf("Write %s: %s", name, do)
		}
		key := name
		if name == "" {
			key = do
		}
		new := part{key: key, do: do, check: contains(name, row.Get("contains")), asked: words(row.Get("asked"))}
		at := slices.IndexFunc(steps, func(s part) bool { return s.key == key })
		switch {
		case at < 0:
			steps = append(steps, new)
		case name == "":
			steps[at] = new
		case !strings.Contains(steps[at].do, do):
			steps[at].do += "\nAlso: " + do
		}
	}
	return steps
}

// asTheTaskNames, the rule name-as-told, gives a planned file the name that the task has for it: src/calc.py for a "calc.py", README.md for a "Readme.md".
// The step for src/calc.py came as well, from the words of the task, so the program was written twice, once in a place that nobody had asked
// for, and the first one was a "part" of the second. Only for a file that the task orders or starts and that is not there yet: "like old/index.html"
// and "writes out/index.html" are not the index.html of a plan. Not when the task says the name as it is, or has two files of that name.
func (w *Worker) asTheTaskNames(steps []part) (out []part) {
	if ruleOff("name-as-told") {
		return steps
	}
	told := unique(fileNames(w.state.Goal))
	for _, step := range steps {
		if step.key != step.do && !w.exists(step.key) && !slices.Contains(told, step.key) {
			meant := keepIf(told, func(name string) bool {
				return strings.EqualFold(name, step.key) || !strings.Contains(step.key, "/") && strings.EqualFold(filepath.Base(name), step.key)
			})
			if len(meant) == 1 && !w.exists(meant[0]) && (w.toBeWritten(meant[0]) || w.startedBy(meant[0])) {
				alone := py.Compile(`(?<![\w./-])` + py.Escape(step.key) + `(?![\w/-]|\.\w)`)
				step.do = alone.Sub(meant[0], step.do)
				w.log("renamed", "from", step.key, "to", meant[0])
				step.key = meant[0]
			}
		}
		if at := slices.IndexFunc(out, func(s part) bool { return s.key == step.key }); at >= 0 {
			if !strings.Contains(out[at].do, step.do) {
				out[at].do += "\nAlso: " + step.do
			}
			continue
		}
		out = append(out, step)
	}
	return out
}

// words is a value that should be text; "" for null, 0, [].
func words(value any) string {
	if !py.Truthy(value) {
		return ""
	}
	return py.Strip(py.Str(value))
}

// onlyRead: is this existing file just an input? Asked in two ways; one "change" is enough to keep its step. Only without the rule
// truth-stays: of 48 answers of an 8B model for each question, the first was "read" 45 times and the second "change" 43 times,
// whatever the task said of the file.
func (w *Worker) onlyRead(name string) bool {
	shape := object(py.NewObject("answer", oneOf("change", "read")))
	about := fmt.Sprintf("TASK\n%s\n\nThe file %s exists already. ", clipHead(w.state.Goal, 3000), name)
	for _, question := range []string{
		fmt.Sprintf("Does the task ask to change what is in %s, or only to read it and write the result somewhere else? Answer change or read.", name),
		fmt.Sprintf("When the task is done, must %s be different from now (change), or exactly the same as now (read)?", name),
	} {
		answer := ""
		for value := range w.structured(about+question, shape, 1) {
			answer = value.String("answer")
		}
		if answer != "read" {
			return false
		}
	}
	return true
}

// longestAsked is how much of a step is put into a question outside the conversation, as much as of the task there. A step can be the
// whole task, when there are no steps and no plan came: whole, it was 35,000 characters for a window of 8,192 tokens.
const longestAsked = 3000

// MakeCheck gives a step a check. One that the model proposes counts only if it runs and fails now: one that already passes proves
// nothing.
func (w *Worker) MakeCheck(step *task.Step) {
	if check := w.failFirst(step); check != "" {
		w.settleCheck(step, check, "model")
		return
	}
	// What the step asks for by name is required by the harness, whatever the model proposes: a 1.7B model asked to write the.py that
	// counts words in story.txt proposed `test ! -e story.txt`, and then deleted the story.
	for _, propose := range []func(*task.Step) string{w.testCheck, w.savedCheck, w.exampleCheck} {
		check := propose(step)
		if check == "" || slices.Contains(step.RejectedChecks, check) {
			continue
		}
		reason := w.useless(step, check)
		w.log("check_proposed", "step", step.ID, "check", check, "rejected", reason)
		if reason == "" {
			w.guard(check)
			w.settleCheck(step, check, "model")
			return
		}
		step.RejectedChecks = append(step.RejectedChecks, check)
	}
	made, needs := w.makes(step)
	another := step.Another && !ruleOff("another-check")
	defer func() { step.Another = false; w.save() }()
	if needs != "" && (len(step.RejectedChecks) > 0 && !another || made == "") { // its own words failed for a whole round, or there are no words to look for
		w.settleCheck(step, needs, "file")
		return
	}
	guess := ruleOff("honest-words")
	if !guess && made != "" && w.programOf(step, made) == "" { // a text: nothing can be run, and what will be in it is a guess (isThere)
		w.settleCheck(step, strings.Replace(needs, "test -s "+py.Quote(made), itReads(made), 1), "file")
		return
	}
	file := text(3, 80)
	if made != "" {
		file = oneOf(made)
	} else if have := w.named(step); len(have) > 0 {
		file = oneOf(have...)
	}
	aProgram := w.programOf(step, made)
	if aProgram != "" {
		file = oneOf(aProgram)
	}
	easy := object(py.NewObject("file", file, "contains", someWords()))
	hard := object(py.NewObject("file", text(3, 80), "check", text(3, 300)))
	about := fmt.Sprintf("TASK\n%s\n\nSTEP\n%s\n\nFILES NOW\n%s\n\n", clipHead(w.state.Goal, 3000), clipHead(step.Text, longestAsked), w.space.Listing(40))
	if told := personSays(step); told != "" {
		about += told + "\n\n"
	}
	if aProgram != "" {
		hard = object(py.NewObject("file", file, "check", text(3, 300)))
		about += w.examples()
	}
	step.Asked++ // saved first, for the same reason as in Run
	w.save()
	if step.Asked <= 3 {
		byWords := func() bool {
			return guess && w.propose(step, made, needs, about+"Which file does this step write or change, and which one or two short words will surely be in it when the step "+
				"is done, and are not in it now?", easy, 2)
		}
		byCommand := func() bool {
			return w.propose(step, made, needs, about+"Write one shell command that exits 0 only when this step is done, and fails now. Name the main file the step "+
				"produces or changes. The command must only look at or run the result, never create it. Run a program with what is in FILES NOW, and look for "+
				"a word that must come out. Examples: "+w.checkExamples(step), hard, 4)
		}
		if aProgram != "" && w.workedOut(step, made, needs, about, aProgram) {
			return
		}
		first, then := byWords, byCommand
		if aProgram != "" { // words prove little there: an 8B model damaged a good program again and again to get "tesseract integration" into it
			first, then = byCommand, byWords
			if !w.exists(aProgram) {
				// That a program can be read is what the harness looks for when nothing better is known, not a check of the
				// model: an 8B model's twins.sh, which printed nothing right, ended with exit code 0, "every check passed".
				from := "file"
				if ruleOff("compiles-is-weak") {
					from = "model"
				}
				then = func() bool { return w.take(step, made, needs, itReads(aProgram), from) }
			}
		}
		if first() || then() {
			return
		}
	}
	if w.cfg.Over(0) { // it was not asked everything
		step.Asked--
		return
	}
	if made := w.madeBefore(step.Text); needs == "" && len(made) > 0 {
		for _, name := range made {
			needs = strings.TrimPrefix(needs+" && test -s "+py.Quote(name), " && ")
		}
	}
	if needs != "" {
		w.settleCheck(step, needs, "file")
	} else {
		w.settleCheck(step, "", "none")
	}
}

// propose asks for a check and settles it if one is usable.
func (w *Worker) propose(step *task.Step, made, needs, prompt string, shape *py.Object, tries int) bool {
	for _, check := range lastOf(step.RejectedChecks, 4) {
		prompt += "\nNot this one: " + check
	}
	for value := range w.structured(prompt, shape, tries) {
		check := strings.Trim(words(value.Get("check")), "`")
		if check == "" {
			check = contains(bareName(words(value.Get("file"))), value.Get("contains"))
		}
		if w.take(step, made, needs, check, "model") {
			return true
		}
	}
	return false
}

// take settles a proposed check if it is usable.
func (w *Worker) take(step *task.Step, made, needs, check, from string) bool {
	check, tooEarly := w.beforeTheTests(step, ownStatus(check))
	if tooEarly == "" {
		check, tooEarly = w.beforeTheFile(step, check)
	}
	reason := w.useless(step, check)
	if tooEarly != "" {
		reason = tooEarly
	}
	if reason == "" && step.Another && !ruleOff("another-check") && slices.Contains(step.RejectedChecks, check) {
		reason = "it was dropped before" // told not to propose it again, a 40B model did so in two runs of two, and it was taken
	}
	if reason == "" && step.Another && !ruleOff("another-check") { // else a new round is a success as soon as the model thinks of an easier check
		if code, _ := w.space.Prove(check, w.cfg.CheckTimeout, false); code == 0 {
			reason = alreadyPasses
		}
	}
	w.log("check_proposed", "step", step.ID, "check", check, "rejected", reason)
	if reason != "" {
		step.RejectedChecks = append(step.RejectedChecks, check)
		return false
	}
	if needs != "" && (!strings.Contains(check, made) || strings.Contains(needs, " && ")) {
		if manyLines.Search(check) != nil {
			check = "( " + check + " )"
		}
		check = needs + " && " + check
	}
	w.settleCheck(step, check, from)
	return true
}

// wholeSource: the check compares all that stands in the program with a text. Asked for a program whose first line is given, a 40B model
// proposed `test "$(cat main.blood)" = "namespace roman" && blood run -- 1 | grep -q I`. Nothing passes that, and to get nearer to
// it the model wrote its program over with that one line.
func wholeSource(check, program string) bool {
	name := `(?:\./)?` + py.Literal(program)
	return regexp.MustCompile(`\$\(\s*(?:cat\s+|<\s*)[\\"']*`+name+`[\\"']*(?:\s+2>\s*/dev/null)?\s*\)[\\"']*\s*==?\s`).MatchString(check) ||
		regexp.MustCompile(`\s==?\s+[\\"']*\$\(\s*(?:cat\s+|<\s*)[\\"']*`+name+`[\\"')\s]`).MatchString(check)
}

// useless says why a proposed check is not taken.
func (w *Worker) useless(step *task.Step, check string) string {
	if check == "" {
		return "it says nothing"
	}
	if name := w.saidProgram(step); name != "" && check == w.saidCheck(name) { // the words of the person; only whether it can run is seen
		if why := w.judge(check); !strings.HasPrefix(why, "it changes files") { // a script of theirs may make its database
			return why
		}
		return ""
	}
	if place := goesElsewhere(check, w.space.Root, w.state.Goal+"\n"+w.asked()); place != "" && !ruleOff("stays-here") { // before it is run: it would run there
		return "it goes into " + place + ", and what is tried there is not the project; run it here, without cd"
	}
	for _, name := range wantsGone(check, w.space.Root) {
		if !mayGo(step.Text, name) {
			return fmt.Sprintf("it wants %s gone, and the step does not ask for that", name)
		}
	}
	if name := w.onlyMentions(check); name != "" {
		return "that a program mentions " + name + " does not show that it works; run it"
	}
	if name := wayAround(check); name != "" && !ruleOff("no-way-around") {
		return "what stands after || passes for any " + name + " that looks so, whatever it does; leave that out"
	}
	if name := w.notYetThere(step, check); name != "" {
		return fmt.Sprintf("%s is not there, and this step does not make it", name)
	}
	if name := w.programOf(step, ""); name != "" && !strings.Contains(check, strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))) && !w.runsPackage(name, check) && !w.startsWhatStarts(name, check) && !w.runsItsTests(name, check) {
		return "it says nothing of " + name
	}
	if onlySearches.Fullmatch(check) != nil && w.programOf(step, "") != "" && !w.exists(w.programOf(step, "")) {
		return "it only looks for words in the program; run it"
	}
	if name := w.programOf(step, ""); name != "" && !ruleOff("whole-source") && wholeSource(check, name) {
		return "it wants " + name + " to be one fixed text, and a program can be written in many ways; run it"
	}
	if theTask.Search(check) != nil && !strings.Contains(step.Text, "TASK.md") {
		return "it looks at the assignment, not at the work"
	}
	if name := w.invented(check); name != "" {
		return "it looks at " + name + ", which is not there and which nobody asked for"
	}
	why := w.judge(check)
	if why == alreadyPasses && slices.ContainsFunc(w.madeBefore(step.Text), func(name string) bool { return strings.Contains(check, name) }) {
		return ""
	}
	return why
}

// guard freezes the answers that a check compares with. A program that writes note.txt next to note.png would make its own truth.
func (w *Worker) guard(check string) {
	w.keep(answersIn(check))
	w.keepInputs(comparisons(check))
}

// keepInputs protects what goes into a comparison. With another input the answer is no longer the right one: a model that could not swap two
// words wrote the swapped words into the input, its program printed them as they were, and the run said SUCCESS.
func (w *Worker) keepInputs(found []compared) {
	if ruleOff("own-answers") {
		return
	}
	stays := func(name string) bool { return !w.ordered(name) && !w.toWrite(name) && !w.toChange(name) }
	for _, c := range found {
		names, texts := w.goesInto(c.command) // a folder that goes in: the texts in it
		w.keep(keepIf(texts, func(text string) bool {
			return stays(text) && !slices.ContainsFunc(names, func(name string) bool { return strings.HasPrefix(text, filepath.Clean(name)+"/") && !stays(name) })
		}))
	}
}

// keep protects files of the person from now on.
func (w *Worker) keep(names []string) {
	var here []string
	for _, name := range names {
		// A check may name a file of the project by its full name: `COMMAND | diff - /home/ann/work/want.txt`. Every worker died of that at once, and the
		// run started workers until its time was over.
		name = strings.TrimPrefix(name, strings.TrimSuffix(w.space.Root, "/")+"/")
		if filepath.IsLocal(name) {
			here = append(here, filepath.Clean(name))
		}
	}
	names = here
	names = w.filesOf(names)
	if len(names) > 0 && w.store != nil && exists(filepath.Join(w.store.Dir, "protected", "list.json")) {
		w.protectAlso(names)
	}
}

// protectAlso freezes these files as they are now, and notes them for the next run: at the end of this one all files are free again, and
// the model wrote the answer of an example anew when a run was continued.
func (w *Worker) protectAlso(names []string) {
	must(w.space.ProtectAlso(filepath.Join(w.store.Dir, "protected"), names))
	if all := unique(append(slices.Clone(w.state.Guarded), names...)); len(all) > len(w.state.Guarded) {
		w.state.Guarded = all
		w.save()
	}
}

func (w *Worker) settleCheck(step *task.Step, check, source string) {
	if check != "" && check != step.Check { // how far another check came says nothing about this one
		step.Best, step.Record, step.Reached, step.Far = nil, nil, nil, ""
	}
	step.Check, step.CheckFrom = check, source
	if check != "" {
		step.Asked = 0
	}
	w.save()
}

// makes gives the first thing the step says to make that is not there yet, and the command that proves that all of them are. A folder,
// or files to delete: no file name.
func (w *Worker) makes(step *task.Step) (string, string) {
	var order []string
	mayBeEmpty := map[string]bool{}
	for _, o := range toMake(step.Text) {
		mayBeEmpty[o.name] = o.empty
		order = append(order, o.name)
	}
	made, needs, empty := "", []string{}, emptyWord.Search(step.Text) != nil
	for _, name := range unique(order) {
		if w.exists(name) && !slices.Contains(step.Creates, name) || w.unwritable(name) {
			continue
		}
		if made == "" {
			made = name
		}
		if empty || mayBeEmpty[name] {
			needs = append(needs, "test -e "+py.Quote(name))
		} else {
			needs = append(needs, "test -s "+py.Quote(name))
		}
	}
	for _, name := range toDelete(step.Text) {
		needs = append(needs, "test ! -e "+py.Quote(name))
	}
	if len(needs) > 0 {
		return made, strings.Join(needs, " && ")
	}
	folder := toFolder(step.Text)
	if folder == "" || step.Folder != folder && w.exists(folder) {
		return "", ""
	}
	step.Folder = folder // still the thing to make once it exists
	if fillsIt.Search(step.Text) != nil && !empty {
		return "", fmt.Sprintf(`test -n "$(ls %s/)"`, py.Quote(folder))
	}
	return "", "test -d " + py.Quote(folder)
}

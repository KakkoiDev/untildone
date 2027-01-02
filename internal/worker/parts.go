package worker

import (
	"fmt"
	"github.com/KakkoiDev/untildone/internal/actions"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule parts-first. A task that wants "each part in a file of its own" was planned as mini.py, lexer.py, parser.py, evaluator.py, in
// this order. The first step had the examples of the person as its check, which nothing can pass before the parts are there, so a 40B
// model wrote the whole program into mini.py, again and again, for as long as it was let. Now the program that the task starts comes
// behind its parts. A part is done when its language can read it. The step of the program proves them all: it is compared with the
// examples, and a part may be changed in it. In each of these steps the model sees what the parts are, and which of them are there.

// asPython3: people write `python calc.py` as often as `python3 calc.py`, and mean the same. With the first one a plan without calc.py was
// worked through to SUCCESS, and there was no calc.py.
func asPython3(command string) string { return pythonOnly.ReplaceAllString(command, "python3 ") }

// startedBy: the task shows a command that starts this program. A file of tests is none: it does not put parts together.
func (w *Worker) startedBy(name string) bool {
	runner := runnerOf(name)
	if runner == "" || isTest(name) {
		return false
	}
	for _, m := range inBackticks.FindAllStringSubmatch(w.state.Goal, -1) {
		if strings.HasPrefix(asPython3(m[1]), runner+" ") && slices.ContainsFunc(strings.Fields(m[1]), func(word string) bool { return strings.TrimPrefix(word, "./") == name }) {
			return true
		}
	}
	return false
}

// unplanned is a step for each program that the task shows a command for, is not there, and has no step (the rule started-program). "`python3
// calc.py 2+3` prints 5" orders no file by any verb, and a plan of lexer.py and parser.py alone made both parts and no calculator.
func (w *Worker) unplanned(steps []part) (more []part) {
	if ruleOff("started-program") {
		return nil
	}
	for _, m := range inBackticks.FindAllStringSubmatch(w.state.Goal, -1) {
		fields := strings.Fields(m[1])
		at := 1 // what follows "python3", or "blood run"
		if strings.HasPrefix(m[1], bloodStart+" ") {
			at = 2
		}
		if len(fields) <= at {
			continue
		}
		name := filepath.Clean(strings.TrimPrefix(fields[at], "./"))
		has := func(s part) bool {
			return s.key != s.do && slices.ContainsFunc(fileNames(s.key), func(key string) bool { return filepath.Base(key) == filepath.Base(name) })
		}
		if isProgramName(name) && w.startedBy(name) && !w.exists(name) && !w.unwritable(name) && len(more) < 6 && !slices.ContainsFunc(steps, has) && !slices.ContainsFunc(more, has) {
			w.log("unplanned", "name", name)
			more = append(more, part{key: name, do: "Write " + name + ": the program that the task starts"})
		}
	}
	return more
}

// partsFirst puts the program that the task starts behind the other programs of the plan. program: "" when nothing was moved or need be.
func (w *Worker) partsFirst(steps []part) (ordered []part, program string) {
	if ruleOff("parts-first") {
		return steps, ""
	}
	var parts, others []part
	var main *part
	for n, s := range steps {
		if s.given == "" && w.startedBy(s.key) {
			if main != nil {
				return steps, "" // two programs: neither is a part of the other
			}
			main = &steps[n]
		}
	}
	if main == nil {
		return steps, ""
	}
	for _, s := range steps {
		switch { // a script in another language, or the example.sh of the person, is no part, and does not stand in the way of the others
		case s.key == main.key:
		case s.given == "" && isProgramName(s.key) && !isTest(s.key) && filepath.Ext(s.key) == filepath.Ext(main.key):
			parts = append(parts, s)
		default:
			others = append(others, s)
		}
	}
	if len(parts) == 0 {
		return steps, ""
	}
	return slices.Concat(parts, []part{*main}, others), main.key
}

// starts is the program among the steps that the task starts, "" when there is none.
func (w *Worker) starts(steps []part) string {
	if at := slices.IndexFunc(steps, func(s part) bool { return s.given == "" && w.startedBy(s.key) }); at >= 0 {
		return steps[at].key
	}
	return ""
}

// nobodyAsked leaves out the steps for a database that the task does not name, when the plan has a program (the rule unasked-data). "Keeps everything
// in the database FILE, which it makes when it is not there" became a step "Write library.db": a file that nobody can test, so that a run
// whose program passed the example ended as unproven. What a program keeps, it makes itself.
func (w *Worker) nobodyAsked(steps []part, program string) []part {
	if ruleOff("unasked-data") || program == "" {
		return steps
	}
	return slices.DeleteFunc(slices.Clone(steps), func(s part) bool {
		data := s.given == "" && s.key != s.do && slices.Contains([]string{".db", ".db3", ".sqlite", ".sqlite3"}, strings.ToLower(filepath.Ext(s.key))) && !w.exists(s.key) && !strings.Contains(w.state.Goal, filepath.Base(s.key))
		if data {
			w.log("not_asked", "name", s.key)
		}
		return data
	})
}

// keepParts are the parts among the steps of a plan that partsFirst has put in order: what stands before the program.
func keepParts(steps []part, program string) []part {
	return steps[:max(0, slices.IndexFunc(steps, func(s part) bool { return s.key == program }))]
}

// partsOf are the steps for the parts of the program that this step makes or is a part of, and the step of the program itself.
func (w *Worker) partsOf(step *task.Step) (parts []*task.Step, program *task.Step) {
	for _, s := range w.state.Steps {
		if s.PartOf != "" {
			parts = append(parts, s)
		} else if len(parts) > 0 && program == nil {
			program = s // it stands right behind them
		}
	}
	if program == nil || step != program && step.PartOf == "" {
		return nil, nil
	}
	return parts, program
}

// partsSaid tells the model of a step which parts the program has.
func (w *Worker) partsSaid(step *task.Step) string {
	parts, program := w.partsOf(step)
	if program == nil {
		return ""
	}
	name := parts[0].PartOf
	var rows []string
	for _, s := range append(slices.Clone(parts), program) {
		state := "comes later"
		if s == step {
			state = "NOW"
		} else if ended(s) {
			state = "is there"
		}
		rows = append(rows, fmt.Sprintf("- (%s) %s", state, py.Head(firstLine(s.Text), 200)))
	}
	how := fmt.Sprintf("%s puts the parts together: import them and use what they have, by the names that it has there. Do not write them again. "+
		"When a part has a mistake, change it in the file of that part.", name)
	if step != program {
		how = "Write only the part of this step now, all of it, and nothing of the others. Use the parts that are there by the names that they have. " +
			"The parts that come later will call this one: begin the file with a comment that names what they call, what goes in and what comes out."
	}
	said := "THE PARTS OF THE PROGRAM " + name + "\n" + strings.Join(rows, "\n") + "\n" + how
	if w.state.Agreed != "" {
		said += "\n\n" + agreedHeader + w.state.Agreed
	}
	return said
}

// partFiles are the files that may have to change while the program of parts is made to work: the program, and every part that is there.
// None before the program is written, and in every other step. (The rule mend-parts.)
//
// The step names one file, the program, so only that one could be written. A 40B model read the parser, said "I'll fix parse_primary", and
// had to name mini.py for it, 58 turns long; in a second project it said six times that rules.py and reports.py must be written anew.
func (w *Worker) partFiles(step *task.Step) (files []string) {
	if step.Suspected {
		return keepIf(step.Creates, w.exists)
	}
	parts, program := w.partsOf(step)
	if ruleOff("mend-parts") || program == nil || step != program || !w.exists(parts[0].PartOf) {
		return nil
	}
	for _, s := range parts {
		files = append(files, keepIf(append(slices.Clone(s.Creates), w.named(s)...), w.exists)...)
	}
	return unique(append(files, parts[0].PartOf))
}

// madeEarlier, the rule mend-earlier, is the same for the steps of a person. "Try the whole program site.py, and repair what is not right" and
// "Add the page of each tag to pages.py" name one file, and the mistake or the call that is missing can be in another one that a step before
// made. Only that one name was offered: a model that knew what is wrong in blocks.py had three attempts of four in which it could not write it.
//
// These are the programs in the same language that finished steps of this run made or changed. What the person had before is not offered.
//
// A step that makes a file has enough to do with it at first. When a whole attempt was not enough, its files are there and something uses
// them, the mistake can be in what they build on (the rule mend-later): "Write balance.py and use it in trip.py" was the first step to print
// an amount below zero, and money.py could not. The step had three attempts in which nobody could write money.py.
func (w *Worker) madeEarlier(step *task.Step, focus []string) (files []string) {
	if ruleOff("mend-earlier") || step.Check == "" {
		return nil
	}
	if len(step.Creates) > 0 && (ruleOff("mend-later") || step.Fails == 0 || len(w.missing(step)) > 0 || slices.ContainsFunc(step.Creates, func(name string) bool { return w.idle(step, name) })) {
		return nil
	}
	endings := map[string]bool{}
	for _, name := range focus {
		if !w.exists(name) {
			return nil
		}
		endings[filepath.Ext(name)] = isProgramName(name)
	}
	for _, s := range w.state.Steps {
		if s == step || !ended(s) {
			continue
		}
		files = append(files, keepIf(append(slices.Clone(s.Creates), s.Touched...), func(name string) bool {
			return endings[filepath.Ext(name)] && !isTest(name) && w.exists(name) && !w.unwritable(name) && !slices.Contains(focus, name)
		})...)
	}
	return unique(files)
}

// scratch is a file for trying things out while the parts are put together, "" when the person has one of that name. Allowed to write only
// the files of the program, a 40B model wrote its debug.py into tokens.py, twice, and the tokenizer was gone.
func (w *Worker) scratch(files []string) string {
	if ruleOff("scratch-file") || len(files) == 0 {
		return ""
	}
	name := "debug" + filepath.Ext(files[len(files)-1])
	if w.exists(name) && !slices.Contains(w.space.NewSince(filepath.Join(w.store.Dir, "original")), name) || slices.Contains(files, name) {
		return ""
	}
	return name
}

func (w *Worker) clearScratch(step *task.Step) {
	if name := w.scratch(w.partFiles(step)); name != "" && w.exists(name) {
		base := filepath.Join(w.store.Dir, "set-aside")
		must(os.MkdirAll(base, 0o777))
		folder, err := os.MkdirTemp(base, fmt.Sprintf("step%d-scratch-turn%d-", step.ID, step.Turns))
		must(err)
		kept := filepath.Join(folder, name)
		must(os.Rename(under(w.space.Root, name), kept))
		w.log("scratch_removed", "name", name, "kept_in", kept)
	}
}

// partsOpen: from now on a part is right when the program is. A function that turns out to need something else may get another name.
func (w *Worker) partsOpen(step *task.Step) {
	parts, program := w.partsOf(step)
	if ruleOff("mend-parts") || program != step || program == nil {
		return
	}
	for _, s := range parts {
		if name := strings.Join(firstOf(w.named(s), 1), ""); s.CheckFrom == "file" && isProgramName(name) {
			s.Check = itReads(name)
		}
	}
}

var (
	inBrackets = regexp.MustCompile(`\([^()]*\)`) // "from shop import (", and the names in the lines after it
	loadsAny   = regexp.MustCompile(`\b(?:importlib|__import__|pkgutil|runpy|exec|execfile)\b|\bimport\s*\*`)
)

// partsApart, the rule part-is-used: a plan does not say which program uses which. "Write encode.py, which prints a text backwards, and
// count.py" with a command for count.py alone made encode.py a part of count.py. It was only looked at, a right count.py "proved" it, and the
// run with a wrong encode.py was a SUCCESS. Now that all is there, it can be seen: a part that the program does not use, nor anything
// that it uses, is not proven by it. Where files are loaded by names that the program works out, all of them count as used.
func (w *Worker) partsApart() {
	for _, s := range w.state.Steps {
		if s.PartOf == "" || ruleOff("part-is-used") {
			continue
		}
		files := keepIf(append(slices.Clone(s.Creates), w.named(s)...), func(name string) bool { return isProgramName(name) && w.exists(name) })
		used := w.uses(s.PartOf)
		if apart := used != nil && len(files) > 0 && !slices.ContainsFunc(files, func(name string) bool { return used[name] }); apart != s.Apart {
			s.Apart = apart
			w.log("part_apart", "step", s.ID, "program", s.PartOf, "apart", apart)
		}
	}
}

// uses are the programs that this one uses, and those that they use. nil when that cannot be said.
func (w *Worker) uses(program string) map[string]bool {
	if !w.exists(program) || isBlood(program) { // the files of a package of Blood see each other without a word
		return nil
	}
	var all []string
	for _, path := range w.space.FilesN(300) {
		if name := w.space.Rel(path); filepath.Ext(name) == filepath.Ext(program) && name != program {
			all = append(all, name)
		}
	}
	used, next := map[string]bool{program: true}, []string{program}
	for len(next) > 0 {
		file := next[0]
		text, good := readStrict(under(w.space.Root, file))
		next = next[1:]
		if !good || loadsAny.MatchString(text) {
			return nil
		}
		text = inBrackets.ReplaceAllStringFunc(text, func(names string) string { return strings.ReplaceAll(names, "\n", " ") })
		for _, name := range all {
			as := name
			if filepath.Base(name) == "__init__.py" && strings.Contains(name, "/") { // it is used when something of its folder is
				as = filepath.Dir(name) + ".py"
			}
			if !used[name] && usesProgram(as).Search(text) != nil && (!importedOnly(text, as, file) || w.actsWhenLoaded(name)) {
				used[name] = true
				next = append(next, name)
			}
		}
	}
	return used
}

// The rule named-again. `from textlib import slug` in a program that never calls slug does not use textlib.py: the program put its words together
// itself, its example came out right, and a textlib.py with a wrong slug was "proven" by it, a SUCCESS. A Python file uses another one when it
// names again, outside of its imports, something that an import of that file has given a name to. A file that only hands names on (`__init__.py`, or
// one with `__all__`) uses what it imports, and so does everything that is not understood here.
var (
	importsPython = regexp.MustCompile(`(?m)^[ \t]*(?:from[ \t]+([\w.]+)[ \t]+import[ \t]+([^\n#;]+)|import[ \t]+([^\n#;]+))(?:#[^\n]*)?`)
	importedAs    = regexp.MustCompile(`^([\w.*]+)(?:\s+as\s+(\w+))?$`)
)

// actsAtOnce is a line of a Python file that does something when the file is imported: a call or a decorator at the left edge. Such a file is
// used by its import alone (`import routes`, which puts its pages into the table of a web service).
var actsAtOnce = regexp.MustCompile(`(?m)^(?:@\w|[A-Za-z_][\w.]*\()`)

func (w *Worker) actsWhenLoaded(name string) bool {
	text, good := readStrict(under(w.space.Root, name))
	return !good || actsAtOnce.MatchString(text)
}

// importedOnly: this Python text imports the module of `name` and does not name again anything that it got from there.
func importedOnly(text, name, by string) bool {
	if ruleOff("named-again") || !strings.HasSuffix(name, ".py") || filepath.Base(by) == "__init__.py" || strings.Contains(text, "__all__") {
		return false
	}
	module := strings.TrimSuffix(filepath.Base(name), ".py")
	is := func(path string) bool { return path == module || strings.HasSuffix(path, "."+module) }
	var got []string
	for _, m := range importsPython.FindAllStringSubmatch(text, -1) {
		for _, item := range strings.Split(strings.Trim(strings.TrimSpace(m[2]+m[3]), "()"), ",") {
			one := importedAs.FindStringSubmatch(strings.TrimSpace(item))
			switch {
			case one == nil:
				if strings.TrimSpace(item) != "" && (m[1] == "" || is(m[1])) {
					return false // not understood
				}
			case m[1] != "" && !is(m[1]) && !is(one[1]), m[1] == "" && !is(one[1]): // an import of something else
			case one[2] != "":
				got = append(got, one[2])
			default:
				got = append(got, one[1])
			}
		}
	}
	rest := importsPython.ReplaceAllString(text, "")
	for _, word := range got {
		if word == "*" || py.Compile(`(?<![\w.])`+py.Escape(word)+`(?!\w)`).Search(rest) != nil {
			return false
		}
	}
	return len(got) > 0
}

// provenByProgram: a part whose program was compared with something and passed.
func provenByProgram(state *task.State, part *task.Step) bool {
	return part.PartOf != "" && !part.Apart && slices.ContainsFunc(state.Steps, func(s *task.Step) bool {
		return s.PartOf == "" && s.Status == "done" && slices.Contains(s.Creates, part.PartOf) && !Unproven(s)
	})
}

// ReplyRoom is how many tokens a reply may have. It was never more than 2048, which is a quarter of the window of a small model. With a
// window of 16384 a 40B model was cut in the middle of each version of a program of 300 lines (the rule room-to-write).
func ReplyRoom(ctx int) int {
	most := 8192
	if ruleOff("room-to-write") {
		most = 2048
	}
	return min(most, ctx/4)
}

// longestCommand: a model with a big window repairs its files with scripts of 1,000 to 3,000 characters, given to Python in one command. With
// the limit made for models of 1B to 4B, 39 of 320 commands in runs of bigger projects were thrown away unrun, each after a long thought
// (the rule room-to-run).
func (w *Worker) longestCommand() int {
	if w.cfg.Ctx >= 16384 && !ruleOff("room-to-run") {
		return 4 * actions.MaxCommand
	}
	return actions.MaxCommand
}

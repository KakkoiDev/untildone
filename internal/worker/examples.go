package worker

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The best check of a program is an example of the user: note.png, and next to it note.txt with the text that is in the image. Left to itself
// an 8B model wrote "fake png content" into a file x.png, expected its program to read that, and worked on it until the turns were over.

const (
	mostExamples = 3
	mostBeside   = 12 // with the rule every-example: as many pairs of one kind in one folder as a check compares
	largeAnswer  = 20_000
)

var (
	goesIn   = []string{".in", ".input"}
	comesOut = []string{".out", ".expected"}
	runners  = map[string]string{".py": "python3", ".sh": "bash", ".js": "node", ".rb": "ruby", ".pl": "perl", ".php": "php"}
	// the forms of a comparison with an example: the one that is written here, and the three that were written before it
	exactRun                  = py.Compile(`\{ (` + aStart + `)` + aEnd + ` && echo; \} \| sed -e '/\^\[\[:space:\]\]\*\$/d' \| diff - <\(\{ cat ((?:'[^']*'|"[^"]*")+|\S+); echo; \} \| sed (?:-e 's/\[\[:space:\]\]\*\$//' -e '/\^\$/d'|-e '/\^\[\[:space:\]\]\*\$/d')\)`)
	strictRun                 = py.Compile(`\{ (` + aStart + `)` + aEnd + ` && echo; \} \| sed -e 's/\[\[:space:\]\]\*\$//' -e '/\^\$/d' \| diff - <\(\{ cat ((?:'[^']*'|"[^"]*")+|\S+); echo; \} \| sed -e 's/\[\[:space:\]\]\*\$//' -e '/\^\$/d'\)`)
	exampleRun                = py.Compile(`(` + aStart + `) \| diff (?:-wB|-w -I '\^\[\[:space:\]\]\*\$') - ((?:'[^']*'|"[^"]*")+|\S+)`)
	refusedRun                = py.Compile(`\{ (` + aStart + `)` + aEnd + `; \} \| diff -w -I '\^\[\[:space:\]\]\*\$' - ((?:'[^']*'|"[^"]*")+|\S+)`) // the same with an end that the task shows
	plainForms, oldPlainForms = plainOf(aRun(`|\b(?:` + otherStarts + `)`)), plainOf(aRun(""))
)

// plainForm: the rule plain-diff, the way a person writes it. A project in nine steps, each with an example of the person, was called done without one
// of the last looks, because only the forms above were known: the program broke two rules of the task, and nobody had tried them.
type plainForm struct {
	runs, turned []*py.Regexp // turned: the answer comes first
	kept, text   *py.Regexp
	written      *py.Regexp   // the rule plain-written
	looked       []*py.Regexp // the rule program-inputs: the check looks for something in what the program prints
}

func plainOf(run string) plainForm {
	return plainForm{
		runs: []*py.Regexp{
			py.Compile(run + quiet + `\s*\|\s*(?:diff|cmp)\s+` + flags + aPipe + `\s+` + aFile),
			py.Compile(run + quiet + `\s*\|\s*(?:diff|cmp)\s+` + flags + aFile + `\s+` + aPipe + `(?![^\s;&|)])`),
			py.Compile(`\b(?:diff|cmp)\s+` + flags + `<\(\s*` + run + quiet + `\s*\)\s+` + aFile),
		},
		turned:  []*py.Regexp{py.Compile(`\b(?:diff|cmp)\s+` + flags + aFile + `\s+<\(\s*` + run + quiet + `\s*\)`)},
		kept:    py.Compile(run + quiet + `\s*>\s*` + aFile + quiet + `\s*(?:&&|;)\s*(?:diff|cmp)\s+` + flags + aFile + `\s+` + aFile),
		text:    py.Compile(`"?\$\(\s*` + run + quiet + `\s*\)"?\s+==?\s+"?\$\(\s*(?:cat\s+|<\s*)` + aFile + `\s*\)`),
		written: py.Compile(run + quiet + `(?:\s*>\s*/dev/null)?` + quiet + `\s*(?:&&|;|\n)\s*(?:diff|cmp)\s+(` + flags + `)` + aFile + `\s+` + aFile + `(?=\s*(?:$|[;&|)\n]))`),
		looked: []*py.Regexp{
			py.Compile(run + `\s*\|\s*[ef]?grep\s`),
			py.Compile(`"?\$\(\s*` + run + `\s*\)"?\s+==?\s`),
			py.Compile(`\s==?\s+"?\$\(\s*` + run + `\s*\)`),
		},
	}
}

// personForms are the forms that count.
func personForms() plainForm {
	if ruleOff("other-starts") {
		return oldPlainForms
	}
	return plainForms
}

const (
	// a command as the harness writes it into a check, and as the person showed it (the rule said-commands)
	aStart = `(?:python3|bash|sh|node|ruby|perl|php|blood run|` + otherStarts + `|\./[\w./-]+) ` + oneCommand + `+?`

	aEnd  = `(?: 2>&1)?(?: && echo '[^']*')?(?: \|\| \[ \$\? (?:=|-lt) \d+ \])?` // what asShown puts behind it
	quiet = `(?:\s*2>\s*(?:&1|/dev/null))?`                                      // where the messages for standard error go: with it an answer that was typed in was not seen
	aPipe = `(?:-|/dev/stdin)`
	flags = `(?:-\S*\w\S*\s+)*`
	aFile = `('[^']*'|"[^"$]*"|[^\s<>'"()&;|-][^\s;&|()<>]*)`
)

// otherStarts, the rule other-starts: what starts a program of a language that the harness does not start by itself. `go run sum.go in.txt | diff - in.out`
// was not seen as a comparison with an example, so none of the last looks came, and a program that was nothing but the typed answer was a SUCCESS; the
// same one in Python was not. What the task shows with such a start was not compared at all.
const otherStarts = `go run|cargo run|deno run|bun run|bun|ts-node|npx tsx|npx ts-node|java|lua`

// aRun is a command as the person writes it into a check. others: more that starts a program.
func aRun(others string) string {
	return `((?:cat\s+[^\s|&;<>(){}]+\s*\|\s*)?(?:python3?|bash|sh|node|ruby|perl|php|blood run` + others + `|\./[\w./-]+) ` + onePlain + `+?)`
}

// sameAs compares what a command prints with a file. What a person cannot see in the file does not count: spaces at the end of
// its lines, a carriage return, lines with nothing in them, a last line without its end. The file is the person's, and nobody
// wants a program that copies what they left there without seeing it. Neither do lines that the program prints with nothing but
// white space in them, like the form feed that Tesseract ends its text with.
//
// What the program prints at the end of a line that has something in it does count (the rule exact-ends). It did not: a 4B model
// was told "done" nine times of nine for a table with spaces at the ends of its lines, where the task said in so many words that
// there are none, and the check of the person who had asked failed each time. A check that lets something pass cannot teach
// the model that it is wrong; an exact one can, and says which characters (onlySpaces).
//
// What a person can see always counted: with `diff -w`, which takes "a b", "a\tb" and "ab" for the same, an 8B model "finished"
// a program that lines up the columns of a table with tabs in place of the spaces (the rule strict-spaces). Tried with the diff,
// the sed and the bash 3.2 of a Mac too.
//
// The program is in the pipe, not in a `<( )`: there its exit code would be lost, and a program that prints the right answer and
// then fails would pass. The echo is the end of a last line that has none.
func sameAs(command, answer string) string {
	const tidy = `sed -e 's/[[:space:]]*$//' -e '/^$/d'`
	if ruleOff("strict-spaces") {
		if strings.Contains(command, " || [ $? ") || strings.HasSuffix(command, " 2>&1") { // what is right for a refusal (asShown) has nothing to do with spaces
			command = "{ " + command + "; }"
		}
		return command + ` | diff -w -I '^[[:space:]]*$' - ` + answer
	}
	printed := `sed -e '/^[[:space:]]*$/d'`
	if ruleOff("exact-ends") {
		printed = tidy
	}
	return fmt.Sprintf(`{ %s && echo; } | %s | diff - <({ cat %s; echo; } | %s)`, command, printed, answer, tidy)
}

// sameAsCase is sameAs for the answer of a made-up case. No person left a space there without seeing it: most of its lines are what the program
// itself printed before the command in question, such as `note: ` with nothing behind it. Without that space in the answer, no program could pass.
func sameAsCase(script, answer string) string {
	check := sameAs("bash "+script, answer)
	if ruleOff("exact-ends") || ruleOff("strict-spaces") {
		return check
	}
	return strings.Replace(check, `-e 's/[[:space:]]*$//' -e '/^$/d'`, `-e '/^[[:space:]]*$/d'`, 1)
}

// compared is a command of a check whose output is compared with a file of the user.
type compared struct{ command, answer string }

// shows is the command that prints what is compared: of a program that writes into a folder, what is in the folder then.
func (c compared) shows(check string) string {
	switch to, folder := c.writes(check); {
	case folder:
		return "rm -rf -- " + to + " && " + c.command + " > /dev/null && find " + to + " -type f | LC_ALL=C sort | while IFS= read -r file; do echo \"$file\"; cat \"$file\"; done"
	case to != "":
		return "rm -f -- " + to + " && " + c.command + " > /dev/null && cat " + to
	}
	return c.command
}

// writes is the file or the folder that the command writes and the check compares, as it stands in the check; "" when what it prints is compared.
func (c compared) writes(check string) (to string, folder bool) {
	for _, m := range folderRun.FindIter(check) {
		if m.Group(2) == c.command && m.Group(3) == c.answer {
			return m.Group(1), true
		}
	}
	for _, m := range writtenRun.FindIter(check) {
		if m.Group(2) == c.command && m.Group(3) == c.answer {
			return m.Group(1), false
		}
	}
	for _, p := range plainWritten(check) {
		if p.compared == c {
			return p.to, p.folder
		}
	}
	return "", false
}

// The rule plain-written: the same, the way a person writes it: `python3 conv.py in.csv out.json && diff out.json want.json`, `python3 site.py source
// out && diff -r expected out`. Only what a program prints was known in that form, so for these there was no last look: a program that writes
// the typed answer, or adds to its output at each start, was a SUCCESS.
var (
	recursive = regexp.MustCompile(`(?:^|\s)(?:-[a-zA-Z]*r|--recursive\b)`)
	takenAway = regexp.MustCompile(`\brm\s[^;&|\n]*`)
)

type seenWritten struct {
	compared
	to     string
	folder bool
}

// plainWritten: one of the two files is named in the command, and it is the one that the command writes. Not so when something before it in the check
// has made the file, unless it is taken away after that: then it goes in as well.
func plainWritten(check string) (out []seenWritten) {
	if ruleOff("plain-written") {
		return nil
	}
	names := func(text, file string) bool {
		words, err := py.ShlexSplit(text)
		return err != nil || slices.ContainsFunc(words, func(word string) bool { return filepath.Clean(strings.Trim(word, ";")) == filepath.Clean(file) })
	}
	for _, m := range personForms().written.FindIter(check) {
		command, to, answer := py.Strip(m.Group(1)), m.Group(3), m.Group(4)
		if !names(command, fileOf(to)) {
			to, answer = answer, to
		}
		if !names(command, fileOf(to)) || names(command, fileOf(answer)) || isProgramName(fileOf(to)) {
			continue
		}
		before, _, _ := strings.Cut(check, m.Group(0))
		if at := takenAway.FindAllStringIndex(before, -1); len(at) > 0 {
			if last := at[len(at)-1]; names(before[last[0]:last[1]], fileOf(to)) {
				before = before[last[1]:]
			}
		}
		if !names(before, fileOf(to)) {
			out = append(out, seenWritten{compared{command, answer}, to, recursive.MatchString(m.Group(2))})
		}
	}
	return out
}

// says is the comparison in words.
func (c compared) says(check string) string {
	if to, folder := c.writes(check); to != "" && !folder {
		return fmt.Sprintf("`%s` writes into %s what is in %s", c.command, to, c.answer)
	}
	return fmt.Sprintf("`%s` prints what is in %s", c.command, c.answer)
}

// comparedIn: in a check of the person the short form counts too. In one of the model it says nothing: "save what it prints in stats.txt" is
// checked with `COMMAND | diff - stats.txt`, and stats.txt is no example.
func comparedIn(step *task.Step) []compared {
	out := comparisons(step.Check)
	if step.CheckFrom != "user" || ruleOff("plain-diff") {
		return out
	}
	add := func(command, answer string) {
		c := compared{py.Strip(command), answer}
		if !slices.ContainsFunc(out, func(o compared) bool { return o.answer == c.answer && o.command == c.command }) {
			out = append(out, c)
		}
	}
	forms := personForms()
	for _, form := range forms.runs {
		for _, m := range form.FindIter(step.Check) {
			add(m.Group(1), m.Group(2))
		}
	}
	for _, form := range forms.turned {
		for _, m := range form.FindIter(step.Check) {
			add(m.Group(2), m.Group(1))
		}
	}
	for _, m := range forms.kept.FindIter(step.Check) {
		switch m.Group(2) {
		case m.Group(3):
			add(m.Group(1), m.Group(4))
		case m.Group(4):
			add(m.Group(1), m.Group(3))
		}
	}
	for _, m := range forms.text.FindIter(step.Check) {
		add(m.Group(1), m.Group(2))
	}
	for _, p := range plainWritten(step.Check) {
		add(p.command, p.answer)
	}
	return out
}

func comparisons(check string) (out []compared) {
	for _, form := range []*py.Regexp{exactRun, strictRun, exampleRun, refusedRun} {
		for _, m := range form.FindIter(check) {
			out = append(out, compared{m.Group(1), m.Group(2)})
		}
	}
	for _, m := range folderRun.FindIter(check) {
		out = append(out, compared{m.Group(2), m.Group(3)})
	}
	for _, m := range writtenRun.FindIter(check) {
		out = append(out, compared{m.Group(2), m.Group(3)})
	}
	return out
}

// oneCommand is a part of a command that cannot join a second one to it: a quoted word, or a sign that is none of the shell. A file of a
// person may be called `Q&A.txt`: its check was not seen as a comparison, and the model wrote its own answer into the example.
const oneCommand = `(?:'[^']*'|"(?:\\.|[^"\\])*"|\\.|[^|&;{}'"\\])`

// onePlain is the same in a check as a person writes it: `python3 order.py 'report (1).csv' | diff - want.txt` was not seen as a comparison either, and
// the input was free to be changed. Not the program in the quotes after -c or -e.
const onePlain = `(?:(?<!-[ce] )(?:'[^']*'|"(?:\\.|[^"\\$]|\$(?!\())*")|(?<=-[ce] )(?:'[^'|&;{}()>]*'|"[^"|&;{}()>]*")|\\.|[^|&;{}()>'"\\])`

// fileOf is the name of the file that a word of a check stands for: bob's.txt is written 'bob'"'"'s.txt'.
func fileOf(word string) string {
	if words, err := py.ShlexSplit(word); err == nil && len(words) == 1 {
		return words[0]
	}
	return word
}

// example: the program gets input and prints what is in answer. either: the names do not tell which of the two is which.
type example struct {
	input, answer string
	either        bool
}

// pairs are the files of the user with the same name but for the ending, one of them a text that the program can print.
func (w *Worker) pairs() []example { return firstOf(w.allPairs(), mostExamples) }

func (w *Worker) allPairs() (out []example) {
	for _, names := range w.twins() {
		a, b := names[0], names[1]
		if ruleOff("both-ways") { // as it was: the ending says which is the answer, and only these endings are answers
			for _, ending := range []string{".txt", ".out", ".expected", ".csv", ".json", ".md"} {
				if at := slices.IndexFunc(names, func(name string) bool { return filepath.Ext(name) == ending }); at >= 0 {
					if w.isText(names[at]) && w.short(names[at]) {
						out = append(out, example{names[1-at], names[at], false})
					}
					break
				}
			}
			continue
		}
		// orders.csv and orders.json, page.md and page.html: each can be printed, and the name does not say which comes out. Taken
		// by the ending alone, the csv was the answer of a program that turns csv into json: 6 hidden checks and 42 minutes lost.
		// Only what a file IS decides here, never how long it is: a long answer leaves the pair out, it does not turn it round.
		told := func(input, answer string) bool {
			return slices.Contains(goesIn, filepath.Ext(input)) || slices.Contains(comesOut, filepath.Ext(answer)) || w.givenTo(input, answer)
		}
		found := example{}
		switch forth, back := w.isText(b), w.isText(a); {
		case forth && back && told(a, b) != told(b, a):
			if told(b, a) {
				a, b = b, a
			}
			found = example{a, b, false}
		case forth && back:
			found = example{a, b, true}
		case forth:
			found = example{a, b, false}
		case back:
			found = example{b, a, false}
		default:
			continue
		}
		if w.short(found.answer) && (!found.either || w.short(found.input)) {
			out = append(out, found)
		}
	}
	return out
}

// twins are the files of the user that come in twos: the same name but for the ending, in one folder, both spoken of in the task,
// neither a program, neither made in this run.
func (w *Worker) twins() (out [][]string) {
	made := map[string]bool{}
	for _, step := range w.state.Steps {
		for _, name := range slices.Concat(step.Creates, step.Touched) {
			made[name] = true
		}
	}
	same := map[string][]string{}
	var stems []string
	for _, path := range w.space.FilesN(300) {
		name := w.space.Rel(path)
		if made[name] || isProgramName(name) || !w.speaksOf(name) {
			continue // total.py, or notes that nobody speaks of, next to total.in and total.out: those two are a pair all the same
		}
		stem := strings.TrimSuffix(name, filepath.Ext(name))
		if len(same[stem]) == 0 {
			stems = append(stems, stem)
		}
		same[stem] = append(same[stem], name)
	}
	for _, stem := range stems {
		names := same[stem]
		if len(names) != 2 || stem == "" || strings.HasSuffix(stem, "/") {
			continue // .env and .gitignore have no name before the ending: no pair
		}
		out = append(out, names)
	}
	return out
}

// isText reads a piece at a time: a 1 GB input of an example, read whole to answer this, took 4 GB of memory.
func (w *Worker) isText(name string) bool {
	file, err := os.Open(under(w.space.Root, name))
	if err != nil {
		return false
	}
	defer file.Close()
	for in := bufio.NewReader(file); ; {
		switch c, size, err := in.ReadRune(); {
		case err == io.EOF:
			return true
		case err != nil || c == utf8.RuneError && size == 1:
			return false
		}
	}
}

// short: there is something in it, and not too much to compare with.
func (w *Worker) short(name string) bool {
	info, err := os.Stat(under(w.space.Root, name))
	return err == nil && info.Size() > 0 && info.Size() <= largeAnswer
}

// speaksOf: the task names the file, or its folder.
func (w *Worker) speaksOf(name string) bool {
	folder := filepath.Dir(name)
	return strings.Contains(w.state.Goal, filepath.Base(name)) || folder != "." && strings.Contains(w.state.Goal, folder)
}

// exampleCheck compares what the program prints with the examples of the user. How it is started is the only thing the model is asked, and
// it has a choice of three.
func (w *Worker) exampleCheck(step *task.Step) string {
	name := w.programOf(step, "")
	runner := runnerOf(name)
	if runner == "" && !ruleOff("said-commands") {
		if name = w.saidProgram(step); name != "" {
			return w.saidCheck(name)
		}
	}
	if runner == "" || strings.HasPrefix(name, "-") {
		return ""
	}
	found := w.pairs()
	more := !ruleOff("told-example") && w.saysMore(name)
	if len(found) == 0 && ruleOff("told-example") && ruleOff("said-pair") {
		return ""
	}
	w.keepExamples(w.allPairs())
	for _, other := range w.state.Steps { // one program of a plan prints the answers; the first that says so
		if other != step && len(comparisons(other.Check)) > 0 {
			if w.scriptRuns(other.Check, name) { // `bash try.sh` puts something in with add.py and shows it with show.py: it proves both
				return other.Check
			}
			return ""
		}
	}
	if said := w.saidCheck(name); said != "" {
		return said
	}
	if len(found) == 0 && ruleOff("told-example") {
		return ""
	}
	if more || len(found) == 0 {
		return w.toldCheck(name)
	}
	command := func(e example, between string) string {
		if between == " " {
			between = beforeArgs(name)
		}
		if between == " < " {
			return runner + " " + py.Quote(name) + between + py.Quote(e.input)
		}
		return runner + " " + py.Quote(name) + between + w.inputWord(name, e.input)
	}
	first := found[0]
	prompt := fmt.Sprintf("TASK\n%s\n\nThe files %s and %s belong together. When %s is finished, which command prints what is in %s? "+
		"Answer neither when it must print something else.", clipHead(w.state.Goal, 3000), first.input, first.answer, name, first.answer)
	options := []string{command(first, " "), command(first, " < ")}
	if first.either {
		back := example{input: first.answer, answer: first.input}
		options = append(options, command(back, " "), command(back, " < "))
		prompt = fmt.Sprintf("TASK\n%s\n\nThe files %s and %s belong together: %s gets one of them and prints what is in the other. "+
			"Which command is right when %s is finished? Answer neither when it must print something else.",
			clipHead(w.state.Goal, 3000), first.input, first.answer, name, name)
	}
	chosen := -1
	for value := range w.decide(prompt, object(py.NewObject("command", oneOf(append(slices.Clone(options), "neither")...)))) {
		chosen = slices.Index(options, value.String("command"))
	}
	// The rule neither-again: one "neither" to this question threw the example away. A 40B model said it of "`python3 agent.py FILE` ...
	// steps.txt is an example, and steps.out is what is printed for it", and made up a check that looked for 'Hello, world!'. Its program
	// was right, and was changed for it. The commands that the task shows are asked about with their names, and two answers of three count.
	otherwise := func() string { // or the two questions about a pair were not answered alike: what does the task itself say?
		if ruleOff("told-example") || !first.either && ruleOff("neither-again") {
			return ""
		}
		return w.toldCheck(name)
	}
	if chosen < 0 {
		return otherwise()
	}
	if first.either { // this answer decides a check that is never given up: asked once more, in other words, and both must agree
		reads := []string{first.input, first.answer}[chosen/2]
		again := fmt.Sprintf("TASK\n%s\n\nWhich of these two files does %s read, to print what is in the other one? Answer neither when it is not so.",
			clipHead(w.state.Goal, 3000), name)
		agreed := false
		for value := range w.decide(again, object(py.NewObject("file", oneOf(first.input, first.answer, "neither")))) {
			agreed = value.String("file") == reads
		}
		if !agreed {
			return otherwise()
		}
	}
	between, turned := []string{" ", " < "}[chosen%2], chosen >= 2
	endings := func(e example) [2]string { return [2]string{filepath.Ext(e.input), filepath.Ext(e.answer)} }
	var all []string
	for _, e := range w.andBeside(found) {
		if e.either && endings(e) != endings(first) {
			continue // another kind of pair: nobody said which of its two comes out
		}
		if e.either && turned {
			e.input, e.answer = e.answer, e.input
		}
		all = append(all, w.sameAsShown(command(e, between), e.answer))
	}
	return strings.Join(all, " && ")
}

// The rule every-example: "the folder examples has programs that end in .mini, and beside each one a file that ends in .out with what is printed for
// it". Three of the four went into the check, the fourth was never run, and nothing said so: a program that was wrong for it was a SUCCESS.

// kind is what the pairs of one set of examples have in common: the folders of the two files and the two endings.
func (e example) kind() string {
	a, b := filepath.Dir(e.input)+"/*"+filepath.Ext(e.input), filepath.Dir(e.answer)+"/*"+filepath.Ext(e.answer)
	if e.either && b < a {
		a, b = b, a
	}
	return a + " " + b
}

// andBeside is found, and the other pairs in a folder that are of the same kind as one of them: at most mostBeside of a kind.
func (w *Worker) andBeside(found []example) []example {
	if ruleOff("every-example") {
		return found
	}
	count, out := map[string]int{}, slices.Clone(found)
	for _, e := range found {
		count[e.kind()]++
	}
	for _, e := range w.allPairs() {
		if n := count[e.kind()]; n > 0 && n < mostBeside && filepath.Dir(e.input) != "." && !slices.Contains(found, e) && !w.ordered(e.input) && !w.ordered(e.answer) {
			count[e.kind()]++
			out = append(out, e)
		}
	}
	return out
}

// scriptRuns: the example of this check is a script of the person that starts the program too.
func (w *Worker) scriptRuns(check, program string) bool {
	return !ruleOff("said-pair") && slices.ContainsFunc(comparisons(check), func(c compared) bool {
		inputs, good := w.startsProgram(c.command, program)
		return good && len(inputs) > 0 && strings.HasPrefix(c.command, "bash ")
	})
}

// examplesIn are the lines "COMMAND prints what is in FILE" of a check.
func examplesIn(check string) (lines []string) {
	for _, c := range comparisons(check) {
		lines = append(lines, c.says(check))
	}
	return lines
}

// failedExamples are the examples of a check whose comparison is the command that failed. Said of a check with five commands
// whose fourth failed, "it is right when `python3 ocr.py samples/note.png` prints what is in samples/note.txt" described a part
// that had passed, and an 8B model took it for the job.
func failedExamples(check, trace string) (lines []string) {
	ran := keepIf(py.Splitlines(trace), func(line string) bool { return strings.HasPrefix(line, "+") })
	// The comparison that is written here is a pipe of four commands, and one more reads the answer ("++ cat FILE"); the trace
	// has them in an order that changes from run to run. What is sure: commands joined by && stop at the first that fails. So the
	// comparison that failed is the last one whose answer was read, if nothing but its own commands comes after that line. Taken
	// by the lines around each diff, the example that had passed was named too, in 59 of 60 runs.
	found := comparisons(check)
	strict, at := -1, -1
	for m, line := range ran {
		for n, c := range found {
			if line == "++ cat "+c.answer || line == "++ cat "+fileOf(c.answer) {
				strict, at = n, m
			}
		}
	}
	for n, c := range found {
		file := fileOf(c.answer)
		failed := len(ran) == 0 // one command: it is the one
		for _, line := range lastOf(ran, 2) {
			words := strings.Fields(line)
			failed = failed || slices.Contains(words, "diff") && slices.Contains(words, "-") && slices.Contains(words, file)
		}
		if n == strict {
			failed = true
			for _, line := range ran[at+1:] {
				failed = failed && (strings.HasPrefix(line, "++ ") || strings.HasPrefix(line, "+ cat ") || line == "+ echo" || strings.HasPrefix(line, "+ sed ") || strings.HasPrefix(line, "+ '[' ") ||
					strings.HasPrefix(line, "+ diff - /dev/fd/") || unquoted(line) == "+ "+unquoted(py.Strip(strings.Split(c.command, " < ")[0])))
			}
		}
		if failed {
			lines = append(lines, c.says(check))
		}
	}
	return lines
}

// unquoted is a command without its quotes: the trace of bash leaves them out where it sees no need, and it sees none in `é.in`.
// It also has the folder where the command has $PWD (the rule url-example).
func unquoted(command string) string {
	return fileURL.ReplaceAllString(strings.NewReplacer("'", "", `"`, "").Replace(command), "file://")
}

// onlySpaces says so when what was printed and what was expected are the same letters with other white space, and shows one line
// of each with the spaces and the tabs made visible. A small model that reads "< a  b" above "> a	b" sees the same line twice.
func onlySpaces(output string) string {
	if ruleOff("strict-spaces") {
		return ""
	}
	var got, want []string
	for _, line := range strings.Split(output, "\n") { // not Splitlines: a form feed in a line is a part of that line
		if strings.HasPrefix(line, "< ") {
			got = append(got, line[2:])
		} else if strings.HasPrefix(line, "> ") {
			want = append(want, line[2:])
		}
	}
	bare := func(lines ...string) string { return strings.Join(strings.Fields(strings.Join(lines, " ")), "") }
	if len(got) == 0 || len(want) == 0 || bare(got...) != bare(want...) {
		return ""
	}
	shown := strings.NewReplacer(" ", "·", "\t", "→", "\u00a0", "⍽", "\r", "␍", "\f", "␌")
	for n := range min(len(got), len(want)) {
		if got[n] != want[n] && bare(got[n]) == bare(want[n]) {
			if end := strings.TrimRight(got[n], " \t\r\f\u00a0"); end == want[n] && !ruleOff("exact-ends") { // dots at the end of a line are easy to miss
				return fmt.Sprintf("\nThe letters are right; only the end of the line is wrong: the program printed %s after `%s`, where the line must end. With · for a space, it printed\n%s\nand it must be\n%s",
					counted(got[n][len(end):]), py.Strip(end), shown.Replace(got[n]), shown.Replace(want[n]))
			}
			return fmt.Sprintf("\nThe letters are right; only the white space is wrong. With · for a space and → for a tab, the program printed\n%s\nand it must be\n%s",
				shown.Replace(got[n]), shown.Replace(want[n]))
		}
	}
	return "\nThe letters are right; they are on other lines than they must be."
}

// answersIn are the files that a check compares with: they are the truth, so nobody changes them.
func answersIn(check string) (names []string) {
	for _, c := range comparisons(check) {
		names = append(names, fileOf(c.answer))
	}
	return names
}

// answersOf are the files that the check of a step compares with, in a check of the person also in the forms that only people write. It passed for a
// program that wrote its wrong output into the answer too, because `COMMAND | diff - in.out` was not asked about what happened to in.out.
func (w *Worker) answersOf(step *task.Step) []string {
	names := answersIn(step.Check)
	if step.CheckFrom == "user" {
		for _, c := range comparedIn(step) {
			names = append(names, fileOf(c.answer))
		}
		written := writtenIn(strings.Join(append(w.scriptsOf(step.Check), step.Check), "\n"))
		names = keepIf(append(names, w.ownAnswers(step.Check)...), func(name string) bool { return !isProgramName(name) && !slices.Contains(written, name) })
	}
	return unique(names)
}

// forTests tells a step that writes tests what is known to be right.
func (w *Worker) forTests(step *task.Step) string {
	if shown := w.testExample(step.Check); shown != "" {
		return shown
	}
	if !strings.Contains(step.Check, "pytest") && !strings.Contains(step.Check, "unittest") {
		return ""
	}
	var lines []string
	for _, other := range w.state.Steps {
		if other != step {
			lines = append(lines, examplesIn(other.Check)...)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return "KNOWN TO BE RIGHT (use these files in the tests; do not make up others of their kind)\n" + strings.Join(lines, "\n")
}

// Compare is the check "command prints what is in the file answer", in the form that is known here as an example: so the answer is guarded,
// and the model is told what it means. known is false for a command that would not be recognised, such as one with a pipe.
func Compare(command, answer string) (check string, known bool) {
	check = sameAs(command, py.Quote(answer))
	found := comparisons(check)
	return check, len(found) == 1 && found[0].command == command
}

// Runner is what starts a program, told by its ending; "" when it is none that can be started here.
func Runner(name string) string {
	if strings.HasPrefix(name, "-") {
		return ""
	}
	return runnerOf(name)
}

// Examples are the files of the examples that `untildone plan` writes into a TASK.md: the answers that the checks of the person compare
// with, and what goes in from the same folder. The model must not change them, or it makes its own truth. A file that a step speaks of
// is left out: the person wants it changed, perhaps.
func Examples(steps []task.Item) (names []string) {
	add := func(name string) {
		if !strings.HasPrefix(name, "examples/") || slices.Contains(names, name) ||
			slices.ContainsFunc(steps, func(step task.Item) bool { return strings.Contains(step.Text, name) }) {
			return
		}
		names = append(names, name)
	}
	for _, step := range steps {
		for _, c := range comparisons(step.Check) {
			for _, word := range handedTo(c.command) {
				add(word)
			}
			add(fileOf(c.answer))
		}
	}
	return names
}

// whereItDiffers says where the first wrong line differs from the one that is wanted, when the program printed as many lines as it
// must and that line is nearly right. Real, with an 8B model: it printed "the: 4" where "the 4" was wanted, in each of five lines. It
// saw both blocks, said three times that the order was wrong, and tried 19 versions with the colon in them. The machine can say
// what a small model does not see: which letters.
func whereItDiffers(output string) string {
	if ruleOff("first-difference") {
		return ""
	}
	var got, want []string
	for _, line := range strings.Split(output, "\n") {
		switch {
		case strings.HasPrefix(line, "< "):
			got = append(got, line[2:])
		case strings.HasPrefix(line, "> "):
			want = append(want, line[2:])
		case line == "<" || line == ">" || line != "---" && len(line) > 0 && line[0] >= '0' && line[0] <= '9' && strings.ContainsAny(line, "ad"):
			return "" // lines are missing or too much: that is said already, and the lines do not stand side by side
		}
	}
	if len(got) == 0 || len(got) != len(want) {
		return ""
	}
	bare := func(line string) string { return strings.Join(strings.Fields(line), "") }
	wrong, first := 0, -1
	for n := range got {
		if got[n] != want[n] {
			if wrong++; first < 0 {
				first = n
			}
		}
	}
	if first < 0 || bare(got[first]) == bare(want[first]) {
		return "" // only white space: onlySpaces says it
	}
	g, w := []rune(got[first]), []rune(want[first])
	before := 0
	for before < min(len(g), len(w)) && g[before] == w[before] {
		before++
	}
	after := 0
	for after < min(len(g), len(w))-before && g[len(g)-1-after] == w[len(w)-1-after] {
		after++
	}
	printed, wanted := string(g[before:len(g)-after]), string(w[before:len(w)-after])
	if len([]rune(printed))+len([]rune(wanted)) > max(4, max(len(g), len(w))/3) || len(g) > 200 || len(w) > 200 {
		return "" // not nearly right: two other lines
	}
	where := "at the start of the line"
	if before > 0 {
		where = "after `" + string(g[max(0, before-12):before]) + "`"
	}
	var what string
	switch {
	case wanted == "":
		what = fmt.Sprintf("`%s` %s is too much: take it out", printed, where)
	case printed == "":
		what = fmt.Sprintf("`%s` is missing %s", wanted, where)
	default:
		what = fmt.Sprintf("%s it has `%s` where `%s` must be", where, printed, wanted)
	}
	lines := "The first wrong line"
	if wrong == 1 {
		lines = "The one wrong line"
	}
	others := ""
	switch wrong {
	case 1:
	case 2:
		others = " Look for the same in the other wrong line."
	default:
		others = fmt.Sprintf(" Look for the same in the other %d wrong lines.", wrong-1)
	}
	return fmt.Sprintf("\nNearly right. %s: the program printed\n%s\nand it must be\n%s\nThe difference: %s.%s", lines, got[first], want[first], what, others)
}

// counted says in words what white space is: "1 space", "3 spaces", "a carriage return (\\r)".
func counted(space string) string {
	if strings.Trim(space, " ") == "" {
		if len(space) == 1 {
			return "1 space"
		}
		return fmt.Sprintf("%d spaces", len(space))
	}
	if strings.Trim(space, "\r") == "" {
		return "a carriage return (\\r)"
	}
	return "white space"
}

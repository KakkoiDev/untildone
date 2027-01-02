package worker

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// openWhy is said of a case when three answers to what it must print were no majority.
const openWhy = "it is not clear from the task what must be printed there, so the program was not changed for it"

const doubtedWhy = "the task seems to rule out what goes in there, so the program was not changed for it"

// ruledOut says which sentence of the task the input of a case breaks, and with what; empty: none. Of the cases that stood against programs
// for small apps, a good third gave them what the task says does not occur, such as a question with a full stop where "all is in small letters
// without punctuation": right programs were repaired for it (the rule unasked-input). Such a case
// is doubted, not thrown away: it stays, without a repair, and the run is not a SUCCESS.
//
// What the model says counts only when it can be found: the sentence in the task, the value in the case. Only a model that may think is
// asked. Asked without thinking, a 40B model threw out 15 of 25 good cases, among them mistakes that were real.
func (w *Worker) ruledOut(commands string) (sentence, value string) {
	if w.cfg.Think == 0 || ruleOff("unasked-input") || w.cfg.Over(0) {
		return "", ""
	}
	shape := object(py.NewObject("says", text(0, 300), "has", text(0, 200), "compare", text(0, 400), "ruled_out", oneOf("yes", "no")))
	prompt := fmt.Sprintf("TASK\n%s\n\nA tester wrote these commands to try a program for this task. They make the files that go in, and run it:\n%s\n\n"+
		"The program only has to work for what the TASK describes. Does something go in here that the TASK rules out, such as a line with a part too many or a part missing, "+
		"or a value of a kind that the TASK says does not occur? Something unusual that still has the described form is no fault. The program and what it prints are not in question.\n"+
		"`says`: the sentence of the TASK about what goes in that matters most here, copied word for word. `has`: the line or value of the input that is furthest from it, copied. "+
		"`compare`: the parts that the sentence asks for, one by one, and what stands there in the input. `ruled_out`: yes only when the input clearly breaks the sentence, else no.",
		clipHead(w.state.Goal, 6000), commands)
	for said := range w.forms(request{}, prompt, shape, 1) {
		if said.Get("ruled_out") != "yes" {
			return "", ""
		}
		sentence, value := strings.Trim(said.String("says"), " ."), py.Strip(said.String("has"))
		there := value != "" && (strings.Contains(commands, value) || strings.Contains(commands, strings.ReplaceAll(value, `\n`, "\n")))
		if there && len(strings.Fields(sentence)) >= 3 && strings.Contains(bareWords(w.state.Goal), bareWords(sentence)) {
			return sentence, value
		}
	}
	return "", ""
}

// refusesIt: the program and the case agree that this value is an error, in a line that names it. Then it is no longer of interest whether the
// task speaks of such values: the program does, and what else it does with them is its work. `return` said "error: bad date not-a-date" and
// entered that date all the same. The case that showed it was doubted, and the program stayed as it was.
func refusesIt(printed, must, value string) bool {
	if ruleOff("own-refusal") || value == "" {
		return false
	}
	right := strings.Split(must, "\n")
	return slices.ContainsFunc(strings.Split(printed, "\n"), func(line string) bool {
		return strings.Contains(line, value) && callsError.MatchString(line) && slices.Contains(right, line)
	})
}

var wholeWord = regexp.MustCompile(`[\pL\pN_]+`)

// hasAnswer: the sentence that the input is said to break is the one that says what is printed for it, and the case expects that and does not
// get it. So the task describes such a value, and does not rule it out. "When copies is no whole number above 0, it prints `error: line N`":
// the case with the copies " 2" was doubted for this very sentence, and the mistake stayed.
func (w *Worker) hasAnswer(sentence, printed, must string) bool {
	if ruleOff("told-refusal") {
		return false
	}
	got := strings.Split(printed, "\n")
	for _, quoted := range inBackticks.FindAllStringSubmatch(w.state.Goal, -1) {
		if !callsError.MatchString(quoted[1]) || !strings.Contains(bareWords(sentence), bareWords(quoted[1])) {
			continue
		}
		// NAME and N stand for a value
		form, at := "", 0
		for _, word := range wholeWord.FindAllStringIndex(quoted[1], -1) {
			if text := quoted[1][word[0]:word[1]]; text == strings.ToUpper(text) && text != strings.ToLower(text) {
				form, at = form+py.Literal(quoted[1][at:word[0]])+`.+`, word[1]
			}
		}
		said, err := regexp.Compile("^" + form + py.Literal(quoted[1][at:]) + "$")
		if err == nil && slices.ContainsFunc(strings.Split(must, "\n"), func(line string) bool { return said.MatchString(line) && !slices.Contains(got, line) }) {
			return true
		}
	}
	return false
}

var (
	callsError = regexp.MustCompile(`(?i)\b(?:error|invalid|bad|illegal|cannot|can't|not a|no such|wrong|unknown)\b`)
	// What the libraries say of a file that is not what its name says. A case had typed "SQLite format 3" into setup.db, and the program was
	// "repaired" for it: since then it deleted every file of a person that is no database.
	notItsKind = regexp.MustCompile(`file is not a database|database disk image is malformed|BadZipFile|UnidentifiedImageError|PdfReadError|PdfStreamError|BadGzipFile|InvalidFileException|UnpicklingError`)
)

var (
	caseTexts = regexp.MustCompile(`'[^']*'|"[^"]*"`)
	writesTo  = regexp.MustCompile(`>>? *\S+`)
	namesFile = regexp.MustCompile(`[\pL\pN_][\pL\pN_./-]*\.[\pL][\pL\pN]{0,5}`)
)

// startsIt says whether a case starts the program, itself or through a file that it brings along. That the name of the program stands in a
// text is not enough: a case wrote it into a script, printed another text, and a right program was to be repaired for that.
func (w *Worker) startsIt(commands string, start []string, found *py.Object) bool {
	program := filepath.Base(start[1])
	if !strings.Contains(commands, program) {
		return false
	}
	if ruleOff("case-complete") {
		return true
	}
	// a name with a space is in quotes, and a shell may be given the whole command in them
	bare := writesTo.ReplaceAllString(caseTexts.ReplaceAllString(commands, " "), " ")
	if strings.Contains(bare, program) || regexp.MustCompile(`\b(?:bash|sh|eval|python3?) +(?:-\w+ +)*['"]`).MatchString(commands) {
		return true
	}
	files, _ := found.Get("files").([]any)
	for _, one := range files {
		if file, _ := one.(*py.Object); file != nil && file.String("name") != "" && strings.Contains(bare, file.String("name")) {
			return true
		}
	}
	return false
}

// neverMade is a file that the case names and that nobody made, when the program says its name and the answer that the case expects does
// not: "error: cannot open bad.csv" in place of "error: line 2" says nothing about line 2.
func (w *Worker) neverMade(commands, printed, must string) string {
	if ruleOff("case-complete") {
		return ""
	}
	for _, name := range namesFile.FindAllString(printed, -1) {
		if !strings.Contains(must, name) && namedBare(commands, name) && !w.exists(name) && !regexp.MustCompile(`>>? *['"]?`+py.Literal(name)).MatchString(commands) {
			return name
		}
	}
	return ""
}

// namedBare: the name is a whole word of a command that starts Python, not a part of the text of a file. The files of a case are written in front of
// its first command, on the same line: with one of them there, nobody noticed that another one was missing.
func namedBare(commands, name string) bool {
	bare := caseTexts.ReplaceAllStringFunc(commands, func(text string) string {
		if strings.ContainsAny(text, " \t\n;") {
			return "''"
		}
		return text
	})
	for _, command := range strings.FieldsFunc(bare, func(r rune) bool { return r == '\n' || r == ';' }) {
		words := strings.Fields(command)
		for n := slices.Index(words, "python3") + 2; n >= 2 && n < len(words); n++ {
			if strings.Trim(words[n], `'"`) == name {
				return true
			}
		}
	}
	return false
}

package plan

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/worker"
)

// The fifth stage: how the person will know that a step is right. A test is an example whose answer the person has typed, or has said
// yes to. The model may propose one, but what it says comes out of a program is a guess until then.

// check is the command that proves the step.
func (s Step) check() string {
	switch {
	case len(s.Tests) > 0:
		all := []string{}
		for _, test := range s.Tests {
			all = append(all, test.Check)
		}
		return strings.Join(all, " && ")
	case s.Words != "":
		return "grep -qF -- " + py.Quote(s.Words) + " " + py.Quote(s.File)
	}
	return "test -s " + py.Quote(s.File)
}

func (e *Engine) step() *Step { return &e.State.Steps[e.State.At] }

// thereAlready: that the file of the step is there proves nothing, because it is there now, or an earlier step makes it.
func (e *Engine) thereAlready(at int) bool {
	file := e.State.Steps[at].File
	return e.there(file) || slices.ContainsFunc(e.State.Steps[:at], func(s Step) bool { return filepath.Clean(s.File) == filepath.Clean(file) })
}

func (e *Engine) prepareTest(ctx context.Context) error {
	s := &e.State
	if s.Ask == "" {
		s.At = slices.IndexFunc(s.Steps, func(step Step) bool { return !step.Settled })
		if s.Ask = "kind"; s.At < 0 {
			s.At, s.Ask = 0, "review"
		}
	}
	switch d := &s.Draft; {
	case s.Ask == "proposal" && d.Output == "":
		good, err := e.proposeExample(ctx, *e.step())
		if err != nil {
			return err
		}
		if !good {
			e.note("The model gave no usable example, %d times. Please type one yourself (1).", mostTries)
			s.Ask = "kind"
		}
	case s.Ask == "another" && !d.Looked && !worker.RuleOff("plan-gaps"):
		return e.findGaps(ctx)
	case s.Ask == "command" && d.Command == "":
		d.InputFile, d.AnswerIn = e.names()
		return e.proposeCommand(ctx, *e.step())
	}
	return nil
}

// names are those of the example: what the person has named, else new ones. A file that is there is never written over.
func (e *Engine) names() (input, output string) {
	d := e.State.Draft
	for n := 1; ; n++ {
		stem := fmt.Sprintf("%s/step%d-%d", folder, e.State.At+1, n)
		if e.there(stem+".in") || e.there(stem+".out") {
			continue
		}
		if input, output = d.InputFile, d.AnswerIn; input == "" && d.Input != "" {
			input = stem + ".in"
		}
		if output == "" {
			output = stem + ".out"
		}
		return input, output
	}
}

func (e *Engine) askTests() Question {
	s, d := e.State, e.State.Draft
	if s.Ask == "review" {
		return Question{Show: "How each step is tested:\n" + strings.Join(e.testsInWords("  "), "\n"), Ask: "ok: go on / or the number of a step, to say anew how it is tested"}
	}
	step, at := *e.step(), s.At
	head := fmt.Sprintf("Step %d of %d: %s\n", at+1, len(s.Steps), step.Text)
	if d.Shows != nil {
		head += "An example for this case: " + d.Shows.String() + "\n"
	}
	switch s.Ask {
	case "input":
		return Question{Show: head, Long: true, Ask: "What goes into " + step.File + "? Type it, or the name of a file in the project; an empty line ends it.\n" +
			"If " + step.File + " needs no input, just press Enter now. file: you have to get a file first, such as a PDF or a picture."}
	case "output":
		show, none := head, "none: nothing comes out that could be compared."
		if d.Shows != nil && d.Shows.Input != "" && d.Input == d.Shows.Input {
			none = "none: this input does not fit, I give another one."
		}
		switch {
		case d.InputFile != "":
			show += "This goes in: the file " + d.InputFile + "\n"
		case d.Input != "":
			show += "This goes in:\n" + quoted(d.Input) + "\n"
		default:
			show += "Nothing goes in: " + step.File + " is given no input. If it needs some, type none and begin the example again.\n"
		}
		return Question{Show: show, Long: true, Ask: "What must come out? Type exactly what " + step.File + " must print, or the name of a file in the project that holds it; an empty line ends it.\n" +
			"Empty lines do not count. Spaces do, also one that the program prints at the end of a line. " + none}
	case "wait":
		at := filepath.Join(e.root, folder)
		return Question{Show: "Put the file into this folder:\n  " + at + "\nTo see what is in it, type in another terminal window:\n  ls " + py.Quote(at), Ask: "Press Enter when it is there."}
	case "proposal":
		in := "Nothing goes in.\n"
		if d.Input != "" {
			in = "This goes in:\n" + quoted(d.Input) + "\n"
		}
		return Question{Show: head + "The model proposes this example. It can be wrong: work the answer out yourself.\n" + in + "This must come out:\n" + quoted(d.Output),
			Ask: "Is this output right for this input? yes / no / edit: type the right output"}
	case "command":
		return Question{Show: head + fmt.Sprintf("To check the example, the computer types `%s` to start the program, and compares what it prints with %s.", d.Command, d.AnswerIn),
			Ask: "Is this how the program is started? Not sure: press Enter. yes or Enter: it is / or type the command"}
	case "another":
		if len(d.Gaps) > 0 {
			rows := []string{}
			for _, gap := range d.Gaps {
				rows = append(rows, gap.String())
			}
			return Question{Show: head + "No example shows this yet, so nobody would notice when it goes wrong:\n" + numbered(rows),
				Ask: "The number of a case, to say what must come out then / y: another example / n: it is enough. [y/N]"}
		}
		return Question{Ask: "Another example for this step? Two or three catch more than one. [y/N]"}
	case "words":
		return Question{Show: head, Ask: "Some words that must be in " + step.File + " when this step is done, and are not in it now:"}
	}
	if worker.Runner(step.File) == "" {
		return Question{Show: head + "How will you know that it is right? " + step.File + " is no program that can be run here, so there is nothing to compare.\n" + e.third(at), Ask: "3, or back: change the checklist"}
	}
	if n := len(step.Tests); n > 0 {
		return Question{Show: head + fmt.Sprintf("Its tests so far: %d.\n", n) + kinds + "\n  3  no more examples", Ask: "1, 2 or 3?"}
	}
	return Question{Show: head + "How will you know that it is right? A test is an example with an answer that you know: the work on this step goes on until the program prints that answer.\n" +
		kinds + "\n" + e.third(at), Ask: "1, 2 or 3?"}
}

const kinds = "  1  an example: this goes in, this must come out. You type both, or name files\n" +
	"  2  the model proposes an example, and you say whether it is right"

func (e *Engine) third(at int) string {
	if file := e.State.Steps[at].File; e.thereAlready(at) {
		return "  3  nothing to compare. " + file + " is there already, or an earlier step makes it, so you name some words that must be in it. Nobody checks the rest"
	}
	return "  3  nothing to compare: it is only tested that the file is there. Nobody will check what is in it"
}

func (e *Engine) content(name string) string {
	data, _ := os.ReadFile(filepath.Join(e.root, name))
	return strings.TrimRight(strings.ToValidUTF8(string(data), "?"), "\n")
}

func quoted(text string) string { return "  | " + strings.ReplaceAll(text, "\n", "\n  | ") }

// what a file is called that a person may have to get first
var sample = regexp.MustCompile(`(?i)^\S+\.(pdf|png|jpe?g|gif|webp|tiff?|bmp|svg|docx?|xlsx?|pptx?|od[ts]|zip|mp3|wav|mp4|csv|tsv|json|xml|html?|txt|md|ya?ml|log)$`)

// named is the file of the project that an answer names. wait: it sounds like one, and is not there.
func (e *Engine) named(text string) (file string, wait bool) {
	text = py.Strip(text)
	if text == "" || strings.Contains(text, "\n") || len(text) > 300 {
		return "", false
	}
	name, dragged := text, false
	if words, err := py.ShlexSplit(text); err == nil && len(words) == 1 && words[0] != text && (filepath.IsAbs(words[0]) || strings.Contains(text, `\ `)) {
		name, dragged = words[0], true // a terminal writes /my/old\ orders.csv or '/my/old orders.csv' for a file that is dragged into it
	}
	if filepath.IsAbs(name) {
		if inside, err := filepath.Rel(e.root, name); err == nil {
			name = inside
		}
	}
	name = filepath.Clean(name)
	if info, err := os.Stat(filepath.Join(e.root, name)); err == nil && info.Mode().IsRegular() && filepath.IsLocal(name) && !strings.HasPrefix(name, ".untildone") {
		return name, false
	}
	return "", sample.MatchString(text) || dragged && sample.MatchString(strings.ReplaceAll(filepath.Base(name), " ", "_"))
}

// isFolder: the whole answer is the name of a folder of the project.
func (e *Engine) isFolder(text string) bool {
	info, err := os.Stat(filepath.Join(e.root, text))
	return text != "" && err == nil && info.IsDir() && filepath.IsLocal(text) && filepath.Clean(text) != "."
}

func (e *Engine) isText(name string) bool {
	data, err := os.ReadFile(filepath.Join(e.root, name))
	return err == nil && len(py.Strip(string(data))) > 0 && strings.ToValidUTF8(string(data), "") == string(data) && !strings.Contains(string(data), "\x00")
}

// noText is a file that goes into the program of the step and is no text, such as a PDF or a picture.
func (e *Engine) noText(step Step) string {
	for _, test := range step.Tests {
		if test.Input != "" && e.unreadable(test.Input) {
			return test.Input
		}
	}
	return ""
}

// unreadable: there is something in it, and that is no text. An empty file is a fine example of a text.
func (e *Engine) unreadable(name string) bool {
	return py.Strip(e.content(name)) != "" && !e.isText(name)
}

func (e *Engine) waitFor(question string) error {
	e.State.Draft.For, e.State.Ask = question, "wait"
	return os.MkdirAll(filepath.Join(e.root, folder), 0o777)
}

func (e *Engine) takeTests(text string) error {
	s, d := &e.State, &e.State.Draft
	whole := strings.Trim(text, "\n")
	text = py.Strip(text)
	step := e.step()
	switch s.Ask {
	case "review":
		number, err := strconv.Atoi(text)
		switch {
		case one(text, []string{"ok", "okay", "yes", "y"}):
			e.enter(Approval)
		case err != nil || number < 1 || number > len(s.Steps):
			e.note("Please type ok, or a number from 1 to %d.", len(s.Steps))
		default:
			e.dropTests(&s.Steps[number-1])
			s.At, s.Ask = number-1, "kind"
		}
	case "kind":
		switch runs := worker.Runner(step.File) != ""; {
		case text == "1" && runs:
			*d, s.Ask = draft{Rejected: d.Rejected, Shows: d.Shows}, "input"
		case text == "2" && runs && e.noText(*step) != "":
			e.note("%s is no text, and the model can only write text, so no example of it would fit. With 1 you name another file.", e.noText(*step))
		case text == "2" && runs:
			*d, s.Ask = draft{Rejected: d.Rejected, Shows: d.Shows}, "proposal"
		case text == "3" && len(step.Tests) > 0:
			e.settle()
		case text == "3" && e.thereAlready(s.At):
			s.Ask = "words"
		case text == "3":
			e.settle()
			e.note("Only that %s is there will be tested. Nobody will check what is in it, so read it yourself when the work is done.", step.File)
		case !runs:
			e.note("Please type 3, or back.")
		default:
			e.note("Please type 1, 2 or 3.")
		}
	case "words":
		if doubt(text) {
			e.note("Nothing was taken. Type words that the finished %s has to contain, or `back` to change the checklist.", step.File)
			return nil
		}
		if text = oneLine(text); text == "" || strings.Contains(text, "`") {
			e.note("Please type one or more words, without the sign `.")
			return nil
		}
		step.Words = text
		if why := e.Try(step.check()); why != "" {
			step.Words = ""
			e.note("Not taken: %s.", why)
			return nil
		}
		e.settle()
		e.note("Tried it: these words are not in %s now, as it must be before the work. Nothing else in the file will be checked.", step.File)
	case "input":
		file, wait := e.named(text)
		switch {
		case doubt(text):
			e.note("Nothing was taken. Type an example of what %s is given, for instance a few lines like the ones you have. "+
				"`back` goes to the checklist. Should it really be given these words, put them into a file and type its name.", step.File)
			return nil
		case one(text, []string{"file"}):
			return e.waitFor("input")
		case wait:
			e.note("There is no file %s in the project.", text)
			return e.waitFor("input")
		case e.isFolder(text): // its name was taken for the text that goes in
			e.note("%s is a folder. Does all that is in it go in? Then press Enter now, and name the folder in the command that starts the program, as in `%s`. "+
				"Should the program really be given this word, put it into a file and type its name.", text, started(step.File, filepath.Clean(text)))
			return nil
		case file != "":
			e.note("The file %s goes in. It is used where it is.", file)
			d.InputFile = file
		default:
			d.Input = whole
		}
		s.Ask = "output"
	case "output":
		file, wait := e.named(text)
		switch {
		case text == "":
			e.note("Something has to come out, or there is nothing to compare.")
			return nil
		case doubt(text):
			e.note("Nothing was taken. Type what %s must print for the input above, as you would write the answer by hand. Not sure? `none` leaves this example, "+
				"`back` goes to the checklist. Should it really print these words, put them into a file and type its name.", step.File)
			return nil
		case one(text, []string{"none"}):
			s.Ask = "kind"
			return nil
		case one(text, []string{"file"}):
			return e.waitFor("output")
		case wait:
			e.note("There is no file %s in the project.", text)
			return e.waitFor("output")
		case file != "" && !e.isText(file):
			e.note("%s is no text, or it is empty. What a program prints can only be compared with a text.", file)
			return nil
		case file != "":
			d.AnswerIn = file
		default:
			d.Output = whole
		}
		d.By, s.Ask = "typed by you", "command"
		if file != "" {
			d.By = "from your file"
		}
	case "wait":
		names := []string{}
		entries, _ := os.ReadDir(filepath.Join(e.root, folder))
		for _, entry := range entries {
			names = append(names, folder+"/"+entry.Name())
		}
		if len(names) == 0 {
			e.note("There is nothing in %s/ yet.", folder)
		} else {
			e.note("In %s/ there is now: %s", folder, strings.Join(names, ", "))
		}
		s.Ask = d.For
	case "proposal":
		switch {
		case one(text, yesses):
			d.By, s.Ask = "proposed by the model, confirmed by you", "command"
		case one(text, []string{"edit"}):
			d.Output, s.Ask = "", "output"
		case one(text, noes):
			d.Rejected = append(d.Rejected, "input:\n"+d.Input+"\noutput:\n"+d.Output)
			*d, s.Ask = draft{Rejected: d.Rejected, Shows: d.Shows}, "kind"
			e.note("It is no test. 2 asks the model for another one; with 1 you type your own.")
		default:
			e.note("Please type yes, no or edit.")
		}
	case "command":
		if doubt(text) {
			e.note("Then press Enter: this is the usual way to start it.")
			return nil
		}
		if text != "" && !one(text, yesses) {
			said := oneLine(text)
			if strings.Contains(d.InputFile, " ") && strings.Contains(said, d.InputFile) && !gives(said, d.InputFile) {
				e.note("The name %s has a space in it, so it has to stand between quotes, as in `%s`.", d.InputFile, started(step.File, d.InputFile))
				return nil
			}
			if one(text, noes) {
				e.note("Then type the command that starts the program, as in `%s`.", started(step.File, d.InputFile))
				return nil
			}
			if _, known := worker.Compare(said, d.AnswerIn); !known || strings.Contains(said, "`") {
				e.note("It has to begin with %s, as in `%s`, and to be one command without | & ; { }.", worker.Runner(step.File), started(step.File, d.InputFile))
				return nil
			}
			if name := e.unknownProgram(said); name != "" {
				e.note("There is no program %s, and no step of the checklist makes it. It would be as in `%s`.", name, started(step.File, d.InputFile))
				return nil
			}
			if d.Input != "" && !gives(said, d.InputFile) { // a file of the project it may know by name, this one it cannot
				e.note("What you typed goes in from the file %s, and this command does not give it to the program. It would be as in `%s`.", d.InputFile, started(step.File, d.InputFile))
				return nil
			}
			d.Command = said
			return nil
		}
		return e.makeTest()
	case "another":
		number, err := strconv.Atoi(text)
		if err == nil && len(d.Gaps) > 0 && (number < 1 || number > len(d.Gaps)) {
			e.note("Please type a number from 1 to %d, y or n.", len(d.Gaps))
			return nil
		}
		if err == nil && len(d.Gaps) > 0 {
			gap := d.Gaps[number-1]
			if *d, s.Ask = (draft{Shows: &gap, Input: gap.Input}), "output"; gap.Input == "" {
				s.Ask = "kind"
			}
			return nil
		}
		switch word := strings.TrimRight(text, ".!"); {
		case one(word, []string{"y", "yes"}):
			*d, s.Ask = draft{}, "kind"
		case word == "" || one(word, noes):
			*d = draft{}
			e.settle()
		default: // "ok" or a typing mistake must not end the examples of this step
			e.note("Please type y for another example, or n when it is enough.")
		}
	}
	return nil
}

// settle goes on to the next step, or to the approval when this was the last one without an answer.
func (e *Engine) settle() {
	e.step().Settled = true
	if e.State.Draft, e.State.Ask = (draft{}), ""; !slices.ContainsFunc(e.State.Steps, func(s Step) bool { return !s.Settled }) {
		e.enter(Approval)
	}
}

// compare is the check for an example. That a message goes to the standard error, and with which exit code the program then ends, may be said
// anywhere: in the sentence of the step, too, and in the middle of a text that is too long for a question to the model.
func (e *Engine) compare(step Step, command, answerIn string) string {
	answer, _ := os.ReadFile(filepath.Join(e.root, answerIn))
	whole := func(text string, _ int) string { return text }
	return worker.CompareShown(e.said(whole)+step.Text, command, answerIn, string(answer))
}

// makeTest writes the files of the example and runs the comparison now, before there is any work: it has to fail. One that passes
// already would call the step done before it was begun.
func (e *Engine) makeTest() error {
	s, d := &e.State, &e.State.Draft
	made := []string{}
	for _, file := range [][2]string{{d.InputFile, d.Input}, {d.AnswerIn, d.Output}} {
		if file[1] == "" { // it is a file of the person, or there is none
			continue
		}
		path := filepath.Join(e.root, file[0])
		err := os.MkdirAll(filepath.Dir(path), 0o777)
		if err == nil {
			err = create(path, file[1]+"\n")
		}
		if err != nil {
			for _, name := range made {
				e.putAway(name)
			}
			if errors.Is(err, os.ErrExist) { // it came while we talked: other names
				if d.Command = ""; d.Input != "" {
					d.InputFile = ""
				}
				if d.Output != "" {
					d.AnswerIn = ""
				}
				e.note("%s is there by now, so the example gets another name.", file[0])
				return nil
			}
			return err
		}
		made = append(made, file[0])
	}
	check := e.compare(*e.step(), d.Command, d.AnswerIn)
	if why := e.Try(check); why != "" {
		for _, name := range made {
			e.putAway(name)
		}
		e.note("Not taken as a test: %s. A test has to fail before the work, or it proves nothing.", why)
		*d, s.Ask = draft{}, "kind"
		return nil
	}
	step := e.step()
	step.Tests = append(step.Tests, Test{Input: d.InputFile, Output: d.AnswerIn, Command: d.Command, Check: check, By: d.By, Made: made})
	e.note("Tried it: it fails now, as it must before the work. It is a test of this step.")
	*d, s.Ask = draft{}, "another"
	return e.keep("test", "step", s.At+1, "check", check, "by", step.Tests[len(step.Tests)-1].By)
}

func create(path, text string) error {
	out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o666)
	if err != nil {
		return err
	}
	_, err = out.WriteString(text)
	return errors.Join(err, out.Close())
}

// testsInWords are the steps, and under each what will be compared, and whose word it is.
func (e *Engine) testsInWords(before string) (rows []string) {
	for n, step := range e.State.Steps {
		rows = append(rows, fmt.Sprintf("%s%d. %s", before, n+1, step.Text))
		for _, test := range step.Tests {
			input := "nothing"
			if test.Input != "" {
				input = "`" + test.Input + "`"
			}
			rows = append(rows, fmt.Sprintf("%s   - test: %s → `%s` (%s), run as `%s`", before, input, test.Output, test.By, test.Command))
		}
		switch {
		case len(step.Tests) > 0:
		case step.Words != "":
			rows = append(rows, fmt.Sprintf("%s   - not checked: only that %q is in `%s` (typed by you)", before, step.Words, step.File))
		default:
			rows = append(rows, fmt.Sprintf("%s   - not checked: only that `%s` is there", before, step.File))
		}
	}
	return rows
}

package plan

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The first four stages: the problem, what is meant by it, a way to solve it, the checklist.

func (e *Engine) there(name string) bool {
	_, err := os.Stat(filepath.Join(e.root, name))
	return err == nil
}

// ---- PROBLEM

func (e *Engine) askProblem() Question {
	if e.State.Problem == "" {
		return Question{Ask: "What do you want to solve? Say it in your own words; an empty line ends it.", Long: true}
	}
	return Question{Show: "You said:\n" + indented(e.State.Problem), Ask: "Say it anew, or leave it as it is with an empty line.", Long: true}
}

func (e *Engine) takeProblem(text string) {
	switch s := &e.State; {
	case text == "" && s.Problem == "":
		e.note("Nothing was said yet. One sentence is enough to begin.")
		return
	case s.Problem != "" && (word.MatchString(text) || doubt(text) || one(text, yesses) || one(text, noes)): // "ok" means "leave it", and would take the plan away
		e.note("%q was not taken as a new problem. An empty line leaves it as it is; else say the problem anew in a sentence.", text)
		return
	case text != "" && text != s.Problem:
		s.Problem, s.Wrong, s.Asked, s.Chosen = text, nil, nil, 0
		e.forgetUnderstanding()
		s.Rounds = 0
	}
	e.enter(Understanding)
}

// ---- UNDERSTANDING

// forgetUnderstanding: what was built on it goes, too.
func (e *Engine) forgetUnderstanding() {
	s := &e.State
	s.Restated, s.OwnWords, s.On = nil, false, ""
	s.Options, s.Chosen, s.Research, s.Hint = nil, 0, Research{}, ""
	e.forgetSteps()
}

func (e *Engine) understand(ctx context.Context) error {
	s := &e.State
	if s.Restated == nil && !s.OwnWords {
		good, err := e.restate(ctx)
		if err != nil {
			return err
		}
		if s.Rounds++; !good {
			s.OwnWords = true
			e.note("The model gave no usable answer, %d times. We go on with your own words as they are.", mostTries)
		}
	}
	if s.Ask == "" {
		if s.Ask = "confirm"; s.Rounds >= mostRounds && s.Restated != nil {
			s.Ask = "own words"
		}
	}
	return nil
}

// open are the questions of the model that have no answer yet.
func (e *Engine) open() (out []string) {
	if e.State.Restated == nil {
		return nil
	}
	for _, question := range e.State.Restated.Questions {
		if !slices.ContainsFunc(e.State.Asked, func(a Answered) bool { return a.Question == question }) {
			out = append(out, question)
		}
	}
	return out
}

func (e *Engine) askUnderstanding() Question {
	s := e.State
	if s.Ask == "question" {
		return Question{Ask: e.open()[0] + "\n(an empty line: you do not know, or it does not matter)"}
	}
	show := "Your own words count:\n" + indented(strings.Join(append([]string{s.Problem}, s.Wrong...), "\n"))
	if !s.OwnWords {
		show = "The model understood:\n" + numbered(s.Restated.Understanding)
		if len(s.Restated.Assumptions) > 0 {
			show += "\nIt takes for granted:\n" + numbered(s.Restated.Assumptions)
		}
		if len(s.Restated.Questions) > 0 {
			show += "\nIt will ask you:\n" + numbered(s.Restated.Questions)
		}
	}
	if s.Ask == "own words" {
		return Question{Show: show + fmt.Sprintf("\n\nAfter %d tries the model still may not get it. A small model sometimes does not.", s.Rounds),
			Ask: "yes: it is right now / own: go on with your own words instead / or tell me what is wrong"}
	}
	return Question{Show: show, Ask: "Did I understand correctly? yes / or tell me what is wrong"}
}

// word is an answer of one short word or number, which tells the model nothing about what is wrong.
var word = regexp.MustCompile(`^([A-Za-z]{2,10}|[0-9]{1,3})[.!?]*$`)

func (e *Engine) takeUnderstanding(text string) {
	s := &e.State
	if s.Ask == "question" {
		if doubt(text) { // the question offers an empty line for this
			text = ""
		}
		s.Asked = append(s.Asked, Answered{e.open()[0], text})
		e.afterQuestions()
		return
	}
	switch {
	case text == "":
		e.note("Please say yes, or what is wrong.")
	case one(text, noes):
		e.note("What is wrong? Say it in your own words, as: the file is a PDF, not a text.")
	case s.Ask == "own words" && one(text, []string{"own", "own words"}):
		s.OwnWords, s.On = true, e.Now().Format("2006-01-02")
		s.Restated = nil
		e.enter(Options)
	case one(text, yesses):
		if s.On == "" {
			s.On = e.Now().Format("2006-01-02")
		}
		e.afterQuestions()
	case doubt(text):
		e.note("Nothing was taken. Compare the list with what you want: type yes when nothing in it is wrong, else say what differs. `back` changes what you asked for.")
	case word.MatchString(text): // "yess" or "nope" is no correction, and one that is taken stays in PLAN.md and TASK.md
		e.note("%q is neither yes nor what is wrong. Type yes, or say in a few words what is wrong.", text)
	default:
		s.Wrong = append(s.Wrong, text)
		e.forgetUnderstanding()
		s.Ask = ""
	}
}

func (e *Engine) afterQuestions() {
	if e.State.Ask = "question"; len(e.open()) == 0 {
		e.enter(Options)
	}
}

// ---- OPTIONS

func (e *Engine) findOptions(ctx context.Context) error {
	s := &e.State
	if s.Ask == "searching" || s.Options == nil {
		if !s.Research.Done { // else the talk was left while the model thought about the ways: the web is not asked a second time (P133)
			if err := e.research(ctx); err != nil {
				return err
			}
			s.Research.Done = true
			if err := e.save(); err != nil {
				return err
			}
		}
		good, err := e.propose(ctx)
		if err != nil {
			return err
		}
		if s.Hint = ""; good {
			e.changeWay(0)
		} else if s.Options == nil {
			e.note("The model proposed nothing usable, %d times. This is what you said yourself.", mostTries)
			s.Options = []Option{{Name: "As you said it", How: py.Head(oneLine(s.Problem), 400), Needs: []Need{}, Sources: []string{}}}
		} else {
			e.note("The model proposed nothing new, %d times. These are the ways from before.", mostTries)
		}
		s.Ask = "pick"
	}
	if s.Ask == "" {
		s.Ask = "pick"
	}
	return nil
}

func (o Option) shown() string {
	rows := []string{o.How}
	for _, need := range o.Needs {
		rows = append(rows, "needs "+need.String())
	}
	if o.Risk != "" {
		rows = append(rows, "risk: "+o.Risk)
	}
	for _, source := range o.Sources {
		rows = append(rows, "see "+source)
	}
	if o.Dropped > 0 {
		rows = append(rows, fmt.Sprintf("(%d of its links were made up by the model, and left out)", o.Dropped))
	}
	return strings.Join(rows, "\n     ")
}

func (e *Engine) askOptions() Question {
	s := e.State
	switch s.Ask {
	case "hint":
		return Question{Ask: "What should other ways look like? For example: without the internet, or: only with Python. An empty line: just others."}
	case "anyway":
		o := s.Options[s.Wanted-1]
		names := strings.Join(o.missing(), ", ")
		return Question{Show: fmt.Sprintf("%q needs what is not on this machine: %s.\nInstall it first, or the work cannot come out right. A program: brew install NAME (Mac), sudo apt install NAME (Linux). "+
			"A Python module: pip install NAME.", o.Name, names),
			Ask: "Take it, and install that before the work starts? yes / no"}
	}
	rows := []string{}
	if s.Research.Why != "" {
		rows = append(rows, s.Research.Why, "")
	}
	rows = append(rows, "Ways to solve it:")
	for n, o := range s.Options {
		mark := ""
		if s.Chosen == n+1 {
			mark = " (chosen before)"
		}
		rows = append(rows, fmt.Sprintf("  %d. %s%s\n     %s", n+1, o.Name, mark, o.shown()))
	}
	return Question{Show: strings.Join(rows, "\n"), Ask: "Which one? Its number / more: find other ways / back: the problem was not clear yet"}
}

// changeWay: the checklist belongs to the way that was chosen.
func (e *Engine) changeWay(number int) {
	if e.State.Chosen != number {
		e.State.Chosen = number
		e.forgetSteps()
	}
}

func (e *Engine) takeOption(text string) {
	s := &e.State
	word, rest, _ := strings.Cut(text, " ")
	switch number, err := strconv.Atoi(strings.TrimRight(text, ".")); {
	case s.Ask == "hint":
		if s.Hint = text; text == "" {
			s.Hint = "something else"
		}
		s.Ask, s.Research.Done = "searching", false
	case s.Ask == "anyway" && one(text, yesses):
		e.changeWay(s.Wanted)
		e.enter(Checklist)
	case s.Ask == "anyway":
		s.Ask = "pick"
	case strings.EqualFold(word, "more"):
		if s.Ask = "hint"; rest != "" {
			s.Hint, s.Ask, s.Research.Done = strings.TrimSpace(rest), "searching", false
		}
	case err != nil || number < 1 || number > len(s.Options):
		e.note("Please give a number from 1 to %d, or `more`, or `back`.", len(s.Options))
	case len(s.Options[number-1].missing()) > 0:
		s.Wanted, s.Ask = number, "anyway"
	default:
		e.changeWay(number)
		e.enter(Checklist)
	}
}

// ---- CHECKLIST

// forgetSteps takes the steps away with their tests. What was written for the tests is kept among the records: a person has typed it.
func (e *Engine) forgetSteps() {
	for n := range e.State.Steps {
		e.dropTests(&e.State.Steps[n])
	}
	e.State.Steps = nil
}

func (e *Engine) dropTests(step *Step) {
	kept, left := "", false
	for _, test := range step.Tests {
		for _, name := range test.Made {
			switch {
			case e.handOn(name, step):
			case strings.Contains(e.content("TASK.md"), name): // it can be worked on, or wait in the queue, until another one is written
				e.State.Left, left = append(e.State.Left, name), true
			default:
				kept = e.putAway(name)
			}
		}
	}
	if left {
		e.note("The examples of the step that was changed do not count any more in this plan. Their files stay until you approve it, because the TASK.md that is there is measured with them.")
	}
	if kept != "" {
		e.note("The examples of the step that was changed do not count any more. They are kept in %s.", kept)
	}
	step.Tests, step.Words, step.Settled, step.Written = nil, "", false, ""
}

// handOn leaves a file to a test of another step that uses it too, as the person can name the input of an earlier step.
func (e *Engine) handOn(name string, from *Step) bool {
	for n := range e.State.Steps {
		if step := &e.State.Steps[n]; step != from {
			for k := range step.Tests {
				if test := &step.Tests[k]; test.Input == name || test.Output == name {
					test.Made = append(test.Made, name)
					return true
				}
			}
		}
	}
	return false
}

func (e *Engine) putAway(name string) string {
	aside := e.path("plan-dropped")
	if os.MkdirAll(aside, 0o777) != nil {
		return ""
	}
	for n := 0; ; n++ {
		to := filepath.Join(aside, filepath.Base(name))
		if n > 0 {
			to += "." + strconv.Itoa(n)
		}
		if _, err := os.Lstat(to); err == nil {
			continue
		}
		os.Rename(filepath.Join(e.root, name), to)
		return filepath.Join(".untildone", "plan-dropped")
	}
}

func (e *Engine) split(ctx context.Context) error {
	s := &e.State
	if s.Steps == nil {
		good, err := e.steps(ctx)
		if err != nil {
			return err
		}
		if !good {
			words := oneLine(s.Problem)
			s.Steps = []Step{{Text: words, File: e.fileIn(words, "")}}
			e.note("The model gave no usable steps, %d times. Your own words are the one step now; change it with `edit 1`, or `add` others.", mostTries)
		}
	}
	if s.Ask == "" {
		s.Ask = "list"
	}
	return nil
}

func (e *Engine) shownSteps() string {
	rows := []string{"The checklist:"}
	for n, step := range e.State.Steps {
		makes := "makes " + step.File
		if step.File == "" {
			makes = fmt.Sprintf("DOES NOT SAY WHICH FILE IT MAKES. Say it with: edit %d", n+1)
		}
		rows = append(rows, fmt.Sprintf("  %d. %s\n     %s", n+1, step.Text, makes))
	}
	if len(e.State.Steps) == 0 {
		rows = append(rows, "  (empty)")
	}
	return strings.Join(rows, "\n")
}

func (e *Engine) askChecklist() Question {
	s := e.State
	const say = "One sentence that names the file it makes, as: Write sum.py: prints the sum of the numbers in orders.csv"
	switch s.Ask {
	case "edit":
		return Question{Show: fmt.Sprintf("Step %d is now:\n  %s", s.Place, s.Steps[s.Place-1].Text), Ask: "Type it anew. " + say}
	case "where":
		return Question{Ask: fmt.Sprintf("Which number shall the new step have? 1 to %d; an empty line: the last", len(s.Steps)+1)}
	case "new":
		return Question{Ask: "What is done in this step? " + say}
	}
	return Question{Show: e.shownSteps(), Ask: "ok: this is the list / " + strings.Join(listWords(len(s.Steps)), " / ")}
}

// listWords are the words that change a list of this many steps.
func listWords(steps int) []string {
	switch steps {
	case 0:
		return []string{"add"}
	case 1:
		return []string{"edit 1 (or just 1): change it", "delete 1", "add"}
	}
	return []string{"edit 2 (or just 2): change step 2", "delete 2", "add", "move 2 1: put step 2 first"}
}

var command = regexp.MustCompile(`(?s)^(edit|change|delete|remove|add|move)\b\s*(\d+)?(?:\s+(?:to\s+)?(\d+)\s*$)?\s*(.*)$`)

func (e *Engine) takeChecklist(text string) error {
	s := &e.State
	switch s.Ask {
	case "edit":
		if text == "" {
			e.note("Step %d stays as it is.", s.Place)
		} else if !e.edit(s.Place, text) {
			return nil // asked again
		}
		s.Ask = "list"
		return nil
	case "where":
		number, err := strconv.Atoi(text)
		if text == "" {
			number, err = len(s.Steps)+1, nil
		}
		if err != nil || number < 1 || number > len(s.Steps)+1 {
			e.note("There is no place %q.", text)
			return nil
		}
		s.Place, s.Ask = number, "new"
		return nil
	case "new":
		if text != "" {
			s.Steps = slices.Insert(s.Steps, s.Place-1, Step{Text: oneLine(text), File: e.fileIn(oneLine(text), "")})
		}
		s.Ask = "list"
		return nil
	}
	if one(text, []string{"ok", "okay", "yes", "y"}) {
		for n, step := range s.Steps {
			switch name := filepath.Clean(step.File); {
			case step.File == "":
				e.note("Step %d does not name the file it makes, so nobody could see whether it is done. Say it with: edit %d", n+1, n+1)
			case strings.EqualFold(name, "PLAN.md") || strings.EqualFold(name, "TASK.md"): // it is there when the work begins
				e.note("Step %d makes %s, which this talk writes itself, so the step would count as done before it is begun. Give its file another name with: edit %d", n+1, step.File, n+1)
			}
		}
		if len(s.Steps) == 0 {
			e.note("The list is empty. Put a step into it with: add")
		}
		if len(s.Notes) == 0 {
			e.enter(Tests)
		}
		return nil
	}
	if number, err := strconv.Atoi(strings.TrimRight(text, ".")); err == nil && number >= 1 && number <= len(s.Steps) {
		s.Place, s.Ask = number, "edit"
		return nil
	}
	m := command.FindStringSubmatch(strings.ToLower(py.Head(text, 40)))
	if m == nil {
		words := []string{"ok"}
		for _, one := range listWords(len(s.Steps)) {
			one, _, _ = strings.Cut(one, ":")
			one, _, _ = strings.Cut(one, " (")
			words = append(words, one)
		}
		e.note("Please type one of: %s.", strings.Join(words, ", "))
		return nil
	}
	word, number := m[1], 0
	number, _ = strconv.Atoi(m[2])
	if word == "add" {
		s.Ask = "where"
		return nil
	}
	if number < 1 || number > len(s.Steps) {
		numbers := fmt.Sprintf("The numbers go from 1 to %d", len(s.Steps))
		if len(s.Steps) == 1 {
			numbers = "There is only step 1"
		}
		e.note("There is no step %q. %s, as in: %s 1", m[2], numbers, word)
		return nil
	}
	switch word {
	case "edit", "change":
		s.Place, s.Ask = number, "edit"
		if said := strings.SplitN(text, m[2], 2)[1]; py.Strip(said) != "" { // "edit 2 Write sum.py: ..." in one go
			if e.edit(number, py.Strip(said)) {
				s.Ask = "list"
			}
		}
	case "delete", "remove":
		e.dropTests(&s.Steps[number-1])
		s.Steps = slices.Delete(s.Steps, number-1, number)
	case "move":
		to, _ := strconv.Atoi(m[3])
		if to < 1 || to > len(s.Steps) {
			other := 1
			if number == 1 {
				other = min(2, len(s.Steps))
			}
			e.note("Please say where to: move %d %d", number, other)
			return nil
		}
		step := s.Steps[number-1]
		s.Steps = slices.Insert(slices.Delete(s.Steps, number-1, number), to-1, step)
	}
	return nil
}

// edit gives a step other words. Its tests stay when it still makes the same file. Words that name no file are not taken: false.
func (e *Engine) edit(number int, words string) bool {
	step := &e.State.Steps[number-1]
	words = oneLine(words)
	file := e.fileIn(words, step.File)
	if file == "" {
		name := step.File
		if name == "" {
			name = "sum.py"
		}
		e.note("Step %d is not changed: your sentence names no file. Write it as: Write %s: and then what it does. An empty line leaves the step as it was.", number, name)
		return false
	}
	step.Text = words
	if file != step.File {
		e.dropTests(step)
		step.File = file
	}
	for n := range step.Tests { // the new words can say how the program refuses what the example shows
		test := &step.Tests[n]
		test.Check = e.compare(*step, test.Command, test.Output)
	}
	return true
}

func indented(text string) string { return "  " + strings.ReplaceAll(text, "\n", "\n  ") }

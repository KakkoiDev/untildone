// Package plan is the talk with a person that ends in a plan: the problem, what is meant by it, a way to solve it, a checklist, and
// tests. It knows no terminal: Next gives a question, Answer takes what the person says, and the state is saved after every answer. So
// the command, a screen and a web page can all drive the same talk.
//
// It is made for a weak model. The questions and their order are fixed here. The model only proposes, and nothing it proposes becomes
// part of the plan, or a test, before the person has said yes to it.
package plan

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The stages, in their order.
const (
	Problem       = "PROBLEM"
	Understanding = "UNDERSTANDING"
	Options       = "OPTIONS"
	Checklist     = "CHECKLIST"
	Tests         = "TESTS"
	Approval      = "APPROVAL"
	written       = "WRITTEN" // PLAN.md and TASK.md are there; only the queue is left
)

var Stages = []string{Problem, Understanding, Options, Checklist, Tests, Approval}

// what each stage is for, in two sentences
var helpOf = map[string]string{
	Problem:       "Here you say what you want to have solved, in your own words. What goes in, what must come out, and what you tried already help most.",
	Understanding: "The model says back what it understood, so that a mistake shows now and not after a night of work. Say what is wrong until it is right.",
	Options:       "Here you choose how to solve it, from two or three ways. The tool looks on this machine whether the programs that each way needs are there; `more` finds other ways.",
	Checklist:     "This is the list that the model will work through, one step after the other, without you. Small steps that each make one file work best; change the list until you would hand it to a beginner.",
	Tests:         "A test is an example whose right answer you know: the work goes on until the program prints exactly that. What has no test is not checked by anybody.",
	Approval:      "Read the plan as a whole; nothing is worked on before your yes. After it PLAN.md is there for you, and TASK.md for the model.",
	written:       "The plan is approved and written. Nothing is built yet: the command below starts the work.",
}

var (
	ErrQuit = errors.New("the person has stopped; the plan is kept")

	yesses = []string{"y", "yes", "ok", "yes."}
	noes   = []string{"n", "no", "no."}
)

const (
	mostRounds = 5 // of saying back what was understood
	mostTries  = 3 // for one answer of the model that can be used
	folder     = "examples"
)

// Question is what the person is asked next.
type Question struct {
	Stage  string
	Number int      // of the stage, from 1 to 6
	Name   string   // of this question in its stage
	Notes  []string // what came of the last answer
	Show   string   // to read before the answer
	Ask    string
	Long   bool // the answer may have many lines
	Done   bool // nothing is asked any more
}

// Said is something that was said, and when.
type Said struct {
	Time string `json:"time"`
	To   string `json:"to"` // the question
	Text string `json:"text"`
}

type Restated struct {
	Understanding []string `json:"understanding"`
	Assumptions   []string `json:"assumptions"`
	Questions     []string `json:"questions"`
}

type Answered struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

type Need struct {
	Name    string `json:"name"`
	Checked bool   `json:"checked"` // false: it is no name that can be looked up
	Found   string `json:"found"`   // "program", "Python module"; "": missing
}

func (n Need) String() string {
	switch {
	case !n.Checked:
		return n.Name + ": not checked"
	case n.Found == "":
		return n.Name + ": MISSING on this machine"
	}
	return n.Name + ": found (" + n.Found + ")"
}

type Option struct {
	Name    string   `json:"name"`
	How     string   `json:"how"`
	Needs   []Need   `json:"needs"`
	Risk    string   `json:"risk"`
	Sources []string `json:"sources"`
	Dropped int      `json:"dropped"` // links that the model made up
}

func (o Option) missing() (names []string) {
	for _, need := range o.Needs {
		if need.Checked && need.Found == "" {
			names = append(names, need.Name)
		}
	}
	return names
}

// Test is an example: this goes in, that must come out.
type Test struct {
	Input   string   `json:"input"`  // the name of a file; "": the program needs none
	Output  string   `json:"output"` // the name of a file
	Command string   `json:"command"`
	Check   string   `json:"check"`
	By      string   `json:"by"`   // whose word it is
	Made    []string `json:"made"` // the files that were written for it here
}

type Step struct {
	Text    string `json:"text"`
	File    string `json:"file"` // what it makes; "": it does not say
	Tests   []Test `json:"tests"`
	Words   string `json:"words"`             // must be in the file, when that it is there would prove nothing
	Settled bool   `json:"settled"`           // the person has said how it is tested
	Written string `json:"written,omitempty"` // its text in the TASK.md that is there
}

// draft is an example that is not a test yet.
type draft struct {
	Input     string   `json:"input"` // what was typed, or proposed
	InputFile string   `json:"input_file"`
	Output    string   `json:"output"`
	AnswerIn  string   `json:"output_file"`
	Command   string   `json:"command"`
	By        string   `json:"by"`
	For       string   `json:"for"` // the question that waits for a file
	Rejected  []string `json:"rejected"`
	Named     bool     `json:"named"`
	Looked    bool     `json:"looked,omitempty"` // it was asked what the examples leave out
	Gaps      []Gap    `json:"gaps,omitempty"`
	Shows     *Gap     `json:"shows,omitempty"` // the gap that this example is for
}

// State is all that is known, as it is in plan.json.
type State struct {
	Version  int        `json:"version"`
	Stage    string     `json:"stage"`
	Ask      string     `json:"ask"`   // the question in the stage; "": to be found out
	Notes    []string   `json:"notes"` // for the next question
	Problem  string     `json:"problem"`
	Wrong    []string   `json:"corrections"`
	Rounds   int        `json:"rounds"`
	Restated *Restated  `json:"restated"`
	OwnWords bool       `json:"own_words"` // the model did not get it: the problem stands as the person said it
	Asked    []Answered `json:"asked"`
	On       string     `json:"confirmed_on"`
	Hint     string     `json:"hint"` // for the next search
	Research Research   `json:"research"`
	WebNote  string     `json:"web_note"` // what the search said about itself, shown once
	Options  []Option   `json:"options"`
	Chosen   int        `json:"chosen"` // from 1; 0: none
	Wanted   int        `json:"wanted"` // to be confirmed, because something is missing
	Steps    []Step     `json:"steps"`
	At       int        `json:"at"` // the step that is spoken of
	Place    int        `json:"place"`
	Draft    draft      `json:"draft"`
	Replace  []string   `json:"replace"` // files that may be replaced
	Queued   bool       `json:"queued"`
	Left     []string   `json:"left,omitempty"` // examples that do not count any more, and that the TASK.md that is there still needs

	Answers   []Said `json:"answers"`
	Proposals []Said `json:"proposals"`
	Searches  []Done `json:"searches"`
}

// Tools is what the talk needs from outside.
type Tools struct {
	Ask   func(ctx context.Context, prompt string, shape *py.Object, try int) (string, error) // the model; an error means that the server is gone
	Web   Web                                                                                 // nil: no search
	NoWeb string                                                                              // why there is none; "" when it was switched off
	Room  int                                                                                 // characters of text from the web that fit into a question
	Find  func(ctx context.Context, name string) string                                       // the kind of a tool on this machine, "" when it is missing
	Try   func(check string) string                                                           // why a check is useless now; "" when it runs, and fails as it should
	Files func() string                                                                       // the files of the project, for the model
	Queue func() error                                                                        // puts TASK.md in line
	Alone func() (release func(), ok bool)                                                    // takes the folder for a moment; false: a run works in it. nil: nobody else can
	Say   func(text string)                                                                   // what goes on while the person waits
	Now   func() time.Time
}

// Engine is one talk about one project folder.
type Engine struct {
	Tools
	State State
	Began bool // false: this goes on with a talk from before
	root  string
}

// Open goes on with the talk of a project folder, or begins one. root/.untildone has to be there.
func Open(root string, tools Tools) (*Engine, error) {
	e := &Engine{Tools: tools, root: root}
	data, err := os.ReadFile(e.path("plan.json"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		e.fresh()
		return e, nil
	case err != nil:
		return nil, err
	}
	if err := json.Unmarshal(data, &e.State); err != nil || !slices.Contains(append(slices.Clone(Stages), written), e.State.Stage) {
		return nil, fmt.Errorf("%s cannot be read. To begin a new plan, move it away", e.path("plan.json"))
	}
	if e.State.Chosen > len(e.State.Options) { // left by a version that forgot the ways and not the choice
		e.State.Chosen = 0
	}
	if e.State.Stage == Approval && e.State.Ask == "approve" {
		e.State.Ask = "" // the files may be others by now: the checks are tried once more before a yes counts
	}
	if e.State.Stage == written && e.State.Ask == "end" {
		e.State.Ask = "again"
	}
	return e, nil
}

func (e *Engine) fresh() { e.State, e.Began = State{Version: 1, Stage: Problem}, true }

func (e *Engine) path(name string) string { return filepath.Join(e.root, ".untildone", name) }

func (e *Engine) save() error {
	value, err := plain(e.State)
	if err != nil {
		return err
	}
	return task.WriteJSON(e.path("plan.json"), value)
}

// plain is a value as the writer of our records knows it, which has no use for structs.
func plain(value any) (any, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	return py.Loads(string(data))
}

func (e *Engine) time() string { return e.Now().Format(time.RFC3339) }

// keep adds a line to plan.jsonl, where a person can read later who said what.
func (e *Engine) keep(event string, pairs ...any) error {
	for n := 1; n < len(pairs); n += 2 {
		value, err := plain(pairs[n])
		if err != nil {
			return err
		}
		pairs[n] = value
	}
	out, err := task.OpenLog(e.path("plan.jsonl"))
	if err != nil {
		return err
	}
	_, err = out.WriteString(py.Dumps(py.NewObject(append([]any{"time", e.time(), "event", event, "stage", e.State.Stage}, pairs...)...), false) + "\n")
	return errors.Join(err, out.Close())
}

func (e *Engine) note(format string, args ...any) {
	e.State.Notes = append(e.State.Notes, fmt.Sprintf(format, args...))
}

func (e *Engine) enter(stage string) { e.State.Stage, e.State.Ask, e.State.Draft = stage, "", draft{} }

// Next gives the question that is open now. It may ask the model and the web first, which takes long; after a stop the same question
// comes again, and what the model had said already is not asked again.
func (e *Engine) Next(ctx context.Context) (Question, error) {
	for {
		stage, ask := e.State.Stage, e.State.Ask
		if err := e.prepare(ctx); err != nil {
			return Question{}, errors.Join(err, e.save())
		}
		if e.State.Stage == stage && e.State.Ask == ask {
			break
		}
	}
	q := e.question()
	q.Stage, q.Name, q.Notes = e.State.Stage, e.State.Ask, e.State.Notes
	q.Number = min(slices.Index(append(slices.Clone(Stages), written), q.Stage)+1, len(Stages))
	if err := e.save(); err != nil {
		return q, err
	}
	if q.Done {
		return q, nil
	}
	return q, e.keep("question", "name", q.Name, "notes", q.Notes, "show", q.Show, "ask", q.Ask)
}

// Command says whether an answer is one of the words that work everywhere.
func Command(text string) bool {
	return slices.Contains([]string{"back", "quit", "?"}, strings.ToLower(py.Strip(text)))
}

func one(text string, words []string) bool {
	return slices.Contains(words, strings.ToLower(py.Strip(text)))
}

// Answer takes what the person says to the question of Next. ErrQuit: they want to stop; everything is kept.
func (e *Engine) Answer(ctx context.Context, text string) error {
	text = py.Newlines(strings.ToValidUTF8(text, "?"))
	e.State.Answers = append(e.State.Answers, Said{e.time(), e.State.Stage + "/" + e.State.Ask, text})
	if err := e.keep("answer", "to", e.State.Ask, "text", text); err != nil {
		return err
	}
	e.State.Notes = nil
	word := strings.ToLower(py.Strip(text))
	var err error
	switch {
	case word == "quit" && e.State.Ask == "queue": // the plan is there already: this only means no
		err = e.answer(ctx, "n")
	case word == "quit":
		err = ErrQuit
	case word == "?":
		e.note("%s", helpOf[e.State.Stage])
	case word == "back":
		e.back()
	default:
		err = e.answer(ctx, text)
	}
	return errors.Join(err, e.save())
}

func (e *Engine) back() {
	switch at := slices.Index(Stages, e.State.Stage); {
	case e.State.Stage == written:
		e.enter(Approval)
	case at == 0:
		e.note("This is the first stage; there is nothing before it. `quit` stops.")
	case e.State.Stage == Approval:
		e.enter(Tests)
	default:
		e.enter(Stages[at-1])
	}
}

// prepare finds out what to ask, and gets from the model and the machine what the question needs.
func (e *Engine) prepare(ctx context.Context) error {
	s := &e.State
	switch s.Stage {
	case Problem:
		s.Ask = "problem"
	case Understanding:
		return e.understand(ctx)
	case Options:
		return e.findOptions(ctx)
	case Checklist:
		return e.split(ctx)
	case Tests:
		return e.prepareTest(ctx)
	case Approval:
		e.tryAll()
	}
	return nil
}

func (e *Engine) question() Question {
	switch e.State.Stage {
	case Problem:
		return e.askProblem()
	case Understanding:
		return e.askUnderstanding()
	case Options:
		return e.askOptions()
	case Checklist:
		return e.askChecklist()
	case Tests:
		return e.askTests()
	}
	return e.askApproval()
}

func (e *Engine) answer(ctx context.Context, text string) error {
	switch e.State.Stage {
	case Problem:
		e.takeProblem(py.Strip(text))
	case Understanding:
		e.takeUnderstanding(py.Strip(text))
	case Options:
		e.takeOption(py.Strip(text))
	case Checklist:
		return e.takeChecklist(py.Strip(text))
	case Tests:
		return e.takeTests(text)
	default:
		return e.takeApproval(py.Strip(text))
	}
	return nil
}

// doubt says whether the whole answer is that the person does not know. It asks for help and is no answer to keep.
func doubt(text string) bool {
	words := strings.TrimRight(strings.ReplaceAll(strings.Join(strings.Fields(strings.ToLower(text)), " "), "\u2019", "'"), " .!?")
	return slices.Contains([]string{"i don't know", "i dont know", "i do not know", "don't know", "dont know", "do not know", "no idea", "not sure", "i'm not sure", "i am not sure", "idk", "help"}, words)
}

func oneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

// clip keeps the beginning and the end of a long text.
func clip(text string, most int) string {
	if py.Len(text) <= most {
		return text
	}
	return py.Head(text, most*3/4) + "\n[...]\n" + py.Tail(text, most/4)
}

func numbered(lines []string) string {
	rows := make([]string, len(lines))
	for n, line := range lines {
		rows[n] = fmt.Sprintf("  %d. %s", n+1, line)
	}
	return strings.Join(rows, "\n")
}

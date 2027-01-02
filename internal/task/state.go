// Package task holds the assignment, and the state that outlives any conversation or process.
package task

import (
	"math"
	"math/big"
	"reflect"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// State is state.json. What another version wrote into it and this one does not know stays where it is.
//
// A key marked omitempty is only written when it is set: "not there" and "empty" mean the same to every reader, except where the
// type is a pointer or a list that can be nil.
type State struct {
	Goal        string   `json:"goal"`
	Created     float64  `json:"created"`
	Status      string   `json:"status"` // running, done, finished, incomplete, not started
	Protect     []string `json:"protect"`
	Guarded     []string `json:"guarded,omitempty"` // files that were protected during the work, for the runs to come
	Config      Config   `json:"config"`
	Seed        int      `json:"seed"`
	Turns       int      `json:"turns"`
	Notes       []string `json:"notes"`
	Steps       []*Step  `json:"steps"`
	Plans       int      `json:"plans,omitempty"`
	Why         string   `json:"why,omitempty"`
	Model       string   `json:"model,omitempty"`
	Trouble     string   `json:"trouble,omitempty"` // what the worker waits for: a server that is gone, says nothing or fails every request
	Ended       float64  `json:"ended,omitempty"`
	RunBegan    float64  `json:"run_began,omitempty"`      // when the run that works now, or the last one, began
	TimeUp      *bool    `json:"time_up,omitempty"`        // see RanOut; only when the times on the wall say otherwise
	Worked      float64  `json:"worked,omitempty"`         // seconds of all runs before that one; a pause between two is no work
	NotCompared []string `json:"not_compared,omitempty"`   // an example of the person that no check looked at
	YesTo       []string `json:"yes_to,omitempty"`         // of those: what the person has looked at and said to be right (--accept)
	YesOf       string   `json:"yes_of,omitempty"`         // the programs of which they said so
	YesSaw      string   `json:"yes_saw,omitempty"`        // all programs as they were at that moment: one that is changed before the next run is another
	SameAlways  []string `json:"same_always,omitempty"`    // what goes in (files, or the arguments) and changed nothing in what the finished program prints
	Looked      []string `json:"looked,omitempty"`         // what the last look at the finished program saw
	Ruined      []string `json:"ruined,omitempty"`         // files of the person that the model itself changed, not a program (the rule data-afresh)
	EmptyBreaks []string `json:"empty_breaks,omitempty"`   // files of the example: the task speaks of an empty one, and the program breaks off on it
	OnlyOwn     bool     `json:"only_own_tests,omitempty"` // only tests of the model prove the work
	OwnSteps    []int    `json:"only_own_steps,omitempty"` // the steps that made a program which only a test of the model proves
	Drafted     bool     `json:"drafted,omitempty"`        // the checks of the TASK.md are from `untildone draft`, and nobody said that they are right
	LookSkipped bool     `json:"look_skipped,omitempty"`   // a compared program could not be tried on other input before the run ended
	Agreed      string   `json:"agreed,omitempty"`         // what the parts of the program have for each other
	Unrun       []Place  `json:"unrun,omitempty"`          // where the finished program says something that no check made it say
	RulesTried  bool     `json:"rules_tried,omitempty"`    // the rules of the task were tried once
	RulesBegan  int      `json:"rules_began,omitempty"`    // how often that was begun: a worker can be killed in the middle
	RulesAnew   bool     `json:"rules_anew,omitempty"`     // another run began since: what was interrupted before it does not count in rules_began
	RulesLeft   []string `json:"rules_left,omitempty"`     // rules of the task whose turn did not come
	RulesAgain  []string `json:"rules_again,omitempty"`    // rules that a case found broken and that got their second look (broken-again)
	Unsure      string   `json:"unsure,omitempty"`         // why nobody can be sure of a run whose checks all pass: rules that were not tried
	Reworks     int      `json:"reworks,omitempty"`        // rounds of --rework so far
	Yours       []string `json:"yours,omitempty"`          // what a person changed since the last run, until the worker has seen it
	Theirs      []string `json:"theirs,omitempty"`         // the tests among them, of all runs: they are protected like those from before the task
	Spoiled     int      `json:"spoiled,omitempty"`        // how often the search for weak checks was begun and not ended

	read *py.Object
}

type Step struct {
	ID        int      `json:"id"`
	Text      string   `json:"text"`
	Check     string   `json:"check"`
	CheckFrom string   `json:"check_from"` // user, model, file, none, or "" = not decided
	Status    string   `json:"status"`     // todo, active, done, settled
	Attempts  int      `json:"attempts"`
	Turns     int      `json:"turns"`
	Tried     []string `json:"tried"`
	LastCheck string   `json:"last_check"`
	LastSaid  string   `json:"last_said,omitempty"` // what the model said last in this attempt, when nothing was changed after it

	Asked          int      `json:"asked,omitempty"`
	Folder         string   `json:"folder,omitempty"`
	RejectedChecks []string `json:"rejected_checks,omitempty"`
	Another        bool     `json:"another,omitempty"` // a new round may ask the model for a check once more, although one was rejected
	CheckTurn      float64  `json:"check_turn,omitempty"`
	Dropped        string   `json:"dropped,omitempty"`      // the first check of the model that failed for so long that it was given up
	DroppedSaid    string   `json:"dropped_said,omitempty"` // what it said last
	Score          []int    `json:"score,omitempty"`
	Aim            Aim      `json:"aim,omitempty"`
	Best           []int    `json:"best,omitempty"`
	Far            string   `json:"far,omitempty"` // the command at which the check failed when it came farthest
	Saved          int      `json:"saved,omitempty"`
	Began          string   `json:"began,omitempty"`
	Creates        []string `json:"creates,omitempty"` // nil: not looked at yet
	Since          int      `json:"since,omitempty"`
	Touched        []string `json:"touched,omitempty"`
	Made           []string `json:"made,omitempty"` // the programs it had made when it ended as done
	LastEdit       string   `json:"last_edit,omitempty"`
	Cleaned        int      `json:"cleaned,omitempty"`
	Clashes        int      `json:"clashes,omitempty"`
	Draws          float64  `json:"draws,omitempty"`
	Line           *int     `json:"line,omitempty"`
	Fails          int      `json:"fails,omitempty"`
	Regressed      int      `json:"regressed,omitempty"`
	Unsteady       bool     `json:"unsteady,omitempty"`   // its program was right, and then wrong for the same input: a check that passes once proves nothing until there was work on it
	WrongWith      string   `json:"wrong_with,omitempty"` // the programs, or all files, as they were then
	Rounds         int      `json:"rounds,omitempty"`     // how often it was taken up again after it was given up
	Reached        []int    `json:"reached,omitempty"`    // how far its check had come when it was last taken up again
	Final          bool     `json:"final,omitempty"`      // given up for a reason that more tries do not change
	Before         float64  `json:"before,omitempty"`     // the tries it had when it was taken up again
	Farthest       float64  `json:"farthest,omitempty"`   // the tries when its check last got farther than its record
	Record         []int    `json:"record,omitempty"`     // the farthest its check ever got, also before it began again
	Cost           float64  `json:"cost,omitempty"`
	Prints         []string `json:"prints,omitempty"`
	Owed           []Owed   `json:"owed,omitempty"`     // files that the model replaced by something of its own; they were put back
	Rewrites       bool     `json:"rewrites,omitempty"` // the check wants another content than the moved file has: then nothing is owed
	Doubts         int      `json:"doubts,omitempty"`   // how often a file was put back that the step does not plainly move
	Empty          bool     `json:"empty,omitempty"`
	Ticked         bool     `json:"ticked,omitempty"`    // [x] in the TASK.md, and no check: done, the user says
	Weak           []string `json:"weak,omitempty"`      // how the result could be wrong without the check noticing
	Given          []string `json:"given,omitempty"`     // the files of the user that a planned step names, when it names nothing else
	Said           string   `json:"said,omitempty"`      // what the person said about the result when they asked for more work
	Suspected      bool     `json:"suspected,omitempty"` // repairs cases that the model thought up, after everything had passed
	Earlier        int      `json:"earlier,omitempty"`   // the attempts it had when a person asked for more work
	Spared         int      `json:"spared,omitempty"`    // so many of its attempts do not count against --attempts: a person asked for more work after them
	Waits          bool     `json:"waits,omitempty"`     // repairs a program that waits for somebody to type something
	Prove          bool     `json:"prove,omitempty"`     // it was finished and nothing tested it: a test for it is to be written
	Trying         string   `json:"trying,omitempty"`    // the file of that test, while it is being written
	Heard          int      `json:"heard,omitempty"`     // so many of the files that this is about were asked for
	Added          bool     `json:"added,omitempty"`     // a step that came with it: it is not in the TASK.md
	NoTests        bool     `json:"no_tests,omitempty"`  // its check starts tests, and passed without one
	OwnCheck       bool     `json:"own_check,omitempty"` // so is its check
	Replaced       string   `json:"replaced,omitempty"`  // the check of the TASK.md in whose place OwnCheck is
	PartOf         string   `json:"part_of,omitempty"`   // the program that puts this part together with others
	Apart          bool     `json:"apart,omitempty"`     // a part that its program does not use, so that the program proves nothing of it
	Typed          bool     `json:"typed,omitempty"`     // its check came with --check of `run`: somebody typed it, no plan wrote it into a task file
	Unused         bool     `json:"unused,omitempty"`    // its check only looks whether its program is there, and no later check that tests something runs or loads that program
	Away           bool     `json:"away,omitempty"`      // a step of a plan that only deletes a file: that it is gone proves it
	OnlyEnd        bool     `json:"only_end,omitempty"`  // what its check compares is right; it fails because a command in front of its | ended with an error
	NoWork         string   `json:"no_work,omitempty"`   // why there is nothing to do for it: the step is done, and nobody worked on it

	Wrote map[string][]string `json:"wrote,omitempty"` // by its check: the files that the check has written

	read *py.Object
}

// Owed is a file that has to arrive in another place, as it was when the step began.
type Owed struct {
	From string `json:"from"`
	To   string `json:"to"`
	Must bool   `json:"must,omitempty"` // the step says so; else it only must not be lost
}

// Aim is what a failing check says about the next action: this file must go, or this file lacks this text.
type Aim struct {
	Gone string `json:"gone,omitempty"`
	File string `json:"file,omitempty"`
	Text string `json:"text"`
}

type Config struct {
	URL          string  `json:"url"`
	Model        string  `json:"model"`
	APIKey       string  `json:"api_key"` // never written
	ServerCmd    string  `json:"server_cmd"`
	Deadline     float64 `json:"deadline"`
	MaxAttempts  int     `json:"max_attempts"`
	Typed        int     `json:"typed_attempts,omitempty"` // --attempts as a person said it: an older version raised MaxAttempts for a rework
	Effort       int     `json:"effort"`
	Rework       int     `json:"rework,omitempty"` // rounds in which it takes up again what did not end well
	Ctx          int     `json:"ctx"`
	CtxGiven     int     `json:"ctx_given,omitempty"` // as a person said it; Ctx is what the server turned out to have
	ShellPrefix  string  `json:"shell_prefix"`
	AttemptTurns int     `json:"attempt_turns"`
	StallTurns   int     `json:"stall_turns"`
	CommandS     float64 `json:"command_s"`
	CheckTimeout float64 `json:"check_timeout"`
	FirstTokenS  float64 `json:"first_token_s"`
	IdleS        float64 `json:"idle_s"`
	TurnS        float64 `json:"turn_s"`
	Think        int     `json:"think"`
	Constrain    bool    `json:"constrain"`
	Temperature  float64 `json:"temperature"`
	RoundTurns   int     `json:"round_turns"`
	Versions     int     `json:"versions"`
	CleanTurns   int     `json:"clean_turns"`
	Poll         float64 `json:"poll"`
	Grace        float64 `json:"grace"`
	MaxCrashes   int     `json:"max_crashes"`
	MaxWait      float64 `json:"max_wait"`
	ServerWait   float64 `json:"server_wait"`
	ReplyTokens  int     `json:"reply_tokens,omitempty"`
	Share        bool    `json:"share,omitempty"`      // the time is the share of a task of the queue, which goes on with it later
	Until        float64 `json:"until,omitempty"`      // the deadline on the clock of Passed
	Confine      string  `json:"confine,omitempty"`    // how commands are kept from writing outside the project folder: sandbox-exec, landlock
	Unconfined   string  `json:"unconfined,omitempty"` // why they are not

	read *py.Object
}

// PutBack gives the settings of the run back, and says whether there were others. The size of the window stays: the worker finds it out.
func (c *Config) PutBack(was Config) (changed bool) {
	was.Ctx, was.ReplyTokens, was.APIKey, was.read = c.Ctx, c.ReplyTokens, c.APIKey, c.read
	changed = *c != was
	*c = was
	return changed
}

func (s *State) JSONValue() any { return object(reflect.ValueOf(*s), s.read) }
func (s *Step) JSONValue() any  { return object(reflect.ValueOf(*s), s.read) }
func (c Config) JSONValue() any {
	c.APIKey = "" // only in the memory and the environment of our own processes
	return object(reflect.ValueOf(c), c.read)
}
func (a Aim) JSONValue() any  { return object(reflect.ValueOf(a), nil) }
func (o Owed) JSONValue() any { return object(reflect.ValueOf(o), nil) }
func (r *Row) JSONValue() any { return object(reflect.ValueOf(*r), r.read) }

// ReadState is the state in this file, or nil when it cannot be worked with: every worker would crash on it.
func ReadState(path string) *State {
	read, _ := ReadJSON(path).(*py.Object)
	if !fits(read, "goal", "", "status", "", "protect", []any{}, "config", read, "turns", int64(0), "notes", []any{}, "steps", []any{}) {
		return nil
	}
	for _, step := range read.Get("steps").([]any) {
		if s, _ := step.(*py.Object); !fits(s, "id", int64(0), "text", "", "check", "", "check_from", "", "status", "", "attempts", int64(0), "turns", int64(0), "tried", []any{}, "last_check", "") {
			return nil
		}
	}
	out := &State{Config: Config{MaxWait: 300}}
	fill(reflect.ValueOf(out).Elem(), read)
	return out
}

// fits says whether the object has these keys, with a value of the same kind as the one given.
func fits(o *py.Object, pairs ...any) bool {
	for i := 0; i < len(pairs); i += 2 {
		if o == nil || reflect.TypeOf(o.Get(pairs[i].(string))) != reflect.TypeOf(pairs[i+1]) {
			return false
		}
	}
	return true
}

func name(field reflect.StructField) (string, bool) {
	key, options, _ := strings.Cut(field.Tag.Get("json"), ",")
	return key, options == "omitempty"
}

// object is the struct as it goes into the file: the keys that were read keep their places, new ones follow.
func object(v reflect.Value, read *py.Object) *py.Object {
	out := read.Copy()
	for i := range v.NumField() {
		key, optional := name(v.Type().Field(i))
		if key == "" {
			continue
		}
		field := v.Field(i)
		if optional && field.IsZero() {
			out.Delete(key)
			continue
		}
		value := field.Interface()
		if f, ok := value.(float64); ok && f == math.Trunc(f) && math.Abs(f) < 1e11 {
			value = int(f) // as Python has it: a limit of 120 seconds, a number of tries
		}
		out.Set(key, value)
	}
	return out
}

// fill puts what was read into the struct. A value of another kind than expected is as good as none.
func fill(v reflect.Value, read *py.Object) {
	for i := range v.NumField() {
		if key, _ := name(v.Type().Field(i)); key != "" && read.Has(key) {
			put(v.Field(i), read.Get(key))
		}
	}
	switch x := v.Addr().Interface().(type) {
	case *State:
		x.read = read
	case *Step:
		x.read = read
	case *Config:
		x.read = read
	case *Row:
		x.read = read
	}
}

func put(field reflect.Value, value any) {
	switch field.Kind() {
	case reflect.String:
		if s, ok := value.(string); ok {
			field.SetString(s)
		}
	case reflect.Bool:
		if b, ok := value.(bool); ok {
			field.SetBool(b)
		}
	case reflect.Int:
		switch n := value.(type) {
		case int64:
			field.SetInt(n)
		case float64:
			field.SetInt(int64(n))
		}
	case reflect.Float64:
		switch n := value.(type) {
		case int64:
			field.SetFloat(float64(n))
		case float64:
			field.SetFloat(n)
		case *big.Int:
			f, _ := new(big.Float).SetInt(n).Float64()
			field.SetFloat(f)
		}
	case reflect.Slice:
		list, ok := value.([]any)
		if !ok {
			return
		}
		field.Set(reflect.MakeSlice(field.Type(), len(list), len(list)))
		for i, item := range list {
			put(field.Index(i), item)
		}
	case reflect.Map: // with words as keys, as `wrote` of a step: it was never read, and the next save took it out of the file
		o, ok := value.(*py.Object)
		if !ok || field.Type().Key().Kind() != reflect.String {
			return
		}
		field.Set(reflect.MakeMap(field.Type()))
		for _, key := range o.Keys() {
			item := reflect.New(field.Type().Elem()).Elem()
			put(item, o.Get(key))
			field.SetMapIndex(reflect.ValueOf(key).Convert(field.Type().Key()), item)
		}
	case reflect.Pointer:
		if value != nil {
			field.Set(reflect.New(field.Type().Elem()))
			put(field.Elem(), value)
		}
	case reflect.Struct:
		if o, ok := value.(*py.Object); ok {
			fill(field, o)
		}
	}
}

// Place is a line of a program.
type Place struct {
	File string `json:"file"`
	Line string `json:"line"`
	Text string `json:"text"`
}

func (p Place) JSONValue() any { return object(reflect.ValueOf(p), nil) }

// End notes when the run ended, and whether the time limit had been reached (Config.Over, by the clock that cannot jump).
func (s *State) End(over bool) {
	s.Ended, s.TimeUp = Now(), nil
	if over != s.RanOut() { // the clock on the wall was set since the run began
		s.TimeUp = &over
	}
}

// RanOut says whether the time limit ended the run.
func (s *State) RanOut() bool {
	if s.TimeUp != nil {
		return *s.TimeUp
	}
	deadline := s.Config.Deadline
	return deadline > 0 && deadline < 1e12 && s.Ended >= deadline-1
}

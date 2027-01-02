package worker

import (
	"cmp"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/actions"
	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// attempt is one fresh conversation working on a step.
type attempt struct {
	*Worker
	step      *task.Step
	talk      *conversation
	way       string // named: the files the step names; command: a shell command; free: anything
	longFiles bool
	heat      float64

	turn       int
	now        string // fingerprint of the files
	seenStates map[string]bool
	seenChecks map[string]bool
	results    map[string]result // by call: what it gave, and for which files
	idle       int               // turns in a row without any new result
	strikes    int               // repeated calls
	bad        int               // replies in a row that were no action
	looked     float64           // turns in a row that changed nothing: a look is 1, another command 0.5
	diagnosed  string            // what it said is wrong, at the start of a retry
	mustGo     string            // the file that must go and was still there a turn ago
	denied     map[string]bool   // tools taken away for the next turn
	progress   bool
	acted      bool
	offLimits  bool            // the last write was to a file that may not be written
	checked    string          // the files as they were when the check last failed in this attempt
	mended     map[string]bool // the lines that were asked for once, by where and what the language said
	spared     int             // turns that got the language farther through the file: they are not taken from the attempt's turns
	askedFor   map[string]bool // the files that the harness asked for in this attempt because they were missing (stillToWrite)
	same       string          // the file it wrote again without a change
	misses     int             // changes of this attempt after which the check still failed
}

// result of a call, and the state of the files right after it.
type result struct {
	files, text string
	ok          bool
}

const (
	thought = 240 // characters of reasoning in an action
	// longestAction is more characters than an action has: its thought and the JSON around it, without its command
	longestAction = thought + 400
	outOfTime     = "out of time"
)

// attempt works on a step in a fresh conversation. It returns "done" or the reason to start over.
func (w *Worker) attempt(step *task.Step) string {
	step.Attempts++
	w.broke = nil
	step.Status, step.Since = "active", step.Turns
	w.save()
	w.log("attempt", "step", step.ID, "n", step.Attempts)
	a := &attempt{Worker: w, step: step, longFiles: w.space.LongFiles(), heat: min(1, w.cfg.Temperature+float64(0.2*float64((step.Attempts-1)%5))),
		seenStates: map[string]bool{}, seenChecks: map[string]bool{}, results: map[string]result{}, denied: map[string]bool{}, mended: map[string]bool{}}
	// Retries do not only repeat, they change the way: the files the step names, a shell command, then anything goes.
	a.way = []string{"named", "named", "command", "free"}[step.Fails%4]
	if a.way == "command" && slices.ContainsFunc(slices.Concat(step.Creates, w.named(step)), isProgram) {
		a.way = "named" // a program is written: with commands only, an 8B model wrote it eight times with `cat > file`, without any of the help a write gets
	}
	a.talk = w.conversation(w.inBlood(fmt.Sprintf(system, a.toolbox())), w.brief(step, a.way))
	w.showHow(a.talk)
	// The first try acts at once. A retry first says in plain text what is wrong, in one bounded reply.
	if len(step.Tried) > 0 { // not after a crash: then nothing has failed yet
		if a.diagnosed = w.diagnose(step, 0.4, int64(step.Attempts)); a.diagnosed != "" && (a.diagnosed != noAnswer || ruleOff("answer-came")) {
			a.talk.add([]string{a.diagnosed, "Now act on that. Reply with one JSON object for one tool."}, "said what is wrong")
		}
	}
	if !step.Unsteady { // to run it again could take away what it said when it was wrong
		a.seenChecks[w.failure(step)] = true
	}
	w.passedSecond() // the caller has just seen it fail; a check that passes now and then is seen again at the next turn
	a.now = w.space.Fingerprint()
	a.seenStates[a.now] = true
	turns := func() int { // the program itself may be made in the first of them
		if ruleOff("parts-in-sight") {
			return w.cfg.AttemptTurns
		}
		return w.cfg.AttemptTurns + 2*len(w.partFiles(step)) // a mistake between several files takes longer to find
	}
	for a.turn = 1; a.turn <= turns()+a.spared; a.turn++ {
		before, alone := refusedAt(step.LastCheck), len(w.partFiles(step)) == 0
		if over := a.oneTurn(); over != "" {
			return over
		}
		a.spare(before)
		if alone && len(w.partFiles(step)) > 0 && !ruleOff("parts-in-sight") {
			a.talk.built = false // the program is there now: from here on its files are shown, and not only at the start of the next attempt
		}
	}
	return fmt.Sprintf("%d turns were not enough", turns())
}

// spare gives the attempt a turn back when the turn got the language farther through the file (the rule moved-on).
//
// An attempt has eight turns, so that a model which goes in circles begins again with a clear head. A language that refuses one
// line at a time makes many small steps of one right repair each, of some seconds: a 4B model's Blood program was read to its end
// by the compiler for the first time at the eighth turn of its attempt, the attempt was over, and the next one wrote the file
// again from nothing and had its refusals again. A turn after which the compiler stops farther down the same file, or reads all
// of it, has not gone in a circle. At most twice the attempt's turns are given back, so that it still ends.
func (a *attempt) spare(before *refusal) {
	if before == nil || ruleOff("moved-on") || a.spared >= 2*a.cfg.AttemptTurns {
		return
	}
	now := refusedAt(a.step.LastCheck)
	if now == nil || now.file == before.file && now.line > before.line {
		a.spared++
		a.log("spared", "step", a.step.ID, "attempt", a.step.Attempts, "turn", a.turn, "from", before.line, "to", lineOf(now))
	}
}

func lineOf(at *refusal) int {
	if at == nil {
		return 0
	}
	return at.line
}

// toolbox describes the tools that this step can need.
func (a *attempt) toolbox() string {
	var rows []string
	for _, tool := range actions.Tools {
		if actions.Carries(tool.Name) && !a.carries(a.step, tool.Name) || tool.Name == "done" && a.step.Check != "" || tool.Name == "edit_lines" && !a.longFiles || tool.Name == "change_file" && ruleOff("small-edits") || tool.Name == "delete" && notThere.Search(a.step.Check) == nil {
			continue
		}
		rows = append(rows, fmt.Sprintf("- %s(%s): %s", tool.Name, strings.Join(tool.Args, ", "), tool.What))
	}
	return strings.Join(rows, "\n")
}

// oneTurn returns why the attempt is over, "" when it goes on.
func (a *attempt) oneTurn() string {
	if a.cfg.Over(0) {
		return outOfTime
	}
	if packed := a.talk.compact(false); packed != nil {
		a.log("compact", append([]any{"step", a.step.ID}, packed.pairs()...)...)
	}
	allowed := a.allowed()
	var reply llm.Reply
	only := a.straightTo(allowed)
	var line *refusal
	question, mended := "", ""
	if only == "" {
		line = a.toMend(allowed)
	}
	if only != "" {
		reply.Text = py.Dumps(py.NewObject("thought", "", "tool", "write_file", "path", only), false)
		a.log("straight_to_file", "step", a.step.ID, "attempt", a.step.Attempts, "turn", a.turn, "path", only)
	} else if line != nil {
		asked := 0
		reply, question, mended, asked = a.mend(line)
		if reply.Cut == "server" && a.cfg.Over(0) {
			return outOfTime
		}
		a.countTurn()
		a.log("mend_line", "step", a.step.ID, "attempt", a.step.Attempts, "turn", a.turn, "path", line.file, "line", line.line, "says", line.says,
			"s", py.Round(reply.Seconds, 1), "tokens", reply.Usage.Tokens("completion_tokens"), "asked", asked, "came", mended != "")
		if mended == "" {
			return "" // no repair of the line came: the model is asked what to do, as always
		}
		allowed = append(slices.Clone(allowed), "edit_lines")
		reply.Text = py.Dumps(py.NewObject("thought", "", "tool", "edit_lines", "path", line.file, "first", line.line, "last", line.line), false)
		reply.Cut, reply.Finish = "", "stop"
	} else {
		var err error
		schema, stops := actions.Schema(allowed, thought, a.longFiles, a.mayWrite(), a.step.Aim.Gone), []llm.Stop(nil)
		if slices.Contains(allowed, "change_file") {
			schema = actions.Only(schema, "change_file", a.changeable())
		}
		if !ruleOff("short-action") {
			// the format ends a field that goes on and on; the stop is for a server that does not hold the model to the format
			schema, stops = actions.Short(schema, a.longestCommand()), []llm.Stop{{Text: "", Cut: "long", Room: longestAction + a.longestCommand(), Not: actions.Writing}}
		}
		reply, err = a.ask(request{messages: a.talk.messages(), schema: schema, stops: stops, quiet: a.bad > 0 && !ruleOff("act-now") || a.thinksWhenStuck() && a.idle == 0 && (a.misses == 0 || ruleOff("thinks-after-a-miss")),
			temperature: min(1.2, a.heat+float64(0.25*float64(a.bad))+a.idleHeat()), seed: a.seed(a.step.ID, a.step.Attempts, a.turn, a.bad)})
		if err != nil {
			a.refit(a.talk)
			if a.bad++; a.bad >= fittings {
				return "the prompt did not fit"
			}
			return ""
		}
		if reply.Cut == "server" && a.cfg.Over(0) {
			return outOfTime // nothing arrived, so it is no turn
		}
		a.talk.learn(reply.Usage["prompt_tokens"])
		a.countTurn()
	}

	c, over := a.understand(reply, allowed)
	if c == nil {
		return over
	}
	c.straight = only != ""
	if mended != "" {
		c.Set("content", mended)
		c.said = append(c.said, question+oneBlock, block(mended))
	}
	if actions.Writes(c.Tool) {
		a.offLimits = a.unwritable(c.Get("path")) || a.notBlood(c.Get("path"))
		// What change_file cannot change is written again whole: a long file whose writer is not shown it was lost that way too.
		again := c.Tool == "write_file" || c.Tool == "change_file" && !a.canChange(c.Get("path"))
		c.unshown = again && !a.offLimits && a.blind(a.step, c.Get("path"))
		switch {
		case c.unshown:
			c.Set("content", "")
		case c.Tool == "change_file" && !a.offLimits:
			if good, over := a.change(c); !good {
				return over
			}
		case c.Has("content"): // it came along, from a server without schemas
		case a.offLimits:
			c.Set("content", "")
		default:
			if good, over := a.fill(c); !good {
				return over
			}
		}
	}
	// Content that is asked for on its own ends its last line (actions.Body). What came with the call may not, and the line after
	// the replaced ones was glued to it.
	if added := c.Get("content"); c.Tool == "edit_lines" && added != "" && !strings.HasSuffix(added, "\n") {
		c.Set("content", added+"\n")
	}
	a.bad, a.denied = 0, map[string]bool{}
	if !a.offLimits {
		a.close(c)
	}
	return a.act(c)
}

func (a *attempt) countTurn() {
	a.state.Turns++
	a.step.Turns++
}

// straightTo is the file that the attempt begins with, without a question which action comes first; "" when the model is asked.
//
// When the step says to make one file, there is one right answer to that question, and a small model still hesitates or takes a wrong
// tool. In a loop that asked at once for the file, a 4B model passed the shown examples of 6 programs of 6 within 4 requests.
//
// It has to be a file that was not there when the step began: "Make tool.sh executable" and "Count the words in story.txt" name one
// file too, and to write that one would destroy it. One that has to be moved or copied there is not written either (8.11 of SPEC.md).
//
// And it has to be a file that people type (the rule typed-only). "Save what it prints in stats.txt" names one file too, and a
// 4B model that was asked for the content of stats.txt typed numbers of its own, three times of three; asked what to do, it ran
// the program with `> stats.txt`, each time. What is in a .txt, a .json or a .csv can come out of a program, so the model says how.
func (a *attempt) straightTo(allowed []string) string {
	if ruleOff("straight-to-file") || !slices.Contains(allowed, "write_file") {
		return ""
	}
	if file := a.toRework(); file != "" {
		return file
	}
	for _, file := range a.stillToWrite(a.step) {
		if !a.askedFor[file] { // once in each attempt
			if a.askedFor == nil {
				a.askedFor = map[string]bool{}
			}
			a.askedFor[file] = true
			a.spared++ // the turns of an attempt are for what comes after: to make the program work
			return file
		}
	}
	if a.turn != 1 || a.way != "named" {
		return ""
	}
	files := a.mayWrite()
	if len(files) != 1 {
		return ""
	}
	only := files[0]
	if !ruleOff("typed-only") && !typed(only) {
		return ""
	}
	if !slices.Contains(a.step.Creates, only) || slices.ContainsFunc(a.owing(a.step), func(o arrival) bool { return slices.Contains(o.to, only) }) {
		return ""
	}
	return only
}

// toRework is the next file to ask for after a person has looked at the result and named a file that is to be changed: that one, then
// those of the step itself, each once. Asked what to do, a 40B model said itself which file has to change, and then read the guide of
// its language for the seven minutes that were left; and when that file was right, it mended line after line of tests that were
// written for the old one. What is in the files is shown with the question, so writing them does not lose it.
func (a *attempt) toRework() string {
	said := a.step.Said
	if a.step.Added { // everything had passed: the words are the step itself
		said = a.step.Text
	}
	told := keepIf(a.spoken(said), a.exists)
	if len(told) == 0 || a.longFiles {
		return ""
	}
	files := keepIf(unique(append(told, a.spoken(a.step.Text)...)), typed)
	// The rule real-names. "For each post NAME.md the page NAME.html" names no file: both were asked for, two turns long, and stayed in a
	// finished project. What is not there is asked for only when the step says to make it.
	if !ruleOff("real-names") {
		toCome := append(a.missing(a.step), a.step.Creates...)
		files = keepIf(files, func(name string) bool { return a.exists(name) || slices.Contains(toCome, name) })
	}
	if a.step.Heard >= min(len(files), 4) {
		return ""
	}
	a.step.Heard++
	return files[a.step.Heard-1]
}

// idleHeat: warmer while nothing new comes. (float64 as in learn: the same number on every machine.)
func (a *attempt) idleHeat() float64 { return float64(0.1 * float64(min(a.idle, 4))) }

// allowed lists the tools of this turn.
func (a *attempt) allowed() []string {
	if gone := a.step.Aim.Gone; gone != "" { // a 0.8B model writes new text into a file that must go, or copies it there again
		out := []string{"delete"}
		if a.carries(a.step, "move") {
			if out = []string{"move", "delete"}; a.mustMove(a.step, gone) {
				out = []string{"move"}
			}
		}
		if gone != a.mustGo {
			a.mustGo = gone
			out = append(out, "run") // first the chance to move it elsewhere
		}
		return out
	}
	a.mustGo = ""
	out := a.offered()
	if a.way == "command" && slices.Contains(out, "run") {
		return keepIf(out, func(tool string) bool { return tool == "run" || actions.Carries(tool) })
	}
	if a.onlyCarries(a.step) {
		out = slices.DeleteFunc(out, actions.Writes)
	}
	return slices.DeleteFunc(out, func(tool string) bool { return tool == "delete" })
}

// offered: the tools that make sense now. What is left out cannot be sampled, so hesitation has nowhere to go.
//
// `done` and `note` are where a small model hides instead of acting. With a check, `done` has no use at all (the harness checks
// after every change); without one it needs some action first. `note` follows progress only.
func (a *attempt) offered() []string {
	var out []string
	for _, tool := range actions.Tools {
		name := tool.Name
		switch {
		case a.denied[name],
			name == "edit_lines" && !a.longFiles,
			name == "change_file" && len(a.changeable()) == 0,
			actions.Carries(name) && !a.carries(a.step, name),
			name == "done" && (a.step.Check != "" || !a.acted),
			name == "note" && !a.progress,
			(name == "run" || name == "note" || !actions.Writes(name) && !actions.Carries(name) && name != "done") && a.mustWrite(), // offered again as soon as a file has changed
			a.lookedEnough() && !actions.Writes(name) && !actions.Carries(name) && name != "run" && name != "done":                  // looking around has stopped paying
		default:
			out = append(out, name)
		}
	}
	return out
}

// lookWorth is what a turn without a change counts toward having looked enough: a look one, a command that tries something half of it.
//
// An 8B model asked for the place of a program in one command after the other; each answer was new, so it looked like progress. A 40B model that did not
// understand a test read it again with sed, nl, cat -A and Python for 15 turns. In the saved runs a file was still changed after five turns without a change
// (13 times) and after six (twice), and never after seven: who tries things out has six, who only looks has three.
func lookWorth(c *actions.Action) float64 {
	if looksOnly(c) {
		return 1
	}
	return 0.5
}

// lookedEnough: from now on only what can change something is offered, until something has changed. This one number stands for four that had grown
// beside each other and disagreed: one gave a program of several parts more looks, and another refused each of them.
//
// It also holds from the turn on at which an attempt with one file would be over (StallTurns): the turns that a program of several files has more are
// for changing something. Each command counted a half, so an attempt of two files ended after six of them without ever hearing that it looked enough.
func (a *attempt) lookedEnough() bool {
	return a.looked >= float64(3+a.moreToRead()) || a.looked > 0 && a.idle >= a.cfg.StallTurns
}

// mustWrite: it has looked enough, and the step is to write a file. In 211 steps that got stuck, half of all turns only looked around.
func (a *attempt) mustWrite() bool {
	return a.lookedEnough() && a.way != "command" && !a.offLimits && !a.denied["write_file"] && len(a.step.Creates) > 0
}

// mayWrite lists the only files a write may name, none for any.
func (a *attempt) mayWrite() []string {
	if aim := a.step.Aim.File; aim != "" && !a.unwritable(aim) {
		return []string{aim} // the check names the file that lacks something
	}
	var focus []string
	if a.way == "named" {
		focus = a.named(a.step)
		if a.turn > 1 || len(a.step.Creates) == 0 { // an attempt of a step that makes a file begins with that one
			focus = append(focus, a.madeEarlier(a.step, focus)...)
		}
	}
	if files := a.partFiles(a.step); len(files) > 0 { // in any way: "dummy.txt" was written to be allowed to read on
		focus = files
	}
	owing := a.owing(a.step)
	if other := keepIf(focus, func(name string) bool { // these are moved, not written
		return !slices.ContainsFunc(owing, func(o arrival) bool { return slices.Contains(o.to, name) })
	}); len(other) > 0 {
		focus = other
	}
	if other := keepIf(focus, func(name string) bool { return name != a.same }); len(other) > 0 {
		focus = other // it had nothing new for that file: the next one
	}
	if scratch := a.scratch(a.partFiles(a.step)); scratch != "" && scratch != a.same { // it is offered beside the parts, and is not the next one
		focus = append(slices.Clone(focus), scratch)
	}
	if len(focus) == 0 && a.offLimits {
		return a.writable(a.step)
	}
	if len(focus) > 0 {
		focus = unique(append(slices.Clone(focus), a.missed(a.step)...))
	}
	return focus
}

// call is the action of one turn and what came of it.
type call struct {
	*actions.Action
	said     []string // the model's part of the conversation: the action, then a question and an answer when it wrote a file
	start    string   // the opening of the file's code block, written for the model
	brief    string
	straight bool     // the harness chose the file, the model was not asked
	unshown  bool     // a file too long to be shown to who writes it whole: it is not written
	again    bool     // the same content was written again
	places   int      // so many places of a file were changed, and the rest of it stayed
	closed   []string // lines of a Python file as they are after a bracket, a quote or a colon was added
	ok       bool
	changed  bool
	result   string
	beside   string     // what to say of a file that the check does not look into
	own      bool       // the check of the step passes, and the turn is not taken because something finished is broken
	row      *py.Object // for the journal
}

func (c *call) wroteAFile() bool { return len(c.said) == 3 }

func block(text string) string { return "```\n" + text + "```" }

func flat(text string) string { return strings.Join(py.Split(text), " ") }

func describe(action *actions.Action) string {
	main := action.Get("command")
	for _, name := range []string{"path", "text"} {
		if main == "" {
			main = action.Get(name)
		}
	}
	if actions.Carries(action.Tool) {
		main += " to " + action.Get("to")
	}
	return py.Strip(action.Tool + " " + py.Head(flat(main), 100))
}

// with puts more pairs before those of a journal row.
func with(row *py.Object, pairs ...any) []any {
	for _, key := range row.Keys() {
		pairs = append(pairs, key, row.Get(key))
	}
	return pairs
}

// understand makes an action of the reply. Without one it tells the model, and returns why the attempt is over, if it is.
func (a *attempt) understand(reply llm.Reply, allowed []string) (*call, string) {
	why := cutBy(reply)
	action, problem := actions.Parse(reply.Text)
	unleaked(action)
	if why == "repetition" { // salvaged text would be the loop itself
		action, problem = nil, "repetition"
	}
	if !ruleOff("short-action") {
		// A command that fills its room was ended by the format, not by the model: the rest of it is missing, and what is
		// there is as likely talk as a command. Nothing of it is run.
		if action != nil && action.Tool == "run" && py.Len(action.Get("command")) >= a.longestCommand() {
			action, why = nil, "long"
		}
		if why == "long" {
			action, problem = nil, "the action was longer than an action can be"
		}
	}
	if action != nil && !slices.Contains(allowed, action.Tool) { // only possible when the server ignores the schema
		action, problem = nil, fmt.Sprintf("%s is not available this turn; use %s", action.Tool, strings.Join(allowed, ", "))
	}
	row := py.NewObject("step", a.step.ID, "attempt", a.step.Attempts, "turn", a.turn, "s", py.Round(reply.Seconds, 1), "first_s", py.Round(reply.FirstTokenS, 1),
		"tokens", reply.Usage.Tokens("completion_tokens"), "prompt", reply.Usage.Tokens("prompt_tokens"), "cut", why)
	if action != nil {
		return &call{Action: action, said: []string{py.Dumps(action, false)}, row: row}, ""
	}
	a.bad++
	a.log("no_action", with(row, "problem", problem, "text", py.Tail(reply.Text, 300), "thinking", py.Len(reply.Thinking))...)
	if a.bad >= 4 {
		return nil, fmt.Sprintf("no usable action %d times in a row (%s)", a.bad, problem)
	}
	message := nudge[why]
	if message == "" {
		message = fmt.Sprintf("Nothing ran: %s. Reply with one JSON object for one tool.", problem)
	}
	// The same when the time of a turn or the room of a reply was over before the thought was: on a slow machine or with a small window
	// that comes first, each time.
	early := (why == "turn-time" || why == "length") && py.Strip(reply.Text) == ""
	if thinking := py.Strip(reply.Thinking); (why == "thinking" || early) && thinking != "" { // as little-coder does: what it thought is not lost
		message = fmt.Sprintf("You have thought enough:\n%s\n\nDecide now. Do not think further; reply with the one action that follows from this.", py.Tail(thinking, 700))
	}
	if why != "stall" {
		// keep a stub, never the bad text: a small model copies what it sees itself say
		a.talk.add([]string{`{"thought":"(stopped)"}`, message}, fmt.Sprintf("turn %d: no action (%s)", a.turn, problem))
	}
	return nil, ""
}

// fill asks for the content of the file that the action names. False when none came, with why the attempt is over, if it is.
func (a *attempt) fill(c *call) (bool, string) {
	path := c.Get("path")
	asked := contentOf(c.Action)
	if c.Tool == "write_file" {
		asked = a.stillToAdd(a.step, path) + asked
	}
	c.said = append(c.said, asked+oneBlock)
	if a.cfg.Think == 0 || writesQuietly() {
		c.start = actions.Opening(path)
	}
	heat, seed := min(1.2, a.heat+a.idleHeat()), a.seed(a.step.ID, a.step.Attempts, a.turn, "body")
	var reply llm.Reply
	if c.Tool == "write_file" {
		reply = a.written(a.step, path, c.start, cmp.Or(py.Strip(c.Get("thought")), a.diagnosed), heat, seed)
	} else {
		reply = a.content(a.talk, c.said, c.start, heat, seed)
	}
	if c.straight { // this is the first reply of the turn
		if reply.Cut == "server" && a.cfg.Over(0) {
			return false, outOfTime
		}
		a.countTurn()
	}
	why := cutBy(reply)
	tokens, _ := c.row.Get("tokens").(int)
	c.row.Set("s", py.Round(c.row.Get("s").(float64)+reply.Seconds, 1))
	c.row.Set("tokens", tokens+reply.Usage["completion_tokens"])
	c.row.Set("cut", why)
	if c.straight { // the request for the content is the first one of this turn
		c.row.Set("first_s", py.Round(reply.FirstTokenS, 1))
		c.row.Set("prompt", reply.Usage.Tokens("prompt_tokens"))
	}
	text, partial := actions.Body(reply.Text, why != "", c.start)
	// Asked for the file itself, a model can answer with the call once more, and the file in it. That is what it meant.
	if said, _ := actions.Parse(reply.Text); text == "" && said != nil && said.Tool == c.Tool && !said.Partial && filepath.Clean(said.Get("path")) == filepath.Clean(path) {
		text = said.Get("content")
	}
	if short := a.shorter(text); short != "" && ranOn(why) {
		text, partial, why = short, false, ""
	}
	if why == "repetition" || why == "echo" || py.Strip(text) == "" {
		a.bad++
		a.log("no_action", with(c.row, "problem", "no usable content", "text", py.Tail(reply.Text, 300))...)
		message := nudge[why]
		if message == "" {
			message = "Nothing was written: the content was empty."
		}
		a.talk.add([]string{c.said[0], message}, fmt.Sprintf("turn %d: no content for %s", a.turn, path))
		if a.bad >= 4 {
			return false, "no usable file content"
		}
		return false, ""
	}
	c.Set("content", actions.Unescaped(path, text))
	c.Partial = partial
	if a.close(c) {
		text = c.Get("content") // the model sees the line as it is now: it writes again what it sees
	}
	c.said = append(c.said, block(text))
	return true, ""
}

// close closes what a line of a Python file left open, when the file cannot be read without (actions.Closed).
func (a *attempt) close(c *call) bool {
	if ruleOff("closed") {
		return false
	}
	if c.Tool != "write_file" || c.Partial || !c.Has("content") {
		return false
	}
	text, lines := actions.Closed(c.Get("path"), c.Get("content"))
	if lines == nil {
		return false
	}
	c.Set("content", text)
	c.closed = append(c.closed, lines...)
	a.log("closed", "step", a.step.ID, "path", c.Get("path"), "lines", lines)
	return true
}

// typed says whether people write a file of this name by hand: a program, a page, a document. Of the other kinds (.txt, .log,
// .csv, .json, no ending) a file is often what a program printed.
func typed(path string) bool {
	switch name := strings.ToLower(filepath.Base(path)); name {
	case "makefile", "dockerfile":
		return true
	}
	ending := strings.ToLower(filepath.Ext(path))
	if _, runs := runners[ending]; runs || isBlood(ending) {
		return true
	}
	return slices.Contains([]string{".md", ".html", ".htm", ".css", ".c", ".h", ".cpp", ".go", ".rs", ".java", ".ts", ".tsx", ".jsx", ".sql", ".toml", ".yaml", ".yml"}, ending)
}

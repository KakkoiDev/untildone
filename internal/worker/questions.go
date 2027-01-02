package worker

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/actions"
	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// Prompts of their own, outside the conversation about actions.

const fittings = 6 // how often a prompt is made shorter for one reply

var ownThought = py.Compile(`<think>.*?(</think>|$)`, py.S)

// written is the content of one file, from a prompt that holds nothing but the job.
//
// change: what the model decided to change. Without it the writer got the same input as the last time and gave the same file: 58 of
// 100 rewrites in stuck steps were the file as it was, and the change named in the thought was missing in 135 of 169.
func (w *Worker) written(step *task.Step, path, start, change string, temperature float64, seed int64) llm.Reply {
	added := w.newPart(step, path, temperature, seed)
	for range fittings { // each time it did not fit the job is told shorter
		prompt := w.job(step, w.wish(step, path, change, added)+lacks(step, path), path)
		reply, err := w.ask(request{messages: dialog(writer, prompt, start), temperature: temperature, seed: seed, stops: w.fileEnds(prompt, start), quiet: writesQuietly()})
		if err == nil {
			return closed(reply)
		}
	}
	return llm.Reply{Finish: "length"}
}

// refit packs the conversation for the window as it is now.
func (w *Worker) refit(talk *conversation) {
	w.log("compact", talk.overflowed(w.cfg.Ctx, w.cfg.ReplyTokens).pairs()...)
}

// dialog is a system message, a user message and, when there is one, the start of the answer.
func dialog(system, prompt, start string) []llm.Message {
	out := []llm.Message{{Role: "system", Content: system}, {Role: "user", Content: prompt}}
	if start != "" {
		out = append(out, llm.Message{Role: "assistant", Content: start})
	}
	return out
}

// content is the second half of a write: the file as plain text, no JSON around it.
func (w *Worker) content(talk *conversation, said []string, start string, temperature float64, seed int64) llm.Reply {
	if start != "" {
		said = append(slices.Clone(said), start)
	}
	for range fittings {
		messages := append(talk.messages(), alternate(said)...)
		reply, err := w.ask(request{messages: messages, temperature: temperature, seed: seed, stops: w.fileEnds(messages[1].Content, start), quiet: writesQuietly()})
		if err == nil {
			return closed(reply)
		}
		w.refit(talk)
	}
	return llm.Reply{Finish: "length"}
}

// The rule file-ends. When the code block that was opened for the model is closed and an empty line follows, the file is there: actions.Body
// takes nothing after it. A 40B model closed the block after 400 characters, wrote "Wait, I need the complete program", and went on
// for 27,000 more: 135 seconds of a run of ten minutes, all thrown away.
const blockClosed = "file-end"

func (w *Worker) fileEnds(prompt, start string) []llm.Stop {
	stops := w.ends(prompt)
	if start != "" && !ruleOff("file-ends") {
		stops = append(stops, llm.Stop{Text: "\n```\n\n", Cut: blockClosed, Unless: "\n```"})
	}
	return stops
}

// closed: a reply that was ended there is whole.
func closed(reply llm.Reply) llm.Reply {
	if reply.Cut == blockClosed {
		reply.Cut, reply.Finish = "", "stop"
	}
	return reply
}

// The rule repair-is-no-add: "Run mini.py on all the examples, and repair what is not right" adds nothing to mini.py. Told that it has to be added there, a
// 40B model wrote mini.py again, and the mistake was in tree.py.
var triesAndRepairs = rule(`(?:^|[.;,:]\s+|\b(?:and|then)\s+)(?:repair|fix|correct|debug|mend)\b`, py.I|py.M)

// notYet: the file is one that the step names, it is exactly as it was when the step began, and a finished step with a check is
// about it. Nothing of this step is in it, and its lines are proven: there is no wrong line to look for. (A file that was there
// before the run and that the step has to repair is another matter: there a line is wrong, P39.) An 8B model that had to add a second way of working
// to a program was asked "which line is wrong?" 60 times and changed lines that were right; asked for the whole file, it gave
// the file back as it was, 6 times of 6. Told that the file does not do this yet, with the step said last, it wrote the new
// function 5 times of 6.
func (w *Worker) notYet(step *task.Step, name string) bool {
	if (step.Suspected || step.Waits) && !ruleOff("mend-not-add") {
		return false // its cases show that a line is wrong. Asked for "only the NEW code", a 40B model that knew the wrong word gave the file back as it was, four times
	}
	if triesAndRepairs.Search(step.Text) != nil && !ruleOff("repair-is-no-add") {
		return false
	}
	return name != "" && name != w.unseen && step.Aim.File == "" && w.began(step) != nil && slices.Contains(w.named(step), name) && w.untouched(name) && w.proven(step, name)
}

// proven: a finished step with a check talks about the file, in its text or its check.
func (w *Worker) proven(step *task.Step, name string) bool {
	word := py.Compile(`(?<![\w./-])` + py.Escape(name) + `(?![\w/-])`)
	return slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool {
		return s != step && s.Status == "done" && s.Check != "" && (word.Search(s.Text) != nil || word.Search(s.Check) != nil)
	})
}

// stillToAdd is notYet in words; "" when it is not so.
func (w *Worker) stillToAdd(step *task.Step, name string) string {
	if !w.notYet(step, name) {
		return ""
	}
	return fmt.Sprintf("%s is exactly as it was before this step. It does not do this yet:\n%s\n\n", name, clip(step.Text, 700))
}

// newPart asks only for what is new in a file that is as it was: there the answer cannot be copied from the question. Asked for
// the whole file at once, an 8B model changed a word in it and added nothing, in 8 answers of 8; asked for the new part alone,
// it wrote the function that was missing in 3 of 3. "" when the file is not as it was, or nothing came.
func (w *Worker) newPart(step *task.Step, path string, temperature float64, seed int64) string {
	toAdd := w.stillToAdd(step, path)
	if toAdd == "" {
		return ""
	}
	kind := "text"
	if isProgram(path) {
		kind = "code: new functions, and the new lines that call them"
	}
	question := fmt.Sprintf("%sWrite only the NEW %s. Not what is in %s now.", toAdd, kind, path)
	reply, err := w.ask(request{messages: dialog(adder, w.job(step, question, path), ""), temperature: temperature, seed: seed, tokens: 500, quiet: shortAnswer()})
	if err != nil {
		return ""
	}
	why := cutBy(reply)
	text, _ := actions.Body(reply.Text, why != "", "")
	if now, isText := readStrict(under(w.space.Root, path)); !isText || why == "repetition" || why == "echo" || py.Strip(text) == "" || py.Strip(text) == py.Strip(now) {
		text = ""
	}
	w.log("new_part", "step", step.ID, "path", path, "lines", len(py.Splitlines(text)), "cut", why, "s", py.Round(reply.Seconds, 1))
	return py.Strip(text)
}

// wish asks for the whole content of a file, in the words that fit what is known of it.
func (w *Worker) wish(step *task.Step, path, change, added string) string {
	if toAdd := w.stillToAdd(step, path); toAdd != "" {
		if added != "" {
			return toAdd + "This was written for it:\n```\n" + added + "\n```\n\nWrite the complete content of " + path + " with that put in and used. Keep what it does now."
		}
		return toAdd + "Write the complete content of " + path + " with that added. Keep what it does now."
	}
	return w.otherThan(step, path, change) + "Write the complete content of " + path + "."
}

// otherThan says that the file as it is fails, and which change was decided on. "" for a new file.
func (w *Worker) otherThan(step *task.Step, path, change string) string {
	full, err := w.space.Resolve(path)
	if err != nil || step.Check == "" || step.LastCheck == "" || !isFile(full) || path == w.unseen {
		return ""
	}
	out := ""
	if change = py.Strip(flat(change)); change != "" && change != "(stopped)" && change != noAnswer {
		out = "THE CHANGE TO MAKE: " + py.Head(change, 400) + "\n"
	}
	if w.brokeIt(step, 0) != "" {
		return out + "With " + path + " as it is under FILES finished work is broken: your answer must differ from it.\n\n"
	}
	return out + "With " + path + " as it is under FILES the check fails: your answer must differ from it.\n\n"
}

func lacks(step *task.Step, path string) string {
	if step.Aim.File != path || path == "" {
		return ""
	}
	return " The text " + step.Aim.Text + " is missing in it: put it in, exactly like that."
}

// noAnswer says that the model was asked what is wrong and nothing usable came. It is a note of the harness, not words of the model, and
// is not shown to it (the rule answer-came): it was, followed by "Now act on that".
const noAnswer = "(no answer)"

// diagnose: one or two sentences on what is wrong, as plain text.
func (w *Worker) diagnose(step *task.Step, temperature float64, seed int64) string {
	if step.Aim.File != "" { // known for certain: a small model would only guess something else
		return fmt.Sprintf("The file %s does not contain the text %s. It must be put in.", step.Aim.File, step.Aim.Text)
	}
	for _, name := range w.named(step) { // known for certain too: there is no mistake to find, something is missing
		if w.notYet(step, name) {
			return fmt.Sprintf("%s is exactly as it was before this step: what the step asks is not in it yet. It has to be added to %s, and what %s does now stays.", name, name, name)
		}
	}
	if absence := w.absence(step); absence != "" { // nor is there a wrong line in a file that is not there
		return absence
	}
	if !ruleOff("no-theory") && saysSomething(step.LastCheck) {
		return "" // the check has said what happened: that is in the brief, and a guess beside it only competes with it
	}
	reply, err := w.ask(request{messages: dialog(finder, w.job(step, w.known(step)+question, ""), ""), temperature: temperature, seed: seed, tokens: 140, quiet: shortAnswer()})
	if err != nil {
		return noAnswer
	}
	text := ""
	if reply.Cut == "" {
		text = py.Strip(ownThought.Sub("", reply.Text))
	}
	w.log("diagnosis", "step", step.ID, "text", py.Head(text, 300), "cut", reply.Cut, "s", py.Round(reply.Seconds, 1))
	if text == "" {
		return noAnswer
	}
	if w.found == nil {
		w.found = map[int][]string{}
	}
	if !slices.Contains(w.found[step.ID], text) {
		w.found[step.ID] = append(w.found[step.ID], text)
	}
	return text
}

// saysSomething: the check printed something when it failed, so the machine has facts about the failure. An 8B model whose
// program printed `the: 4` where `the 4` was wanted said three times that the order of the lines was wrong, and each of its next
// versions was written to that theory. With the facts alone (what was printed, what was wanted, where the first line differs)
// it finished 3 times of 4. So the model is asked for its theory only when the check printed nothing (rule no-theory).
func saysSomething(lastCheck string) bool {
	_, output, _ := strings.Cut(lastCheck, "\n")
	output = py.Strip(output)
	return output != "" && !strings.HasPrefix(output, "the check printed nothing")
}

// known is what the harness knows before the question of what is wrong: which files have passed a check that can tell right from
// wrong, and what was answered before. An 8B model blamed a file of a finished step three times in the same words, and the file
// that it had to write lacked a print.
func (w *Worker) known(step *task.Step) string {
	var proven, unsure, own, beside []string
	for _, s := range w.state.Steps {
		files := slices.Concat(s.Creates, s.Touched)
		if s == step {
			slices.Sort(files)
			own = slices.Compact(files)
			beside = keepIf(own, func(name string) bool { return w.cannotMatter(step, name) })
			own = keepIf(own, func(name string) bool { return !slices.Contains(beside, name) })
		} else if s.Status == "done" && s.Check != "" && (ruleOff("proven-only") || tellsRight(s)) {
			proven = append(proven, files...)
		} else if ended(s) && !ruleOff("proven-only") {
			unsure = append(unsure, files...)
		}
	}
	slices.Sort(proven)
	proven = keepIf(slices.Compact(proven), func(name string) bool { return !slices.Contains(own, name) && !slices.Contains(beside, name) })
	unsure = keepIf(unsure, func(name string) bool {
		return !slices.Contains(own, name) && !slices.Contains(proven, name) && isProgram(name) && w.exists(name)
	})
	out := ""
	if len(beside) > 0 {
		out = fmt.Sprintf("The check does not read %s: the mistake is not there.\n", strings.Join(firstOf(beside, 3), ", "))
	}
	if len(proven) > 0 && len(own) > 0 && len(unsure) > 0 { // it can be in one of those too: "look for it in" would be a guess
		out += fmt.Sprintf("%s passed the checks of finished steps: the mistake is not there.\n", strings.Join(firstOf(proven, 8), ", "))
	} else if len(proven) > 0 && len(own) > 0 {
		out += fmt.Sprintf("%s passed the checks of finished steps: the mistake is not there. Look for it in %s.\n", strings.Join(firstOf(proven, 8), ", "), strings.Join(firstOf(own, 3), ", "))
	}
	var before []string
	for _, text := range lastOf(w.found[step.ID], 2) {
		before = append(before, py.Head(flat(text), 240))
	}
	if len(before) > 0 {
		out += "This was said before, it was tried, and the check still fails:\n" + bullets(before) + "\nIt is something else.\n"
	}
	return out
}

// tellsRight: could the check of this step tell a wrong result from a right one? Only then may anybody be told that the mistake
// is not in its files. A small model takes that sentence literally: with `test -s csvjson.py` as the only proof, an 8B model was
// sent away from the file with the mistake three times, and with `bash -n twins.sh` four times. What the model thought up itself
// proves nothing here, also when it runs the program: it is what the model expects, not what is right.
func tellsRight(step *task.Step) bool {
	return showsResults(step.Check) || step.CheckFrom == "user" && !onlyLooks(step.Check)
}

// showsResults: a check that compares with the example files of the user, or that runs tests.
func showsResults(check string) bool {
	return len(comparisons(check)) > 0 || runsPython.Search(check) != nil
}

var (
	singleQuoted = regexp.MustCompile(`'[^']*'`)
	grouping     = regexp.MustCompile(`[(){}]`)
	looks        = regexp.MustCompile(`^(?:` + looking + `(?:&&|\|\|?|;|\n|$))+$`)
)

// one command that only looks whether a file is there, can be read as a program, or has a word in it
const looking = `\s*(?:!\s*)?(?:(?:[ef]?grep|test|ls|cat|head|tail|wc|sort)\s|\[\[?\s|python3?\s+-m\s+py_compile\b|(?:ba)?sh\s+-n\b|node\s+--check\b)(?:"(?:[^"\\]|\\.)*"|\\.|>&|[^|;&\n"\\])*`

// onlyLooks: nothing in the check runs what was made.
func onlyLooks(check string) bool {
	check = singleQuoted.ReplaceAllString(check, "x")
	if strings.Contains(check, "$(") || strings.Contains(check, "<(") || strings.Contains(check, "`") {
		return false
	}
	return looks.MatchString(grouping.ReplaceAllString(check, " "))
}

// small is a question with an answer of one line.
func (w *Worker) small(prompt, start string, heat float64, seed int64, shape *py.Object) llm.Reply {
	reply, err := w.ask(request{messages: dialog("You edit files one line at a time.", prompt, start), schema: shape, temperature: heat, seed: seed, tokens: 80, quiet: shortAnswer()})
	if err != nil {
		return llm.Reply{Finish: "length"}
	}
	return reply
}

// object is the schema of an object with exactly these properties.
func object(properties *py.Object) *py.Object {
	return py.NewObject("type", "object", "properties", properties, "required", properties.Keys(), "additionalProperties", false)
}

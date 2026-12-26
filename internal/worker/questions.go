package worker

import (
	"fmt"
	"slices"
	"strings"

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
	for range fittings { // each time it did not fit the job is told shorter
		prompt := w.job(step, w.otherThan(step, path, change)+"Write the complete content of "+path+"."+lacks(step, path), path)
		reply, err := w.ask(request{messages: dialog(writer, prompt, start), temperature: temperature, seed: seed, stops: w.ends(prompt)})
		if err == nil {
			return reply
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
		reply, err := w.ask(request{messages: messages, temperature: temperature, seed: seed, stops: w.ends(messages[1].Content)})
		if err == nil {
			return reply
		}
		w.refit(talk)
	}
	return llm.Reply{Finish: "length"}
}

// otherThan says that the file as it is fails, and which change was decided on. "" for a new file.
func (w *Worker) otherThan(step *task.Step, path, change string) string {
	full, err := w.space.Resolve(path)
	if err != nil || step.Check == "" || step.LastCheck == "" || !isFile(full) || path == w.unseen {
		return ""
	}
	out := ""
	if change = py.Strip(flat(change)); change != "" && change != "(stopped)" && change != "(no answer)" {
		out = "THE CHANGE TO MAKE: " + py.Head(change, 400) + "\n"
	}
	return out + "With " + path + " as it is under FILES the check fails: your answer must differ from it.\n\n"
}

func lacks(step *task.Step, path string) string {
	if step.Aim.File != path || path == "" {
		return ""
	}
	return " The text " + step.Aim.Text + " is missing in it: put it in, exactly like that."
}

// diagnose: one or two sentences on what is wrong, as plain text.
func (w *Worker) diagnose(step *task.Step, temperature float64, seed int64) string {
	if step.Aim.File != "" { // known for certain: a small model would only guess something else
		return fmt.Sprintf("The file %s does not contain the text %s. It must be put in.", step.Aim.File, step.Aim.Text)
	}
	reply, err := w.ask(request{messages: dialog(finder, w.job(step, w.known(step)+question, ""), ""), temperature: temperature, seed: seed, tokens: 140})
	if err != nil {
		return "(no answer)"
	}
	text := ""
	if reply.Cut == "" {
		text = py.Strip(ownThought.Sub("", reply.Text))
	}
	w.log("diagnosis", "step", step.ID, "text", py.Head(text, 300), "cut", reply.Cut, "s", py.Round(reply.Seconds, 1))
	if text == "" {
		return "(no answer)"
	}
	if w.found == nil {
		w.found = map[int][]string{}
	}
	if !slices.Contains(w.found[step.ID], text) {
		w.found[step.ID] = append(w.found[step.ID], text)
	}
	return text
}

// known is what the harness knows before the question of what is wrong: which files have passed their checks, and what was
// answered before. An 8B model blamed a file of a finished step three times in the same words, and the file that it had to write
// lacked a print.
func (w *Worker) known(step *task.Step) string {
	var proven, own []string
	for _, s := range w.state.Steps {
		files := slices.Concat(s.Creates, s.Touched)
		if s == step {
			slices.Sort(files)
			own = slices.Compact(files)
		} else if s.Status == "done" && s.Check != "" {
			proven = append(proven, files...)
		}
	}
	slices.Sort(proven)
	proven = keepIf(slices.Compact(proven), func(name string) bool { return !slices.Contains(own, name) })
	out := ""
	if len(proven) > 0 && len(own) > 0 {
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

// small is a question with an answer of one line.
func (w *Worker) small(prompt, start string, heat float64, seed int64, shape *py.Object) llm.Reply {
	reply, err := w.ask(request{messages: dialog("You edit files one line at a time.", prompt, start), schema: shape, temperature: heat, seed: seed, tokens: 80})
	if err != nil {
		return llm.Reply{Finish: "length"}
	}
	return reply
}

// object is the schema of an object with exactly these properties.
func object(properties *py.Object) *py.Object {
	return py.NewObject("type", "object", "properties", properties, "required", properties.Keys(), "additionalProperties", false)
}

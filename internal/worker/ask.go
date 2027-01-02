package worker

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// request is one question to the model.
type request struct {
	messages    []llm.Message
	schema      *py.Object // nil: free text
	temperature float64
	seed        int64
	tokens      int // 0: as many as a reply may have
	stops       []llm.Stop
	quiet       bool // asked without thinking, also when the model may think
	brief       bool // asked with a short thought at most
}

const tooOften = 8 // failures in a row before somebody is to blame: the prompt or the server

// ask gets one reply. It waits out a server that is dead or fails every request instead of failing the task: a try only counts when
// the model had a chance. The only error is an llm.ContextOverflow; the window is then smaller than before, so ask again with less.
func (w *Worker) ask(q request) (llm.Reply, error) {
	key, room := llm.Key(q.messages), q.tokens
	if room == 0 {
		room = w.cfg.ReplyTokens
	}
	if whole, there := w.kept.Whole(key); there {
		w.log("reply_reused", "chars", py.Len(whole.Text))
		return whole, nil
	}
	canGoOn := w.cfg.Think == 0 || q.quiet // a thought cannot be taken up in the middle; the content of a file has none
	goesOn := q.schema == nil && canGoOn   // an action only when it was cut for being slow, see below
	w.client.Silent = w.stillSilent
	for {
		if w.cfg.Over(0) {
			return llm.Reply{Cut: "server"}, nil
		}
		half := ""
		if canGoOn {
			half = w.kept.Half(key)
		}
		if py.Len(half) > 5*room { // as long as a reply may be, in pieces
			w.kept.Complete(key, llm.Reply{Cut: "length"})
			return llm.Reply{Text: half, Cut: "length"}, nil
		}
		asked, tokens := q.messages, room
		var schema any
		if q.schema != nil && w.cfg.Constrain && half == "" { // a forced format begins at the beginning
			schema = q.schema
		}
		if half != "" {
			asked, tokens = continued(q.messages, half), max(200, room-py.Len(half)/4)
			w.log("reply_continued", "chars", py.Len(half))
		}
		var keep func(string, bool)
		if goesOn || half != "" {
			keep = func(text string, now bool) { w.kept.Grow(key, text, now) }
		}
		w.client.Quiet, w.client.Brief, w.client.AsShown = q.quiet, q.brief, ruleOff("marks-back")
		w.client.Pull = w.pull()
		reply, err := w.client.Chat(asked, schema, tokens, q.temperature, q.seed, q.stops, half, keep)
		var overflow llm.ContextOverflow
		if errors.As(err, &overflow) {
			w.shrink(overflow)
			return reply, overflow
		}
		if err != nil {
			w.failures++
			if goesOn && w.kept.Longer(key, half) {
				w.failures = 1 // it does get somewhere
			}
			if down := (llm.ServerDown{}); half != "" && errors.As(err, &down) && down.Away {
				w.kept.Untried(key)
			}
			w.log("server_error", "n", w.failures, "error", py.Head(err.Error(), 300))
			if w.failures >= 3 && w.pauses == 0 {
				w.tell("the model server does not answer: " + py.Head(flat(err.Error()), 200))
			}
			if w.pauses == 0 {
				w.waitForServer()
			}
			if w.givenUp(err.Error()) {
				if !w.cfg.Over(0) { // the next run goes on from it, but this server does not
					w.kept.Drop(key)
				}
				return w.noReply(), nil
			}
			continue
		}
		if reply.Cut == "over" { // what there is of it stays for the next run
			if canGoOn {
				w.kept.Grow(key, reply.Text, true)
			}
			if reply.FirstTokenS == 0 && reply.Seconds >= w.longSilence() {
				w.tell(silent(reply.Seconds))
			}
			return llm.Reply{Cut: "server"}, nil
		}
		_ = task.Transcript(w.store, q.messages, "model", w.client.Model, "thinking", reply.Thinking, "reply", reply.Text, "cut", reply.Cut,
			"temperature", py.Round(q.temperature, 2), "seed", q.seed)
		if reply.Cut == "first-token" {
			w.failures++
			w.client.FirstTokenS = min(1800, w.client.FirstTokenS*2) // a slow machine, or a hang
			w.log("no_first_token", "n", w.failures, "next_wait_s", w.client.FirstTokenS)
			if w.failures >= 2 && w.pauses == 0 { // each time takes twice as long as the one before: hours, with a server that hangs
				w.tell(silent(reply.Seconds))
			}
			if w.failures >= 3 {
				w.client.Beat(60, "sick")
				time.Sleep(w.second)
			}
			if w.givenUp("not a word came back") {
				return w.noReply(), nil
			}
			continue
		}
		failed := w.failures > 0
		w.works()
		// A server that failed may be another one now, with a smaller window, and Ollama cuts a prompt that is too long without a word.
		if failed && w.cfg.CtxGiven == 0 {
			if size := w.client.SizeNow(); 255 < size && size < w.cfg.Ctx {
				smaller := llm.ContextOverflow{Reason: "the server has a smaller window than before", Window: size}
				w.shrink(smaller)
				return llm.Reply{}, smaller
			}
		}
		if reply.FirstTokenS > 0 { // it was a hang then: the next one is not waited for as long
			w.slowest = max(w.slowest, reply.FirstTokenS)
			w.client.FirstTokenS = min(w.client.FirstTokenS, max(w.cfg.FirstTokenS, 2*w.slowest))
		}
		added, begin := strings.TrimPrefix(reply.Text, half), py.Head(bare(half), 30)
		if py.Len(begin) > 12 && strings.HasPrefix(bare(added), begin) { // a server that does not go on, but starts again
			reply.Text = added
		}
		if reply.Cut == "turn-time" && canGoOn && py.Len(reply.Text) <= 5*room && !w.cfg.Over(0) {
			w.kept.Grow(key, reply.Text, true) // only slow: go on from here, instead of telling the model that it took too long
			if w.kept.Longer(key, half) {
				continue
			}
		}
		if !ruleOff("closing-thought") {
			reply.Text = afterThought(reply)
		}
		w.kept.Complete(key, reply)
		return reply, nil
	}
}

// The end of a thought as a server sends it that does not separate the two, when the template opened the thought in the prompt: the
// reply has only the closing tag, on a line of its own with an empty one behind it.
var thoughtEnds = regexp.MustCompile(`(?m)^[ \t]*</think>[ \t\r]*\n[ \t\r]*\n`)

// afterThought is the reply without what stands before such an end: a command that was only thought about was run, and the
// thought was saved as the beginning of the file.
func afterThought(reply llm.Reply) string {
	text := reply.Text
	at := thoughtEnds.FindStringIndex(text)
	if at == nil || strings.Contains(text[:at[0]], "<think>") {
		return text
	}
	// A block that ends after the tag and did not begin after it was open before: the tag is a line of the file, which lost all above it.
	if rows := fenceRow.FindAllStringSubmatchIndex(text[at[1]:], -1); reply.Cut == "" && len(rows)%2 == 1 {
		if last := rows[len(rows)-1]; last[2] == last[3] && strings.TrimSpace(text[at[1]:at[1]+last[0]]) != "" {
			return text
		}
	}
	return text[at[1]:]
}

// fenceRow is a line that begins or ends a code block, and what it says behind the marks.
var fenceRow = regexp.MustCompile("(?m)^[ \t]*(?:`{3,}|~{3,})[ \t]*([^\n]*?)[ \t\r]*$")

// continued is the same question with the beginning of its answer.
func continued(messages []llm.Message, half string) []llm.Message {
	out := append([]llm.Message(nil), messages...)
	if last := len(out) - 1; last >= 0 && out[last].Role == "assistant" {
		out[last].Content += half
		return out
	}
	return append(out, llm.Message{Role: "assistant", Content: half})
}

// shrink: the window is smaller than we thought (the server did not say, or came back with another one), or this text has more tokens
// per letter.
//
// When the server names the window that we know, only the text was estimated wrongly: Japanese and tables of numbers have more tokens.
// Then the window stays, and less text goes into it. It was cut to 70% for the rest of the run: shorter replies, and above 16384 the
// rules of the task were not tried any more. Only when that was not enough, several times, the number is not believed.
func (w *Worker) shrink(refused llm.ContextOverflow) {
	before := w.cfg.Ctx
	if refused.Window == before && w.dense < mostDense {
		w.dense++
		w.log("overflow", "error", py.Head(refused.Reason, 200), "ctx", before, "was", before)
		return
	}
	now := share(before, 0.7)
	if 0 < refused.Window && refused.Window < before {
		now = refused.Window
	}
	w.cfg.Ctx = min(before, max(1024, now))
	if w.cfg.Ctx == before { // nothing smaller is left to try
		w.tell("the model server refuses every prompt as too long: " + py.Head(flat(refused.Reason), 200))
	}
	w.cfg.ReplyTokens, w.client.Window = ReplyRoom(w.cfg.Ctx), w.cfg.Ctx
	w.log("overflow", "error", py.Head(refused.Reason, 200), "ctx", w.cfg.Ctx, "was", before)
}

const mostDense = 3

// perToken is how many characters a token is taken for, where at first it is so many.
func (w *Worker) perToken(first float64) float64 { return first * math.Pow(0.7, float64(w.dense)) }

// waitForServer waits longer after each failure. "sick" asks the supervisor to restart the server: alive but failing every request
// counts as dead.
func (w *Worker) waitForServer() {
	note := "wait"
	if w.failures >= 3 {
		note = "sick"
	}
	w.wait(min(30, 1<<min(w.failures, 5)), note)
}

// wait ends at the time limit too.
func (w *Worker) wait(seconds int, note string) {
	until := time.Now().Add(time.Duration(seconds) * w.second)
	for time.Now().Before(until) && !w.cfg.Over(0) {
		w.client.Beat(40, note)
		time.Sleep(w.second / 2)
	}
}

// givenUp: is this request to get no reply? At the time limit; and when it failed again and again although the server does the smallest
// request there is, because then it is the prompt. When even that fails it is the server, and the model never had a chance: wait,
// longer each time, and ask again.
func (w *Worker) givenUp(why string) bool {
	if w.cfg.Over(0) {
		return true
	}
	if w.failures < tooOften {
		return false
	}
	if !w.client.Healthy() { // gone: waitForServer looks more often
		w.pauses = 0
		return false
	}
	w.client.Beat(w.client.FirstTokenS+60, "wait")
	if w.client.Works() {
		if w.pauses > 0 { // it works again: this prompt gets its tries again
			w.works()
			return false
		}
		return true
	}
	longest := 300
	if w.cfg.ServerCmd != "" {
		longest = 60 // it is restarted meanwhile
	}
	pause := min(longest, 30<<min(w.pauses, 4))
	w.pauses++
	if w.pauses == 1 { // before the event: who is woken by the event reads the state next, and must find it there
		w.tell("the model server answers, but fails every request: " + py.Head(flat(why), 200))
	}
	w.log("server_fails", "n", w.failures, "wait_s", pause, "error", py.Head(why, 300))
	w.wait(pause, "failing")
	return w.cfg.Over(0)
}

func silent(seconds float64) string {
	return fmt.Sprintf("the model server takes requests, but says nothing: not a word in the last %s seconds", py.G(math.Round(seconds)))
}

// longSilence is after how many seconds without a word a person hears of it: not when the server was as slow before, and worked.
func (w *Worker) longSilence() float64 { return max(60*w.second.Seconds(), 2*w.slowest) }

// stillSilent says it once. A server that hangs was no secret for the terminal only after nine minutes: two waits, of three and six.
func (w *Worker) stillSilent(seconds float64) {
	if seconds >= w.longSilence() && w.state.Trouble == "" {
		w.tell(silent(seconds) + ". It may still be loading the model")
	}
}

// tell writes down for a person what the worker waits for. The supervisor says it, and the report.
func (w *Worker) tell(trouble string) {
	if w.state.Trouble != trouble {
		w.state.Trouble = trouble
		w.save()
	}
}

// works: a reply arrived.
func (w *Worker) works() {
	w.failures, w.pauses = 0, 0
	if w.state.Trouble != "" {
		w.state.Trouble = ""
		w.log("server_works")
		w.save()
	}
}

// noReply counts as an empty reply, so that the next request is another one.
func (w *Worker) noReply() llm.Reply {
	w.log("request_given_up", "n", w.failures)
	w.failures = 0
	return llm.Reply{Cut: "server"}
}

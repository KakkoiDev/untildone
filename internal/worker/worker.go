// Package worker is the agent loop. One process, disposable: everything it needs to continue is in the state file.
//
// Terms: a step has a check. An attempt is one fresh conversation working on a step. A turn is one model reply.
package worker

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// Worker works on the task in a store until it is finished.
type Worker struct {
	store  *task.Store
	space  *workspace.Space
	client *llm.Client
	cfg    *task.Config
	state  *task.State
	kept   *llm.Kept

	failures    int           // server failures in a row
	copied      []string      // what the content of a file may have been copied from, see ends
	recheckCost float64       // seconds the last check took
	second      time.Duration // shorter in tests
}

// New makes a worker for a store that has a state.
func New(store *task.Store, space *workspace.Space, client *llm.Client, cfg *task.Config) *Worker {
	return &Worker{store: store, space: space, client: client, cfg: cfg, state: store.State,
		kept: llm.NewKept(filepath.Join(store.Dir, "replies.json")), second: time.Second}
}

// save panics when the disk does not take it: in an attempt that costs the attempt, elsewhere the worker ends and the supervisor
// starts another. To go on without a state would be to forget the work.
func (w *Worker) save() { must(w.store.Save()) }

// log: a line that cannot be written stops nothing.
func (w *Worker) log(event string, pairs ...any) { _ = w.store.Log(event, pairs...) }

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func (w *Worker) backTo(snapshot, aside string, newFiles bool) []string {
	files, err := w.space.BackTo(snapshot, aside, newFiles)
	must(err)
	return files
}

// request is one question to the model.
type request struct {
	messages    []llm.Message
	schema      *py.Object // nil: free text
	temperature float64
	seed        int64
	tokens      int // 0: as many as a reply may have
	stops       []llm.Stop
}

// ask gets one reply. It waits out a dead server (the supervisor restarts it) instead of failing the task. The only error is an
// llm.ContextOverflow.
func (w *Worker) ask(q request) (llm.Reply, error) {
	key, room := llm.Key(q.messages), q.tokens
	if room == 0 {
		room = w.cfg.ReplyTokens
	}
	if whole, there := w.kept.Whole(key); there {
		w.log("reply_reused", "chars", py.Len(whole.Text))
		return whole, nil
	}
	goesOn := q.schema == nil && w.cfg.Think == 0 // a forced format or a thought cannot be taken up in the middle
	var schema any
	if q.schema != nil && w.cfg.Constrain {
		schema = q.schema
	}
	for {
		half := ""
		if goesOn {
			half = w.kept.Half(key)
		}
		if py.Len(half) > 5*room { // as long as a reply may be, in pieces
			w.kept.Complete(key, llm.Reply{Cut: "length"})
			return llm.Reply{Text: half, Cut: "length"}, nil
		}
		asked, tokens := q.messages, room
		if half != "" {
			asked, tokens = continued(q.messages, half), max(200, room-py.Len(half)/4)
			w.log("reply_continued", "chars", py.Len(half))
		}
		var keep func(string, bool)
		if goesOn {
			keep = func(text string, now bool) { w.kept.Grow(key, text, now) }
		}
		reply, err := w.client.Chat(asked, schema, tokens, q.temperature, q.seed, q.stops, half, keep)
		var overflow llm.ContextOverflow
		if errors.As(err, &overflow) {
			return reply, overflow
		}
		if err != nil {
			w.failures++
			if goesOn && w.kept.Longer(key, half) {
				w.failures = 1 // it does get somewhere
			}
			w.log("server_error", "n", w.failures, "error", py.Head(err.Error(), 300))
			w.waitForServer()
			if w.failures >= 8 && w.client.Healthy() {
				return w.noReply(), nil
			}
			continue
		}
		_ = task.Transcript(w.store, q.messages, "model", w.client.Model, "thinking", reply.Thinking, "reply", reply.Text, "cut", reply.Cut,
			"temperature", py.Round(q.temperature, 2), "seed", q.seed)
		if reply.Cut == "first-token" {
			w.failures++
			w.client.FirstTokenS = min(1800, w.client.FirstTokenS*2) // a slow machine, or a hang
			w.log("no_first_token", "n", w.failures, "next_wait_s", w.client.FirstTokenS)
			if w.failures >= 3 {
				w.client.Beat(60, "sick")
				time.Sleep(w.second)
			}
			if w.failures >= 8 {
				return w.noReply(), nil
			}
			continue
		}
		w.failures = 0
		added, begin := strings.TrimPrefix(reply.Text, half), py.Head(bare(half), 30)
		if py.Len(begin) > 12 && strings.HasPrefix(bare(added), begin) { // a server that does not go on, but starts again
			reply.Text = added
		}
		w.kept.Complete(key, reply)
		return reply, nil
	}
}

// continued is the same question with the beginning of its answer.
func continued(messages []llm.Message, half string) []llm.Message {
	out := append([]llm.Message(nil), messages...)
	if last := len(out) - 1; last >= 0 && out[last].Role == "assistant" {
		out[last].Content += half
		return out
	}
	return append(out, llm.Message{Role: "assistant", Content: half})
}

// waitForServer waits longer after each failure. "sick" asks the supervisor to restart the server: alive but failing every request
// counts as dead.
func (w *Worker) waitForServer() {
	wait, note := min(30, 1<<min(w.failures, 5)), "wait"
	if w.failures >= 3 {
		note = "sick"
	}
	for until := time.Now().Add(time.Duration(wait) * w.second); time.Now().Before(until); time.Sleep(w.second / 2) {
		w.client.Beat(float64(wait+10), note)
	}
}

// noReply: the server is up, but fails on this request every time. Then it counts as an empty reply, so that the next request is
// another one.
func (w *Worker) noReply() llm.Reply {
	w.log("request_given_up", "n", w.failures)
	w.failures = 0
	return llm.Reply{Cut: "server"}
}

// seed is different in every turn and every run, yet the same when a turn is repeated after a crash.
func (w *Worker) seed(parts ...any) int64 {
	number, _ := strconv.ParseUint(digest(append([]any{w.state.Seed}, parts...)...), 16, 64)
	return int64(number % (1 << 31))
}

// ranOn: the reply did not end by itself; what came before the copying may be whole.
func ranOn(why string) bool {
	return why == "copying" || why == "repetition" || why == "length" || why == "turn-time"
}

// cutBy says why a reply is not whole, "" if it is.
func cutBy(reply llm.Reply) string {
	if reply.Cut == "" && reply.Finish == "length" {
		return "length"
	}
	return reply.Cut
}

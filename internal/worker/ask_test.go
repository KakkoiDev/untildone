package worker

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

const writeOK = `{"thought":"","tool":"write_file","path":"out.txt","content":"ok\n"}`

// tiny is the request that is as small as possible.
func (q *asked) tiny() bool { return q.body.Get("max_tokens") == int64(1) }

// short plays a task in this process, where a second of waiting is a millisecond. notes are what the heart said, in order.
func short(t *testing.T, cfg task.Config, script func(int, *asked) answer) (w *Worker, model *badModel, status string, notes []string) {
	t.Helper()
	model = serve(8192, script)
	t.Cleanup(model.Close)
	store, err := task.Open(filepath.Join(folder(t), "ws"))
	must(err)
	cfg.URL, cfg.ReplyTokens = model.URL+"/v1", min(2048, cfg.Ctx/4)
	must(store.Create("make out.txt say ok", projects[0].steps, []string{}, cfg))
	client := llm.New(cfg.URL, "bad", "", 0)
	client.FirstTokenS, client.IdleS, client.TurnS = cfg.FirstTokenS, cfg.IdleS, cfg.TurnS
	client.Beat = func(due float64, note string) {
		if len(notes) == 0 || notes[len(notes)-1] != note {
			notes = append(notes, note)
		}
	}
	w = New(store, workspace.New(filepath.Dir(store.Dir), nil, 60), client, &store.State.Config)
	w.second = time.Millisecond
	return w, model, w.Run(), notes
}

func events(w *Worker, name string) []*py.Object {
	return slices.DeleteFunc(w.store.Journal(), func(row *py.Object) bool { return row.String("event") != name })
}

// TestAServerThatFailsEverythingCostsNoTries: the model never had a chance, so the harness waits, longer each time.
func TestAServerThatFailsEverythingCostsNoTries(t *testing.T) {
	real := 0
	w, _, status, notes := short(t, settings(), func(_ int, q *asked) answer {
		if !q.tiny() {
			real++
		}
		if real <= 20 {
			return answer{how: "http"}
		}
		return answer{text: writeOK}
	})
	step := w.state.Steps[0]
	if status != "done" || step.Turns != 1 || step.Attempts != 1 || w.state.Trouble != "" {
		t.Errorf("%s after %d turns, %d attempts, %q", status, step.Turns, step.Attempts, w.state.Trouble)
	}
	var waits []string
	for _, row := range events(w, "server_fails") {
		waits = append(waits, py.Str(row.Get("wait_s")))
	}
	if got := strings.Join(waits, " "); !strings.HasPrefix(got, "30 60 120 240 300 300") {
		t.Error(got)
	}
	if len(events(w, "request_given_up")) != 0 || len(events(w, "server_works")) != 1 || !slices.Contains(notes, "failing") {
		t.Error("journal", events(w, "request_given_up"), events(w, "server_works"), notes)
	}
}

// TestAPromptThatFailsCosts: the server does the smallest request, so it is this one.
func TestAPromptThatFailsCosts(t *testing.T) {
	real := 0
	w, _, status, _ := short(t, settings(), func(_ int, q *asked) answer {
		if q.tiny() {
			return answer{text: "h"}
		}
		if real++; real <= 8 {
			return answer{how: "http"}
		}
		return answer{text: writeOK}
	})
	if status != "done" || w.state.Steps[0].Turns != 2 || len(events(w, "request_given_up")) != 1 || len(events(w, "server_fails")) != 0 {
		t.Error(status, w.state.Steps[0].Turns, events(w, "request_given_up"), events(w, "server_fails"))
	}
}

// TestThePromptGetsItsTriesAgain: the server works again after a long wait, but not for this prompt.
func TestThePromptGetsItsTriesAgain(t *testing.T) {
	real, tiny := 0, 0
	w, _, status, _ := short(t, settings(), func(_ int, q *asked) answer {
		if q.tiny() {
			if tiny++; tiny <= 2 {
				return answer{how: "http"}
			}
			return answer{text: "h"}
		}
		if real++; real <= 18 { // 8, 2 more while everything failed, 8
			return answer{how: "http"}
		}
		return answer{text: writeOK}
	})
	if status != "done" || w.state.Steps[0].Turns != 2 || len(events(w, "server_fails")) != 2 || len(events(w, "server_works")) != 1 || len(events(w, "request_given_up")) != 1 {
		t.Error(status, w.state.Steps[0].Turns, real, tiny)
	}
}

func TestTheTimeLimitEndsTheWaitForAFailingServer(t *testing.T) {
	cfg := settings()
	cfg.EndIn(1.5)
	began := time.Now()
	w, _, status, _ := short(t, cfg, func(int, *asked) answer { return answer{how: "http"} })
	step := w.state.Steps[0]
	if status != "incomplete" || step.Turns != 0 || !strings.Contains(w.state.Trouble, "HTTP 500") || time.Since(began) > 10*time.Second {
		t.Errorf("%s, %d turns, %q, %v", status, step.Turns, w.state.Trouble, time.Since(began))
	}
	if n := len(events(w, "request_given_up")); n > 1 {
		t.Error(n)
	}
}

// TestSilenceEverywhere: a server that takes each request and says nothing fails too.
func TestSilenceEverywhere(t *testing.T) {
	cfg, real := settings(), 0
	cfg.FirstTokenS = 0.02
	w, _, status, _ := short(t, cfg, func(_ int, q *asked) answer {
		if !q.tiny() {
			real++
		}
		if real <= 8 {
			return answer{how: "hang"}
		}
		return answer{text: writeOK}
	})
	if status != "done" || w.state.Steps[0].Turns != 1 || len(events(w, "server_fails")) != 1 {
		t.Error(status, w.state.Steps[0].Turns, fmt.Sprint(events(w, "server_fails")))
	}
}

// TestTheWindowIsLearnedFromARefusal: with the number the server gives, or without one.
func TestTheWindowIsLearnedFromARefusal(t *testing.T) {
	for said, want := range map[string][]int{
		`maximum context length is 2048 tokens`: {2048, 512},
		`the prompt is too long`:                {5734, 1433},
		`context length 100000`:                 {5734, 1433},
		`context length 300`:                    {1024, 256},
	} {
		w := &Worker{cfg: &task.Config{Ctx: 8192, ReplyTokens: 2048}, client: llm.New("http://127.0.0.1:1", "", "", 0)}
		w.store, _ = task.Open(t.TempDir())
		window := 0
		fmt.Sscanf(said[strings.LastIndex(said[:len(said)-1], " ")+1:], "%d", &window)
		if strings.Contains(said, "tokens") {
			window = 2048
		}
		w.shrink(llm.ContextOverflow{Reason: said, Window: window})
		if w.cfg.Ctx != want[0] || w.cfg.ReplyTokens != want[1] || w.client.Window != want[0] {
			t.Errorf("%s: %d %d %d", said, w.cfg.Ctx, w.cfg.ReplyTokens, w.client.Window)
		}
	}
}

// TestNoReplyOutlastsTheRun: the time limit ends a silent request and a long reply, and the part of a file that came stays.
func TestNoReplyOutlastsTheRun(t *testing.T) {
	for how, text := range map[string]string{"hang": "", "stall": "half of the file"} {
		cfg := settings()
		cfg.EndIn(1)
		began := time.Now()
		w, model, status, _ := short(t, cfg, func(_ int, q *asked) answer {
			if q.schema != "" {
				return answer{text: `{"thought":"","tool":"write_file","path":"out.txt"}`}
			}
			return answer{text: text, how: how}
		})
		if status != "incomplete" || time.Since(began) > 6*time.Second || len(model.requests) != 2 {
			t.Errorf("%s: %s after %v, %d requests", how, status, time.Since(began), len(model.requests))
		}
		if kept, _ := os.ReadFile(filepath.Join(w.store.Dir, "replies.json")); !strings.Contains(string(kept), text) {
			t.Error("the half file is gone")
		}
	}
}

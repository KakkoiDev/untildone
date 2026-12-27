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

// okTo writes ok into out.txt, whether it is asked for the action or, at once, for the file.
func okTo(q *asked) answer {
	if strings.HasPrefix(q.system, "You write one file") {
		return answer{text: "ok\n```"}
	}
	return answer{text: writeOK}
}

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
		return okTo(q)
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
		return okTo(q)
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
		return okTo(q)
	})
	if status != "done" || w.state.Steps[0].Turns != 2 || len(events(w, "server_fails")) != 2 || len(events(w, "server_works")) != 2 || len(events(w, "request_given_up")) != 1 {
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
		return okTo(q)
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
		if status != "incomplete" || time.Since(began) > 6*time.Second || len(model.requests) != 1 { // the step makes one file, so the first request is for it
			t.Errorf("%s: %s after %v, %d requests", how, status, time.Since(began), len(model.requests))
		}
		if kept, _ := os.ReadFile(filepath.Join(w.store.Dir, "replies.json")); !strings.Contains(string(kept), text) {
			t.Error("the half file is gone")
		}
	}
}

// idle is a worker that has not begun, in this process.
func idle(t *testing.T, steps []task.Item, script func(int, *asked) answer) (*Worker, *badModel) {
	t.Helper()
	model := serve(8192, script)
	t.Cleanup(model.Close)
	cfg := settings()
	cfg.URL, cfg.ReplyTokens = model.URL+"/v1", 2048
	store, err := task.Open(filepath.Join(folder(t), "ws"))
	must(err)
	must(store.Create("x", steps, []string{}, cfg))
	return New(store, workspace.New(filepath.Dir(store.Dir), nil, 60), llm.New(cfg.URL, "bad", "", 0), &store.State.Config), model
}

// TestTheStepThatCrashesIsLeft: the one that was worked on, not the first one that is open.
func TestTheStepThatCrashesIsLeft(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "make out.txt say ok", Check: "grep -q ok out.txt"}, {Text: "crash", Check: "false"}}, func(_ int, q *asked) answer { return okTo(q) })
	w.state.Steps[1].Status = "active"
	must(os.WriteFile(filepath.Join(w.store.Dir, "skip"), nil, 0o666))
	if status := w.Run(); status != "finished" || w.state.Steps[0].Status != "done" || w.state.Steps[1].Status != "settled" || w.state.Steps[1].Attempts > 0 {
		t.Errorf("%s %+v %+v", status, w.state.Steps[0], w.state.Steps[1])
	}
}

// TestTheLastRoundOfChecksCannotHoldUpTheEnd: no step is open, and the worker dies in the last look at the checks every time.
func TestTheLastRoundOfChecksCannotHoldUpTheEnd(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "a", Check: "echo > looked; false"}}, func(_ int, q *asked) answer { return okTo(q) })
	w.state.Steps[0].Status = "settled"
	must(os.WriteFile(filepath.Join(w.store.Dir, "skip"), nil, 0o666))
	if status := w.Run(); status != "finished" || !strings.Contains(w.state.Why, "last round of checks") || exists(filepath.Join(w.space.Root, "looked")) {
		t.Errorf("%s %q", status, w.state.Why)
	}
}

// TestAPlanOfOneStepKeepsIt, even if the model says that its file is only read: without it nothing would be left.
func TestAPlanOfOneStepKeepsIt(t *testing.T) {
	t.Setenv("UNTILDONE_WITHOUT", "truth-stays") // with that rule nobody asks
	for names, want := range map[string]int{"story.txt": 1, "story.txt out.txt": 1, "in.txt out.txt": 2} {
		var steps []string
		for _, name := range strings.Fields(names) {
			steps = append(steps, fmt.Sprintf(`{"file":"%s","do":"Change the words in %[1]s to upper case","contains":["ONCE"]}`, name))
		}
		w, _ := idle(t, nil, func(_ int, q *asked) answer {
			if strings.Contains(q.last, "Answer change or read") || strings.Contains(q.last, "exactly the same as now") {
				return answer{text: `{"answer":"read"}`}
			}
			return answer{text: `{"steps":[` + strings.Join(steps, ",") + `]}`}
		})
		must(os.WriteFile(filepath.Join(w.space.Root, "story.txt"), []byte("once\n"), 0o666))
		w.Plan(true)
		if got := w.state.Steps; len(got) != want || !strings.Contains(got[0].Text, "Change the words") || want == 1 && names != "story.txt" && !strings.Contains(got[0].Text, "out.txt") {
			t.Errorf("%s: %d steps, the first: %s", names, len(got), got[0].Text)
		}
	}
}

// TestACheckOfTheAssignmentIsUseless, unless the step is about that file.
func TestACheckOfTheAssignmentIsUseless(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Write a page"}, {Text: "Add a step to TASK.md"}}, nil)
	const check = "grep -q nothing TASK.md"
	if first, second := w.useless(w.state.Steps[0], check), w.useless(w.state.Steps[1], check); first == "" || !strings.Contains(first, "assignment") || second != "" {
		t.Errorf("%q %q", first, second)
	}
}

// TestAReplyInPiecesHasAnEnd: what was kept is already five times as long as a reply may be, so nothing more is asked.
func TestAReplyInPiecesHasAnEnd(t *testing.T) {
	for letters, want := range map[int]int{50: 1, 51: 0} {
		w, model := idle(t, nil, func(int, *asked) answer { return answer{text: "the end"} })
		q := request{messages: dialog("s", "u", ""), tokens: 10}
		w.kept.Grow(llm.Key(q.messages), strings.Repeat("x", letters), true)
		reply, err := w.ask(q)
		if err != nil || len(model.requests) != want || want == 0 && (reply.Cut != "length" || len(reply.Text) != letters) {
			t.Errorf("%d letters: %d requests, %q %q %v", letters, len(model.requests), reply.Text, reply.Cut, err)
		}
	}
}

// TestAfterOnePauseThePromptGetsItsTriesAgain: before a pause it is the prompt that fails, after one it may have been the server.
func TestAfterOnePauseThePromptGetsItsTriesAgain(t *testing.T) {
	for pauses, given := range map[int]bool{0: true, 1: false} {
		w, _ := idle(t, nil, func(int, *asked) answer { return answer{text: "x"} })
		w.failures, w.pauses = tooOften, pauses
		if got := w.givenUp("why"); got != given || !given && w.failures != 0 {
			t.Errorf("%d pauses: %v, %d failures", pauses, got, w.failures)
		}
	}
}

// TestAFinishedStepThatIsBrokenAtTheLimitIsNotDone: the time is over, or the attempts are, and a check of finished work fails.
func TestAFinishedStepThatIsBrokenAtTheLimitIsNotDone(t *testing.T) {
	for name, limit := range map[string]func(w *Worker){"time": func(w *Worker) { w.cfg.Deadline = 1 }, "attempts": func(w *Worker) { w.cfg.MaxAttempts, w.state.Steps[2].Attempts = 1, 1 }} {
		w, model := idle(t, []task.Item{{Text: "a", Check: "test ! -e a.txt"}, {Text: "b", Check: "test -e a.txt"}, {Text: "c", Check: "false"}}, nil)
		w.state.Steps[0].Status, w.state.Steps[1].Status = "done", "done"
		must(os.WriteFile(filepath.Join(w.space.Root, "a.txt"), nil, 0o666))
		limit(w)
		if status := w.Run(); status != "incomplete" || w.state.Steps[0].Status != "todo" || w.state.Steps[1].Status != "done" || len(model.requests) > 0 {
			t.Errorf("%s: %s, %s and %s", name, status, w.state.Steps[0].Status, w.state.Steps[1].Status)
		}
	}
}

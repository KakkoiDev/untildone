package worker

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/actions"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// theories plays a step whose program never prints the right thing, and counts how often the model was asked what is wrong.
func theories(t *testing.T, check string) (theory, versions int) {
	t.Helper()
	s := scene{goal: "Greet", cfg: settings(), window: 8192, files: map[string]string{"want.txt": "hello\n"},
		steps: []task.Item{{Text: "Write hello.py that prints hello", Check: check}}}
	s.cfg.MaxAttempts = 2
	body := 0
	s.script = func(_ int, q *asked) answer {
		switch {
		case strings.HasPrefix(q.system, "You find mistakes"):
			return answer{text: "The order of the lines is wrong."}
		case strings.HasPrefix(q.system, "You edit files one line"):
			return answer{text: "print('hello:')\n```"}
		case strings.HasPrefix(q.system, "You are a worker") && !strings.HasSuffix(q.last, "one ``` code block and nothing else."):
			return answer{text: `{"thought":"It must print hello.","tool":"write_file","path":"hello.py"}`}
		}
		body++
		return answer{text: "print('hello:" + strings.Repeat("!", body) + "')\n```"}
	}
	got := play(t, s, 1)
	for _, request := range got.requests {
		if strings.HasPrefix(read(request).system, "You find mistakes") {
			theory++
		}
	}
	events := map[string]int{}
	for _, line := range got.journal {
		if _, rest, found := strings.Cut(line, `"event": "`); found {
			name, _, _ := strings.Cut(rest, `"`)
			events[name]++
		}
	}
	t.Logf("%s: %v", check, events)
	return theory, events["version"]
}

// TestTheModelIsNotAskedForATheoryWhenTheCheckSaysWhatHappened: an 8B model's program printed `the: 4` where `the 4` was wanted. Asked
// what was wrong, it said three times that the order of the lines was wrong, and its next versions were written to that. The check
// had printed what came out and what was wanted. Only a check that prints nothing leaves the question to the model.
func TestTheModelIsNotAskedForATheoryWhenTheCheckSaysWhatHappened(t *testing.T) {
	if asked, _ := theories(t, "python3 hello.py | diff - want.txt"); asked != 0 {
		t.Errorf("the check printed the difference, and the model was asked for a theory %d times", asked)
	}
	if asked, _ := theories(t, "python3 hello.py | grep -qx hello"); asked == 0 {
		t.Errorf("the check printed nothing, and the model was not asked what is wrong")
	}
	t.Setenv("UNTILDONE_WITHOUT", "no-theory")
	if asked, _ := theories(t, "python3 hello.py | diff - want.txt"); asked == 0 {
		t.Errorf("without the rule the model is asked, as before")
	}
}

func TestWhenACheckSaysSomething(t *testing.T) {
	for text, want := range map[string]bool{
		"":         false,
		"exit 1\n": false,
		"exit 1\nthe check printed nothing, and its exit code says that it failed": false,
		"exit 1\n1c1\n< the: 4\n---\n> the 4":                                      true,
	} {
		if got := saysSomething(text); got != want {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
}

// TestAnotherVersionIsAskedForWithTheFactsAlone: the fresh conversation holds the brief with what the check printed, then the
// question, in one message; no theory of the model stands between them.
func TestAnotherVersionIsAskedForWithTheFactsAlone(t *testing.T) {
	for _, off := range []string{"", "no-theory"} {
		t.Setenv("UNTILDONE_WITHOUT", off)
		w, model := idle(t, []task.Item{{Text: "Write hello.py that prints hello", Check: "python3 hello.py | diff - want.txt"}}, func(_ int, q *asked) answer {
			if strings.HasPrefix(q.system, "You find mistakes") {
				return answer{text: "The order of the lines is wrong."}
			}
			return answer{text: "print('hello')\n```"}
		})
		fill(t, w, map[string]string{"want.txt": "hello\n", "hello.py": "print('hello:')\n"})
		step := w.state.Steps[0]
		if w.check(step) {
			t.Fatal("the check passed")
		}
		text, _, good := w.version(step, "You are a worker.", actions.Opening("hello.py"), "hello.py", 0)
		if !good || !strings.Contains(text, "print('hello')") {
			t.Errorf("%q: the version is %q, usable %v", off, text, good)
		}
		told := strings.Join(model.requests, "\n")
		if theory := strings.Contains(told, "The order of the lines is wrong"); theory != (off != "") {
			t.Errorf("%q: the model's theory is in the requests: %v", off, theory)
		}
		last := read(model.requests[len(model.requests)-1])
		if facts := strings.Contains(last.last, "hello:"); facts != (off == "") || !strings.HasSuffix(py.Strip(last.last), "nothing else.") {
			t.Errorf("%q: the last message must hold what the check printed and end with the question:\n%s", off, last.last)
		}
	}
}

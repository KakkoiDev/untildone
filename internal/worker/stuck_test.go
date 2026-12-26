package worker

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// TestAFailureWithANewNameEachTimeIsTheSameFailure: the message holds the name of a temporary file. An 8B model wrote the same wrong
// program for 16 turns, and no other version was ever drawn, because each message looked new.
func TestAFailureWithANewNameEachTimeIsTheSameFailure(t *testing.T) {
	s := scene{goal: "x", files: map[string]string{}, cfg: settings(), window: 8192, steps: []task.Item{{Text: "Write two.py", Check: "python3 -c 'import two; two.start()'"}}}
	s.cfg.AttemptTurns, s.cfg.MaxAttempts = 2, 1
	wrong, right := "import tempfile\n\ndef start():\n    raise ValueError(tempfile.mktemp())", "def start():\n    pass"
	s.script = turnsAndTexts(func(int) string { return "two.py" }, func(n int) string { // in its turns the same twice; asked afresh, the right one
		if n <= 2 {
			return wrong
		}
		return right
	})
	got := play(t, s, 1)
	if !strings.Contains(got.files, "== two.py\n"+right) || !strings.Contains(got.state, `"status": "done"`) {
		t.Errorf("no other version was drawn\n%s\n%s", got.files, strings.Join(got.journal, "\n"))
	}
}

func TestWhatTwoOutputsHaveInCommon(t *testing.T) {
	for _, c := range [][3]string{
		{"exit 1\nno file /tmp/tmpab.png here", "exit 1\nno file /tmp/tmpxy.png here", "exit 1 no file # here"},
		{"exit 1\nsame", "exit 1\nsame", "exit 1\nsame"},
		{"a\nb\nc d", "c d\na", "a\nc d"}, // another number of words: the lines that are in both
		{"a", "", ""},
	} {
		if got := common(c[0], c[1]); got != c[2] {
			t.Errorf("common(%q, %q) = %q, want %q", c[0], c[1], got, c[2])
		}
	}
}

// TestLookingAroundEndsWhenAFileIsToBeWritten: after three turns that changed nothing, commands are not offered until a file changes.
func TestLookingAroundEndsWhenAFileIsToBeWritten(t *testing.T) {
	s := scene{goal: "x", cfg: settings(), window: 8192, steps: []task.Item{{Text: "Write one.txt", Check: "false"}}}
	s.cfg.AttemptTurns, s.cfg.MaxAttempts, s.cfg.Versions = 5, 1, 0
	calls := []string{"", "echo 1", "echo 2", "echo 3", "one.txt", "echo 5"}
	s.script = turnsAndTexts(func(n int) string { return calls[min(n, len(calls)-1)] }, func(int) string { return "text" })
	var offered []bool
	for _, request := range play(t, s, 1).requests {
		q := read(request)
		if !strings.HasPrefix(q.system, "You are a worker") {
			continue
		}
		run := false
		for _, one := range q.body.Get("response_format").(*py.Object).Get("json_schema").(*py.Object).Get("schema").(*py.Object).Get("anyOf").([]any) {
			run = run || one.(*py.Object).Get("properties").(*py.Object).Get("tool").(*py.Object).String("const") == "run"
		}
		offered = append(offered, run)
	}
	if want := []bool{true, true, true, false, true}; len(offered) != len(want) || offered[3] != want[3] || !offered[0] || !offered[4] {
		t.Errorf("run offered: %v, want %v", offered, want)
	}
}

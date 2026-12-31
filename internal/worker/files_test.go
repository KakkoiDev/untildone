package worker

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func TestAStepMayWriteEveryProgramThatItNames(t *testing.T) {
	for text, want := range map[string]string{
		"Write a.py, which reads the text, b.py, which cuts it, and c.py with the command x": "a.py b.py c.py",
		"Write a.py, and use it in later.py":                                                 "a.py",         // the next step makes it
		"Write a.py, which reads b.txt":                                                      "a.py",         // no program
		"Rename old.py to a.py, which c.py will call":                                        "a.py",         // it takes something away
		"Write a.py and use it in main.py":                                                   "main.py a.py", // as before: main.py is there and nothing uses a.py
	} {
		w, _ := idle(t, []task.Item{{Text: text, Check: "false"}, {Text: "Write later.py"}}, func(int, *asked) answer { return answer{} })
		putFiles(t, w, map[string]string{"main.py": "x = 1\n"})
		step := w.state.Steps[0]
		w.prepare(step)
		if got := strings.Join(w.named(step), " "); got != "a.py" && !strings.HasPrefix(text, "Rename") {
			t.Errorf("%s: first %q", text, got)
		}
		all := map[string]string{"a.py": "y = 1\n"}
		if strings.Contains(want, "c.py") {
			all["b.py"], all["c.py"] = "y = 1\n", "y = 1\n"
		}
		putFiles(t, w, map[string]string{"a.py": "y = 1\n"})
		for range 2 { // when only the first is there, and when all are
			if got := strings.Join(w.named(step), " "); got != want {
				t.Errorf("%s: then %q", text, got)
			}
			putFiles(t, w, all)
		}
	}
}

package worker

import (
	"slices"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func TestWhatACheckOfThePersonComparesWith(t *testing.T) {
	w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
	for name, text := range map[string]string{"go.sh": "python3 show.py b a\n", "go.out": "a\n", "in.txt": "b a\n", "out.txt": "old\n", "want it.txt": "a\n", "hello.sh": "echo hello\n", "show.py": "print()\n"} {
		write(under(w.space.Root, name), text)
	}
	w.state.Goal = "show.py prints words."
	w.state.Steps = []*task.Step{{ID: 1, Text: "Repair the order", Status: "active"}}
	for check, names := range map[string][]string{
		"bash go.sh | diff - go.out":                       {"go.out", "go.sh"},
		"bash go.sh | diff -u - ./go.out && true":          {"go.out", "go.sh"},
		"python3 show.py in.txt | cmp - 'want it.txt'":     {"want it.txt"},
		"python3 show.py in.txt | diff go.out -":           {"go.out"},
		"diff <(python3 show.py in.txt) go.out":            {"go.out"},
		"diff go.out <(python3 show.py in.txt)":            {"go.out"},
		"python3 show.py > out.txt && diff out.txt go.out": {"go.out"},
		"python3 show.py && diff made.txt go.out":          {"go.out"},
		"diff out.txt go.out":                              nil,        // nobody knows which one is the work
		"bash hello.sh | diff - go.out":                    {"go.out"}, // the script is the work
		"python3 show.py | diff - gone.out":                nil,
		"python3 show.py | grep -q a":                      nil,
		"python3 show.py | diff - ../go.out":               nil,
	} {
		if got := w.ownAnswers(check); !slices.Equal(got, names) {
			t.Errorf("%s: %q, not %q", check, got, names)
		}
	}
	for text, ordered := range map[string]bool{"Update go.out": true, "Write go.out": true, "Create show.py and `data/go.out`.": true, "Write show.py. go.out is what it prints": false,
		"Make show.py print what is in go.out": false, "Write show.py, go.out shows what it prints": false, "Write go.out.txt": false} {
		w.state.Steps[0].Text = text
		if got := w.toWrite("go.out"); got != ordered {
			t.Errorf("%s: %v", text, got)
		}
	}
}

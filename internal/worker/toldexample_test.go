package worker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func TestTheTaskTellsHowItsExampleIsRun(t *testing.T) {
	files := map[string]string{"a.txt": "a\n", "b.txt": "b\n", "c.txt": "c\n", "box/x.txt": "x\n"}
	for _, c := range []struct {
		goal string
		want []string // command, then answer
		more bool
	}{
		{"Write p.py: `python3 p.py ROUTES REQUESTS` answers. a.txt and b.txt are an example, and c.txt is what is printed for them.",
			[]string{"python3 p.py a.txt b.txt > c.txt", "python3 p.py a.txt c.txt > b.txt", "python3 p.py b.txt c.txt > a.txt"}, true},
		{"Write p.py: `python3 p.py FILE WIDTH` wraps. For `python3 p.py a.txt 20` it prints c.txt.", []string{"python3 p.py a.txt 20 > c.txt"}, true},
		{"Write p.py: `python3 p.py FOLDER` lists. `python3 p.py box` prints c.txt.", []string{"python3 p.py box > c.txt"}, true},
		{"Write p.py: `python3 p.py FILE` shouts. a.txt goes in and c.txt comes out.", []string{"python3 p.py a.txt > c.txt", "python3 p.py c.txt > a.txt"}, false},
		{"Write p.py: `python3 p.py <FILE.txt>` shouts. a.txt goes in and c.txt comes out.", []string{"python3 p.py a.txt > c.txt", "python3 p.py c.txt > a.txt"}, false},
		{"Write p.py: `cat a.txt | python3 p.py FILE` shouts, see c.txt.", nil, false},
		{"Write p.py that shouts. a.txt goes in and c.txt comes out.", nil, false},
		{"Write p.py: `python3 p.py FILE` shouts. a.txt goes in. Write c.txt with what comes out.", nil, false},
	} {
		w, _ := idle(t, []task.Item{{Text: "Write p.py"}}, func(int, *asked) answer { return answer{} })
		w.state.Goal = c.goal
		must(os.MkdirAll(filepath.Join(w.space.Root, "box"), 0o777))
		fill(t, w, files)
		var got []string
		for _, o := range w.tellable("p.py") {
			got = append(got, o.command+" > "+o.answer)
		}
		if strings.Join(got, "; ") != strings.Join(c.want, "; ") {
			t.Errorf("%s\n got %q\nwant %q", c.goal, got, c.want)
		}
		if w.saysMore("p.py") != c.more {
			t.Errorf("%s: more is %v", c.goal, !c.more)
		}
	}
}

func TestANameIsNoWish(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Write p.py"}}, func(int, *asked) answer { return answer{} })
	w.state.Goal = "Write p.py. edits.txt is an example."
	if w.toChange("edits.txt") {
		t.Error("edits.txt is the name of the file")
	}
}

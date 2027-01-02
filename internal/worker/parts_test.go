package worker

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func TestScratchFileIsKeptAfterCleanup(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Write part.py"}, {Text: "Write main.py"}}, func(int, *asked) answer { return answer{} })
	parts := w.state.Steps
	parts[0].PartOf, parts[0].Creates = "main.py", []string{"part.py"}
	parts[1].Creates = []string{"main.py"}
	putFiles(t, w, map[string]string{"part.py": "x = 1\n", "main.py": "import part\n"})
	must(w.space.SaveOriginal(filepath.Join(w.store.Dir, "original")))
	putFiles(t, w, map[string]string{"debug.py": "my notes\n"})
	w.clearScratch(parts[1])
	if w.exists("debug.py") {
		t.Error("scratch file stayed in the project")
	}
	paths, err := filepath.Glob(filepath.Join(w.store.Dir, "set-aside", "step*-scratch-*", "debug.py"))
	if err != nil || len(paths) != 1 {
		t.Fatalf("scratch file in set-aside: %v, %v", paths, err)
	}
	body, err := os.ReadFile(paths[0])
	if err != nil || string(body) != "my notes\n" {
		t.Fatalf("saved scratch content: %q, %v", body, err)
	}
}

func TestThePartsComeBeforeTheirProgram(t *testing.T) {
	const goal = "Build an interpreter. `python3 mini.py FILE` runs FILE. Give each part a file of its own."
	for _, c := range []struct {
		name, goal, without string
		keys, want          []string
		program             string
	}{
		{"parts", goal, "", []string{"mini.py", "lexer.py", "parser.py", "README.md"}, []string{"lexer.py", "parser.py", "mini.py", "README.md"}, "mini.py"},
		{"tests are no part", goal, "", []string{"mini.py", "lexer.py", "test_mini.py"}, []string{"lexer.py", "mini.py", "test_mini.py"}, "mini.py"},
		{"one program", goal, "", []string{"mini.py", "README.md"}, []string{"mini.py", "README.md"}, ""},
		{"two that are started", goal + " `python3 show.py` shows.", "", []string{"mini.py", "show.py", "lexer.py"}, []string{"mini.py", "show.py", "lexer.py"}, ""},
		{"none is started", "Build mini.py from lexer.py", "", []string{"mini.py", "lexer.py"}, []string{"mini.py", "lexer.py"}, ""},
		{"another language", goal, "", []string{"mini.py", "install.sh"}, []string{"mini.py", "install.sh"}, ""},
		{"a script does not stand in the way", goal, "", []string{"mini.py", "lexer.py", "install.sh"}, []string{"lexer.py", "mini.py", "install.sh"}, "mini.py"},
		{"without the rule", goal, "parts-first", []string{"mini.py", "lexer.py"}, []string{"mini.py", "lexer.py"}, ""},
	} {
		t.Setenv("UNTILDONE_WITHOUT", c.without)
		w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
		w.state.Goal = c.goal
		var steps []part
		for _, key := range c.keys {
			steps = append(steps, part{key: key, do: "Write " + key})
		}
		ordered, program := w.partsFirst(steps)
		var got []string
		for _, s := range ordered {
			got = append(got, s.key)
		}
		if strings.Join(got, " ") != strings.Join(c.want, " ") || program != c.program {
			t.Errorf("%s: %q for %q", c.name, got, program)
		}
	}
}

func TestEachStepKnowsTheParts(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Write lexer.py: cut the text"}, {Text: "Write parser.py: make the tree"}, {Text: "Write mini.py: run a file"}, {Text: "Write README.md"}},
		func(int, *asked) answer { return answer{} })
	s := w.state.Steps
	if w.partsSaid(s[2]) != "" {
		t.Error("a plan without parts speaks of them")
	}
	s[0].PartOf, s[1].PartOf, s[0].Status = "mini.py", "mini.py", "done"
	for n, want := range [][]string{
		1: {"(is there) Write lexer.py", "(NOW) Write parser.py", "(comes later) Write mini.py", "Write only the part of this step"},
		2: {"(is there) Write lexer.py", "(comes later) Write parser.py", "(NOW) Write mini.py", "mini.py puts the parts together"},
	} {
		for _, text := range want {
			if said := w.partsSaid(s[n]); !strings.Contains(said, text) {
				t.Errorf("step %d: no %q in\n%s", n+1, text, said)
			}
		}
	}
	if w.partsSaid(s[3]) != "" {
		t.Error("the README is no part")
	}
}

func TestAPartIsProvenByItsProgram(t *testing.T) {
	for _, c := range []struct {
		status, from string
		unproven     int
	}{{"done", "model", 0}, {"done", "user", 0}, {"done", "file", 2}, {"settled", "model", 1}} {
		state := &task.State{Steps: []*task.Step{
			{ID: 1, Status: "done", CheckFrom: "file", Check: "test -s lexer.py", PartOf: "mini.py", Creates: []string{"lexer.py"}},
			{ID: 2, Status: c.status, CheckFrom: c.from, Check: "python3 mini.py | grep -qx 42", Creates: []string{"mini.py"}},
		}}
		if steps, _ := Untested(state); len(steps) != c.unproven {
			t.Errorf("%+v: %d steps are unproven", c, len(steps))
		}
	}
}

func TestAReplyHasAQuarterOfTheWindow(t *testing.T) {
	for ctx, want := range map[int]int{2048: 512, 8192: 2048, 16384: 4096, 131072: 8192} {
		if got := ReplyRoom(ctx); got != want {
			t.Errorf("%d: %d", ctx, got)
		}
	}
	t.Setenv("UNTILDONE_WITHOUT", "room-to-write")
	if got := ReplyRoom(16384); got != 2048 {
		t.Errorf("without the rule: %d", got)
	}
}

func TestTheProgramOfPartsMayChangeThem(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Write lexer.py: cut the text"}, {Text: "Write parser.py: make the tree"}, {Text: "Write mini.py: run a file"}}, func(int, *asked) answer { return answer{} })
	s := w.state.Steps
	s[0].PartOf, s[1].PartOf = "mini.py", "mini.py"
	s[0].Check, s[0].CheckFrom = "test -s lexer.py && grep -q cut lexer.py", "file"
	putFiles(t, w, map[string]string{"lexer.py": "a = 1\n", "parser.py": "b = 1\n", "notes.py": "c = 1\n"})
	may := func(step *task.Step) string {
		return strings.Join((&attempt{Worker: w, step: step, way: "named"}).mayWrite(), " ")
	}
	if got := may(s[2]); got != "mini.py" {
		t.Errorf("before there is a program: %q", got)
	}
	putFiles(t, w, map[string]string{"mini.py": "import lexer\n"})
	if got := may(s[2]); got != "lexer.py parser.py mini.py debug.py" {
		t.Errorf("the program: %q", got)
	}
	if got := may(s[1]); got != "parser.py" {
		t.Errorf("a part: %q", got)
	}
	if w.partsOpen(s[2]); strings.Contains(s[0].Check, "grep") || !strings.Contains(s[0].Check, "lexer.py") {
		t.Errorf("the check of a part: %q", s[0].Check)
	}
	s[2].LastCheck = `File "parser.py", line 1`
	if shown := w.sources(s[2], 4000); len(shown) == 0 || !strings.HasPrefix(shown[0], "--- parser.py") {
		t.Errorf("the part that the traceback names is not first: %q", shown)
	}
	t.Setenv("UNTILDONE_WITHOUT", "mend-parts")
	if got := may(s[2]); got != "mini.py" {
		t.Errorf("without the rule: %q", got)
	}
}

func TestDataThatNobodyAskedForIsNoStep(t *testing.T) {
	w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
	w.state.Goal = "`python3 shop.py FILE` keeps all in the database FILE. Save the sums in sums.txt."
	steps := []part{{key: "shop.py", do: "a"}, {key: "shop.db", do: "b"}, {key: "sums.txt", do: "c"}, {key: "hints.txt", do: "e"}, {key: "README.md", do: "d"}, {key: "Write it", do: "Write it"}}
	var got []string
	for _, s := range w.nobodyAsked(steps, w.starts(steps)) {
		got = append(got, s.key)
	}
	if strings.Join(got, ",") != "shop.py,sums.txt,hints.txt,README.md,Write it" {
		t.Errorf("%q", got)
	}
	if left := w.nobodyAsked(steps[1:], w.starts(steps[1:])); len(left) != 5 {
		t.Errorf("without a program: %d", len(left))
	}
}

func TestTheProgramIsShownBeforeTheExamples(t *testing.T) {
	w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
	put := func(name string, size int) { write(under(w.space.Root, name), strings.Repeat("x", size)) }
	put("a.py", 500)
	put("b.py", 600)
	put("main.py", 700)
	put("one.txt", 900)
	put("two.txt", 900)
	w.state.Steps = []*task.Step{{ID: 1, Text: "Write a.py", Status: "done", PartOf: "main.py", Creates: []string{"a.py"}}, {ID: 2, Text: "Write b.py", Status: "done", PartOf: "main.py", Creates: []string{"b.py"}},
		{ID: 3, Text: "Write main.py", Status: "active", Creates: []string{"main.py"}, Check: "python3 main.py one.txt | diff - two.txt"}}
	names := func() (out []string) {
		for _, text := range w.sources(w.state.Steps[2], 3000) {
			out = append(out, strings.Fields(text)[1])
		}
		return out
	}
	if got := strings.Join(names(), " "); got != "a.py b.py main.py one.txt" {
		t.Errorf("%q", got)
	}
	w.state.Steps[2].LastCheck = "File \"b.py\", line 1"
	if got := strings.Join(names(), " "); got != "b.py a.py main.py one.txt" {
		t.Errorf("after a traceback: %q", got)
	}
}

// The same for the steps of a person: the last one tries the whole program with ten small examples, and they left no room for the program.
func TestARepairIsShownThePrograms(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Write money.py and trip.py", Check: "true"}, {Text: "Try the whole program trip.py, and repair what is not right", Check: "python3 trip.py"}},
		func(int, *asked) answer { return answer{} })
	s := w.state.Steps
	s[0].Status, s[0].Creates = "done", []string{"money.py", "trip.py"}
	files := map[string]string{"money.py": strings.Repeat("m", 900), "trip.py": strings.Repeat("t", 900)}
	for n := range 8 {
		files[fmt.Sprintf("right/%d.txt", n)] = strings.Repeat("r", 300)
	}
	putFiles(t, w, files)
	s[1].LastCheck = "File \"money.py\", line 1"
	if shown := w.sources(s[1], 3000); !strings.HasPrefix(shown[0], "--- money.py") || !strings.HasPrefix(shown[1], "--- trip.py") {
		t.Errorf("%.40q", shown)
	}
}

func TestARepairMayWriteWhatEarlierStepsMade(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Write blocks.py and site.py", Check: "true"}, {Text: "Try the whole program site.py, and repair what is not right", Check: "python3 site.py"},
		{Text: "Write pages.py", Check: "true"}, {Text: "Correct the words in notes.md", Check: "grep -q x notes.md"}}, func(int, *asked) answer { return answer{} })
	s := w.state.Steps
	s[0].Status, s[0].Creates, s[0].Touched = "done", []string{"blocks.py", "site.py", "test_blocks.py"}, []string{"site.py", "readme.md"}
	s[2].Creates = []string{"pages.py"}
	putFiles(t, w, map[string]string{"blocks.py": "a = 1\n", "site.py": "import blocks\n", "mine.py": "b = 1\n", "test_blocks.py": "c = 1\n", "readme.md": "d\n", "notes.md": "e\n"})
	may := func(step *task.Step) string {
		return strings.Join((&attempt{Worker: w, step: step, way: "named"}).mayWrite(), " ")
	}
	for n, want := range map[int]string{1: "site.py blocks.py", 2: "pages.py", 3: "notes.md"} {
		if got := may(s[n]); got != want {
			t.Errorf("step %d: %q", n+1, got)
		}
	}
	if said := w.brief(s[1], "named")(nil, 9000); !strings.Contains(said, "change it only where the check shows a mistake in it") {
		t.Errorf("it is told to leave it:\n%s", said)
	}
	t.Setenv("UNTILDONE_WITHOUT", "mend-earlier")
	if got := may(s[1]); got != "site.py" {
		t.Errorf("without the rule: %q", got)
	}
}

// TestAPartThatTheProgramDoesNotUse (rule part-is-used).
func TestAPartThatTheProgramDoesNotUse(t *testing.T) {
	for _, c := range []struct {
		name  string
		files map[string]string
		apart bool
	}{
		{"not used", map[string]string{"main.py": "print('encode'.encode())\n"}, true},
		{"imported", map[string]string{"main.py": "import os, encode\nprint(encode.x)\n"}, false},
		{"over lines", map[string]string{"main.py": "from . import (\n    a,\n    encode,\n)\nprint(encode.x)\n"}, false},
		{"by another one", map[string]string{"main.py": "import mid\nprint(mid.x)\n", "mid.py": "from encode import x\n\n\ndef twice():\n    return 2 * x\n"}, false},
		{"imported and never named again", map[string]string{"main.py": "import os, encode\nprint(1)\n"}, true}, // the rule named-again
		{"by another one that is never named again", map[string]string{"main.py": "import mid\nprint(1)\n", "mid.py": "from encode import x\nprint(x)\n"}, false},
		{"by one that is not used", map[string]string{"main.py": "print(1)\n", "mid.py": "from encode import x\n"}, true},
		{"by a name that is worked out", map[string]string{"main.py": "import importlib\nfor n in names(): importlib.import_module(n)\n"}, false},
		{"started", map[string]string{"main.py": "import subprocess\nsubprocess.run(['python3', 'encode.py'])\n"}, false},
		{"no program yet", nil, false},
	} {
		w, _ := idle(t, []task.Item{{Text: "Write encode.py"}, {Text: "Write main.py"}}, func(int, *asked) answer { return answer{} })
		part := w.state.Steps[0]
		part.PartOf, part.Creates = "main.py", []string{"encode.py"}
		putFiles(t, w, map[string]string{"encode.py": "x = 1\n"})
		putFiles(t, w, c.files)
		if w.partsApart(); part.Apart != c.apart {
			t.Errorf("%s: %v", c.name, part.Apart)
		}
	}
	// As the test was before the rule named-again, and as it still is without it: an import alone is a use.
	t.Setenv("UNTILDONE_WITHOUT", "named-again")
	for name, files := range map[string]map[string]string{
		"imported":       {"main.py": "import os, encode\n"},
		"over lines":     {"main.py": "from . import (\n    a,\n    encode,\n)\n"},
		"by another one": {"main.py": "import mid\n", "mid.py": "from encode import x\n"},
	} {
		w, _ := idle(t, []task.Item{{Text: "Write encode.py"}, {Text: "Write main.py"}}, func(int, *asked) answer { return answer{} })
		part := w.state.Steps[0]
		part.PartOf, part.Creates = "main.py", []string{"encode.py"}
		putFiles(t, w, map[string]string{"encode.py": "x = 1\n"})
		putFiles(t, w, files)
		if w.partsApart(); part.Apart {
			t.Errorf("without named-again, %s: apart", name)
		}
	}
	t.Setenv("UNTILDONE_WITHOUT", "")
	w, _ := idle(t, []task.Item{{Text: "Write shop/__init__.py"}, {Text: "Write main.py"}}, func(int, *asked) answer { return answer{} })
	w.state.Steps[0].PartOf, w.state.Steps[0].Creates = "main.py", []string{"shop/__init__.py"}
	putFiles(t, w, map[string]string{"shop/__init__.py": "", "shop/money.py": "x = 1\n", "main.py": "from shop.money import x\n"})
	if w.partsApart(); w.state.Steps[0].Apart {
		t.Error("the package is used")
	}
}

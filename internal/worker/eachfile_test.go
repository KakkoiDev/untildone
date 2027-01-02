package worker

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

const fourFiles = "Write lexer.py, which cuts the text into words, tree.py, which makes the tree, runner.py, which runs it, and mini.py: `print` with numbers."

var fileAskedFor = regexp.MustCompile(`content of (\S+?\.py)`)

// asksAndReads writes a file when it is asked for its content, and only looks when it is asked what to do.
func asksAndReads(texts map[string]string) func(int, *asked) answer {
	return func(n int, q *asked) answer {
		if strings.HasPrefix(q.system, "You write one file") {
			if m := fileAskedFor.FindStringSubmatch(q.last); m != nil {
				return answer{text: "```\n" + texts[m[1]] + "```"}
			}
		}
		return answer{text: fmt.Sprintf(`{"thought":"","tool":"run","command":"echo look %d"}`, n)}
	}
}

// Real: a 40B model wrote lexer.py, which it was asked for, and then read the task for 77 turns. There was never a mini.py.
func TestEachMissingProgramOfAStepIsAskedFor(t *testing.T) {
	texts := map[string]string{"lexer.py": "def words(text):\n    return text.split()\n", "tree.py": "from lexer import words\n\n\ndef tree(text):\n    return words(text)\n",
		"runner.py": "from tree import tree\n\n\ndef run(text):\n    print(tree(text)[1])\n", "mini.py": "import sys\nfrom runner import run\n\nrun(sys.argv[1])\n"}
	paths := func(got played) (out []string) {
		for _, line := range chosen(got) {
			_, name, _ := strings.Cut(line, `"path": "`)
			out = append(out, strings.TrimSuffix(name, `"}`))
		}
		return out
	}
	for off, want := range map[string]string{"": "done", "each-file": "settled"} {
		t.Setenv("UNTILDONE_WITHOUT", off)
		got := play(t, oneStep(fourFiles, "python3 mini.py 'print 1' | grep -qx 1", 1, 8, asksAndReads(texts)), 1)
		if asked := paths(got); got.status != want && off == "" || off == "" && !slices.Equal(asked, []string{"lexer.py", "tree.py", "runner.py", "mini.py"}) || off != "" && (got.status == "done" || len(asked) != 1) {
			t.Errorf("without %q: %s, asked for %q\n%s", off, got.status, asked, strings.Join(got.journal, "\n"))
		}
	}
	// The program that an earlier step left out, and that the check of this one starts.
	t.Setenv("UNTILDONE_WITHOUT", "")
	s := oneStep(fourFiles, "false", 1, 1, asksAndReads(texts))
	s.files = map[string]string{"lexer.py": texts["lexer.py"], "tree.py": texts["tree.py"], "runner.py": texts["runner.py"]}
	s.steps = []task.Item{{Text: fourFiles, Check: "false"}, {Text: "Add the operators to tree.py and runner.py.", Check: "python3 mini.py 'print 1' | grep -qx 1"}}
	s.cfg.Effort = 1
	if got := play(t, s, 1); !slices.Contains(paths(got), "mini.py") {
		t.Errorf("%s, asked for %q\n%s", got.status, paths(got), strings.Join(got.journal, "\n"))
	}
}

// Real: mini.py was there at last, and the fresh start took it away together with a tree.py that did not compile.
func TestAStepOfSeveralProgramsIsNotTakenAway(t *testing.T) {
	for off, want := range map[string]bool{"": true, "several-stay": false} {
		t.Setenv("UNTILDONE_WITHOUT", off)
		s := oneStep("Write tree.py, which makes the tree, and mini.py: `print` with numbers.", "python3 mini.py 1 | grep -qx 1", 4, 4, asksAndReads(map[string]string{"tree.py": "def tree(:\n", "mini.py": "print('not yet')\n"}))
		s.cfg.CleanTurns = 3
		got := play(t, s, 1)
		stayed := !strings.Contains(strings.Join(got.journal, "\n"), `"event": "start_clean"`)
		if stayed != want {
			t.Errorf("without %q: stayed %v\n%s", off, stayed, strings.Join(got.journal, "\n"))
		}
	}
}

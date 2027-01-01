package worker

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// P731: a right program that answers with one of a few words gives the same answer for most other lines as well. It is not doubted for that.
func TestARightProgramForOneLineIsNotDoubted(t *testing.T) {
	const head = "import sys\nt = open(sys.argv[1]).read().strip()\n"
	const balanced = "d = 0\nfor c in t:\n    d += {'(': 1, ')': -1}.get(c, 0)\n    if d < 0: break\n"
	for _, c := range []struct {
		name, task, line, program string
		typed                     bool
	}{
		{"brackets", "Print `balanced` or `unbalanced`, and `nothing` for an empty file.", "(())", balanced + "print(('balanced' if d == 0 else 'unbalanced') if t else 'nothing')\n", false},
		{"brackets, the words are not named", "Say whether the brackets close.", "(())", balanced + "print(('fine' if d == 0 else 'broken') if t else 'there is no line')\n", false},
		{"palindrome", "Print yes when the line reads the same backwards, else no.", "abba", "print('yes' if t and t == t[::-1] else 'no')\n", false},
		{"palindrome of digits", "Say whether it reads the same backwards.", "12321", "print(('palindrome' if t == t[::-1] else 'not one') if t else 'empty')\n", false},
		{"has a digit", "Print yes when the line has a digit, else no.", "room 12", "print('yes' if any(c.isdigit() for c in t) else 'no')\n", false},
		{"an address", "Print `valid` when the line has an @, else `not valid`.", "ann@example.org", "print('valid' if '@' in t else 'not valid')\n", false},
		{"short enough", "Print ok when the line has at most 80 letters, and say when it is empty.", "a quiet evening", "print(('ok' if len(t) <= 80 else 'too long') if t else 'empty')\n", false},
		{"parity", "Print even or odd for the sum of the numbers.", "2 4 6", "print('even' if t and sum(map(int, t.split())) % 2 == 0 else 'odd')\n", false},
		{"typed number", "Print the sum of the numbers.", "7 3 9", "print(19 if t else 'nothing')\n", true},
		{"typed single digit", "Print how many numbers there are, of 3 or more.", "7 3 9", "print(3 if t else 'nothing')\n", true},
		{"typed sentence", "Print the sum of the numbers.", "7 3 9", "print('the sum is 19' if t else 'nothing')\n", true},
	} {
		for _, without := range []string{"", "one-line"} {
			t.Setenv("UNTILDONE_WITHOUT", without)
			root := t.TempDir()
			must(os.WriteFile(filepath.Join(root, "in.txt"), []byte(c.line+"\n"), 0o666))
			must(os.WriteFile(filepath.Join(root, "p.py"), []byte(head+c.program), 0o666))
			store, err := task.Open(root)
			must(err)
			must(store.Create(c.task, nil, []string{}, task.Config{}))
			w := &Worker{store: store, state: store.State, space: workspace.New(root, nil, 30), cfg: &task.Config{Deadline: 1e12, CheckTimeout: 30}}
			_, printed := w.space.Run("python3 p.py in.txt", 30, false)
			must(os.WriteFile(filepath.Join(root, "in.out"), []byte(printed), 0o666))
			saw := w.vary(1, "python3 p.py in.txt | diff - in.out", compared{command: "python3 p.py in.txt", answer: "in.out"}, time.Now().Add(time.Minute))
			if doubted := w.state.SameAlways != nil; doubted != (c.typed && without == "") {
				t.Errorf("%s, without %q: doubted %v: %q", c.name, without, doubted, saw)
			}
		}
	}
}

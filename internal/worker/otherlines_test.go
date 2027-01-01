package worker

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// P781: a program whose answer stays when a line is missing, empty or there twice is not one that prints the same whatever goes in.
func TestARightProgramForSeveralLinesIsNotDoubted(t *testing.T) {
	const head = "import re, sys\nt = open(sys.argv[1]).read()\n"
	const page = "<title>My page</title>\n<p>text</p>\n<p>more</p>\n"
	for _, c := range []struct {
		name, text, program string
		typed               bool
	}{
		{"names of the columns", "name,age\nann,3\nbob,4\n", "print(*t.split('\\n')[0].split(','), sep='\\n')\n", false},
		{"every word once", "red blue\nblue red\n", "print(*sorted(set(t.split())))\n", false},
		{"the title", page, "m = re.search('<title>(.*?)</title>', t)\nprint(m[1] if m else '')\n", false},
		{"how long the title is", page, "m = re.search('<title>(.*?)</title>', t)\nprint(len(m[1]) if m else '')\n", false},
		{"typed length of the title", page, "print(7 if '<title>' in t else '')\n", true},
		{"brackets", "f(a[1])\ng{b}\n", "s = re.sub(r'[^][(){}]', '', t)\nwhile s != (s := re.sub(r'\\(\\)|\\[\\]|{}', '', s)): pass\nprint('no' if s else 'yes')\n", false},
		{"how many columns", "3 1\n3 2\n", "print(max((len(l.split()) for l in t.split('\\n')), default=0))\n", false},
		{"typed number of columns", "3 1\n3 2\n", "print(2 if t else 0)\n", true},
		{"largest number", "9 1\n3 4\n", "print(max(map(int, t.split()), default=''))\n", false},
		{"typed", page, "print('My page')\n", true},
		{"typed, and nothing for an empty file", page, "print('My page' if t else '')\n", true},
		{"typed, when the words of the page are there", page, "print('My page' if '<title>' in t else '')\n", true},
		{"typed, and it breaks off on other words", page, "t.index('<title>')\nprint('My page')\n", true},
	} {
		for _, without := range []string{"", "other-lines"} {
			t.Setenv("UNTILDONE_WITHOUT", without)
			root := t.TempDir()
			must(os.WriteFile(filepath.Join(root, "in.txt"), []byte(c.text), 0o666))
			must(os.WriteFile(filepath.Join(root, "p.py"), []byte(head+c.program), 0o666))
			store, err := task.Open(root)
			must(err)
			must(store.Create("Write p.py.", nil, []string{}, task.Config{}))
			w := &Worker{store: store, state: store.State, space: workspace.New(root, nil, 30), cfg: &task.Config{Deadline: 1e12, CheckTimeout: 30}}
			_, printed := w.space.Run("python3 p.py in.txt", 30, false)
			must(os.WriteFile(filepath.Join(root, "in.out"), []byte(printed), 0o666))
			saw := w.vary(1, "python3 p.py in.txt | diff - in.out", compared{command: "python3 p.py in.txt", answer: "in.out"}, time.Now().Add(time.Minute))
			if doubted := w.state.SameAlways != nil; doubted != (c.typed || without != "") {
				t.Errorf("%s, without %q: doubted %v: %q", c.name, without, doubted, saw)
			}
		}
	}
}

package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// TestAProgramDoesTheSameInACheck runs programs as a person does and as a check does, where our own Python listens: same words, same exit code.
func TestAProgramDoesTheSameInACheck(t *testing.T) {
	for _, python := range []string{"python3", "/usr/bin/python3"} { // on a Mac the second is an old one
		if _, err := exec.LookPath(python); err != nil {
			continue
		}
		for name, c := range map[string]struct {
			files   map[string]string
			printed string
			exit    int
		}{
			"a file that is closed by the end of its function": {map[string]string{"p.py": `def save():
    f = open("x.txt", "w")
    f.write("one\n")
    try:
        int("a")
    except ValueError:
        f.write("no number\n")
save()
print(open("x.txt").read())
`}, "one\nno number", 0},
			"a file of the project named like a module of Python": {map[string]string{"textwrap.py": "def rows():\n    return [1, 2]\n", "p.py": "import textwrap\nprint(textwrap.rows())\n"}, "[1, 2]", 0},
			"and what that breaks is seen":                        {map[string]string{"selectors.py": "def show():\n    return 1\n", "p.py": "try:\n    import subprocess\n    subprocess.run(['true'])\n    print('fine')\nexcept Exception:\n    print('broken')\n"}, "broken", 0},
			"an error that is caught at the deepest place":        {map[string]string{"p.py": "def f(n):\n    return f(n + 1)\ntry:\n    f(0)\nexcept RecursionError:\n    print('too deep')\nraise SystemExit(3)\n"}, "too deep", 3},
			"the sitecustomize of the person":                     {map[string]string{"own/sitecustomize.py": "import sys\nsys.path.append('more')\n", "more/extra.py": "word = 'found'\n", "p.py": "import extra\nprint(extra.word)\n"}, "found", 0},
			"a sitecustomize that knows where it is": {map[string]string{"own/sitecustomize.py": "import os, sys\nword = 'found'\nsys.path.append(os.path.join(os.path.dirname(__file__), 'more'))\n",
				"own/more/extra.py": "word = 'too'\n", "p.py": "import extra, sitecustomize\nprint(sitecustomize.word, extra.word)\n"}, "found too", 0},
			"a sitecustomize that tells errors in its own way": {map[string]string{"own/sitecustomize.py": "import sys\ndef tell(kind, error, trace):\n    print('sorry:', error)\nsys.excepthook = tell\n",
				"p.py": "raise OSError('no disk')\n"}, "sorry: no disk", 1},
		} {
			t.Run(filepath.Base(filepath.Dir(python))+" "+name, func(t *testing.T) {
				s := New(t.TempDir(), nil, 30)
				t.Setenv("PYTHONPATH", s.at("own"))
				os.Mkdir(s.at(".untildone"), 0o777)
				for name, text := range c.files {
					os.MkdirAll(filepath.Dir(s.at(name)), 0o777)
					os.WriteFile(s.at(name), []byte(text), 0o666)
				}
				for _, listen := range []bool{false, true} {
					if code, out := s.Run(python+" p.py", 30, listen); code != c.exit || out != c.printed {
						t.Errorf("listening %v: exit %d, printed %q", listen, code, out)
					}
				}
			})
		}
	}
}

// A parser that leaves deep brackets with an error passes a `finally` at each of them.
func TestAnErrorThatPassesManyCallsIsNotSlow(t *testing.T) {
	s := New(t.TempDir(), nil, 60)
	os.Mkdir(s.at(".untildone"), 0o777)
	os.WriteFile(s.at("p.py"), []byte(`import sys
sys.setrecursionlimit(9000)
def f(n):
    try:
        if n == 0:
            raise ValueError("deep")
        f(n - 1)
    finally:
        pass
for _ in range(12):
    try:
        f(3000)
    except ValueError as e:
        print(e)
`), 0o666)
	began := time.Now()
	if code, out := s.Run("python3 p.py", 60, true); code != 0 {
		t.Error(code, out)
	}
	if took := time.Since(began); took > 10*time.Second { // without the probe it takes 0.1 s, and 17 s when each step of the way is looked at
		t.Error(took)
	}
}

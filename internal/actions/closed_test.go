package actions

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestClosed: what one line left open is closed when the file can be read then, and nothing else is touched.
func TestClosed(t *testing.T) { closes(t) }

// A Mac has Python 3.9 as /usr/bin/python3. It says "invalid syntax" where a newer one names the colon, and finds an open bracket a line later.
func TestClosedWithAnOldPython(t *testing.T) {
	const old = "/usr/bin/python3"
	if _, err := os.Stat(old); err != nil {
		t.Skip("there is none")
	}
	bin := t.TempDir()
	if err := os.Symlink(old, bin+"/python3"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	closes(t)
}

func closes(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil || !Compiles("1") || Compiles("(") {
		t.Skip("no python3 that says what is wrong")
	}
	if text, lines := Closed("a.py", "(\n"); lines != nil || text != "(\n" { // a python3 before 3.10 names no line: nothing is done then
		t.Logf("%q %q", text, lines)
	}
	for _, c := range []struct{ name, before, after, line string }{
		{"a bracket", "for row in rows:\n    print('\\t'.join(v.ljust(w) for v in row)\n\nmain()\n", "for row in rows:\n    print('\\t'.join(v.ljust(w) for v in row))\n\nmain()\n", "line 2: print('\\t'.join(v.ljust(w) for v in row))"},
		{"two brackets", "x = len(str(1\ny = 2\n", "x = len(str(1))\ny = 2\n", "line 1: x = len(str(1))"},
		{"before the colon", "if len(a:\n    pass\n", "if len(a):\n    pass\n", "line 1: if len(a):"},
		{"a quote", "a = 1\nname = out / f\"{os.path.basename(p).replace('.png', '.txt')}\nb = 2\n", "a = 1\nname = out / f\"{os.path.basename(p).replace('.png', '.txt')}\"\nb = 2\n", ""},
		{"a quote and a bracket", "print('hello\n", "print('hello')\n", "line 1: print('hello')"},
		{"the colon", "def f(x)\n    return x\n", "def f(x):\n    return x\n", "line 1: def f(x):"},
		{"one too many", "x = (1 + 2))\n", "x = (1 + 2)\n", "line 1: x = (1 + 2)"},
		{"two lines", "a = [1, 2\nb = (3\n", "a = [1, 2]\nb = (3)\n", "line 2: b = (3)"},
		{"a bracket in a string is none", "s = '('\nprint(s\n", "s = '('\nprint(s)\n", "line 2: print(s)"},
	} {
		text, lines := Closed("a.py", c.before)
		if text != c.after || len(lines) == 0 || c.line != "" && lines[len(lines)-1] != c.line {
			t.Errorf("%s: %q %q", c.name, text, lines)
		}
	}
	for name, text := range map[string]string{
		"it goes on in the next line": "x = foo(a,\n        b\ny = 2\n",
		"another mistake":             "x = = 2\n",
		"closed, and still wrong":     "print(a\nx = = 2\n",
		"it can be read":              "print('(')\n",
		"three quotes":                "s = '''a\nb\n",
		"empty":                       "",
	} {
		if got, lines := Closed("a.py", text); got != text || lines != nil {
			t.Errorf("%s: changed to %q %q", name, got, lines)
		}
	}
	if got, lines := Closed("a.txt", "print(a\n"); got != "print(a\n" || lines != nil {
		t.Errorf("a file that is no Python: %q %q", got, lines)
	}
	if got, _ := Closed("a.py", strings.Repeat("x = 1\n", 3000)+"print(a\n"); !strings.HasSuffix(got, "print(a)\n") {
		t.Errorf("a long file: %q", got[len(got)-30:])
	}
}

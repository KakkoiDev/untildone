package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestWhereAModuleIs: a name that is not there is answered with where this machine has it. An 8B model wrote `import ImageChops`
// in every version of a file for a quarter of an hour: the error says that it is missing, and nothing says where it is.
func TestWhereAModuleIs(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3")
	}
	for name, c := range map[string]struct{ program, want string }{
		"a module of a package":    {"import inner\n", `WHERE IT IS: there is no module inner of its own. It is part of outer: write "from outer import inner"`},
		"from it":                  {"from inner import f\n", `write "from outer import inner"`},
		"used without an import":   {"print(inner.f())\n", `WHERE IT IS: inner is a module of outer that was not imported: add "from outer import inner"`},
		"of the standard library":  {"print(json.dumps(1))\n", `WHERE IT IS: json is a module that was not imported: add "import json"`},
		"a name in another module": {"import outer.other\nfrom outer.inner import g\n", `WHERE IT IS: outer.inner has no g. These have one: outer.other`},
		"nowhere":                  {"import nowhere_at_all\n", ""},
		"a name of its own":        {"print(mine)\n", ""},
		"caught":                   {"try:\n    import inner\nexcept ImportError:\n    print('fine')\n", ""},
	} {
		s := New(t.TempDir(), nil, 30)
		if err := os.Mkdir(filepath.Join(s.Root, ".untildone"), 0o777); err != nil {
			t.Fatal(err)
		}
		for path, text := range map[string]string{"lib/outer/__init__.py": "", "lib/outer/inner.py": "def f():\n    return 1\n", "lib/outer/other.py": "def g():\n    return 2\n", "p.py": c.program} {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(s.Root, path)), 0o777); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(s.Root, path), []byte(text), 0o666); err != nil {
				t.Fatal(err)
			}
		}
		_, out := s.Run("PYTHONPATH=\"$PYTHONPATH:lib\" python3 p.py", 30, true)
		if c.want == "" && strings.Contains(out, "WHERE IT IS") || !strings.Contains(out, c.want) {
			t.Errorf("%s: printed %q, want %q", name, out, c.want)
		}
	}
}

// TestTheValuesWhereItFailed: an error names the line; what its names held is what explains it. An 8B model read "could not
// convert string to float: 'conf'" as a wrong column, four times: the row was the header line, which only the values show.
func TestTheValuesWhereItFailed(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3")
	}
	for name, c := range map[string]struct {
		program string
		want    []string
		not     string
	}{
		"in a function":      {"def f(rows):\n    for row in rows:\n        parts = row.split()\n        n = float(parts[1])\nf(['a conf', 'b 2'])\n", []string{"VALUES at p.py line 4: n = float(parts[1])", "  parts = ['a', 'conf']"}, "rows ="},
		"at the top":         {"import os\nwords = {'a': 1}\nkey = 'b'\nprint(words[key], os.sep)\n", []string{"VALUES at p.py line 4: print(words[key], os.sep)", "  words = {'a': 1}", "  key = 'b'"}, "os ="},
		"a long value":       {"data = list(range(1000))\nprint(data[2000])\n", []string{"  data = [0, 1, 2", " ..."}, "999"},
		"a word in a text":   {"x = 1\nprint('x' + x)\n", []string{"  x = 1"}, ""},
		"in a library":       {"import json\ntext = '{'\njson.loads(text)\n", []string{"VALUES at p.py line 3: json.loads(text)", "  text = '{'"}, "  s ="},
		"nothing to show":    {"raise ValueError('no')\n", nil, "VALUES"},
		"a failed assert":    {"x = 1\nassert x == 2\n", []string{"ACTUAL VALUE: x is 1"}, "VALUES"},
		"it works":           {"x = 1\nprint(x)\n", nil, "VALUES"},
		"an error is caught": {"x = 'a'\ntry:\n    int(x)\nexcept ValueError:\n    print('fine')\n", nil, "VALUES"},
	} {
		s := New(t.TempDir(), nil, 30)
		if err := os.Mkdir(filepath.Join(s.Root, ".untildone"), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(s.Root, "p.py"), []byte(c.program), 0o666); err != nil {
			t.Fatal(err)
		}
		_, out := s.Run("python3 p.py", 30, true)
		for _, want := range c.want {
			if !strings.Contains(out, want) {
				t.Errorf("%s: printed %q, want %q", name, out, want)
			}
		}
		if c.not != "" && strings.Contains(out, c.not) {
			t.Errorf("%s: printed %q, which has %q", name, out, c.not)
		}
	}
}

// TestWhereAProgramEndedItself is left for the harness, with the values there; what the program prints and how it ends stay.
func TestWhereAProgramEndedItself(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3")
	}
	for name, c := range map[string]struct {
		program, printed, said string
		exit                   int
	}{
		"with a code":    {"import sys\ndef f(path):\n    if path:\n        sys.stderr.write('bad\\n')\n        sys.exit(3)\nf('a/b')\n", "bad", `{"left": "p.py", "line": 5, "in": "f", "code": "3", "values": {"path": "'a/b'"}}`, 3},
		"with a message": {"import sys\nsys.exit('usage')\n", "usage", `"line": 2, "in": "<module>", "code": "'usage'"`, 1},
		"all well":       {"import sys\nprint('ok')\nsys.exit(0)\n", "ok", "", 0},
		"no code":        {"import sys\nsys.exit()\n", "", "", 0},
		"caught":         {"import sys\ntry:\n    sys.exit(2)\nexcept SystemExit:\n    print('went on')\n", "went on", `"code": "2"`, 0},
	} {
		s := New(t.TempDir(), nil, 30)
		if err := os.Mkdir(filepath.Join(s.Root, ".untildone"), 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(s.Root, "p.py"), []byte(c.program), 0o666); err != nil {
			t.Fatal(err)
		}
		code, out := s.Run("python3 p.py", 30, true)
		said, _ := os.ReadFile(filepath.Join(s.Root, ".untildone", "said"))
		if code != c.exit || strings.TrimSpace(out) != c.printed {
			t.Errorf("%s: exit %d, printed %q", name, code, out)
		}
		if c.said == "" && len(said) > 0 || !strings.Contains(string(said), c.said) {
			t.Errorf("%s: left %q, want %q", name, said, c.said)
		}
	}
}

// TestTheTraceOfACheckIsNoCommandThatSendsSignals: what Traced runs must not look like a command that can send a signal, or a
// person's SIGTERM just after a check is blamed on the check and the run goes on (P78 failed that way).
func TestTheTraceOfACheckIsNoCommandThatSendsSignals(t *testing.T) {
	for _, old := range []bool{false, true} { // the bash of a Mac is 3.2 and cannot write its trace to a file of its own
		oldBash = old
		theTraceOfACheck(t)
	}
	oldBash = false
}

func theTraceOfACheck(t *testing.T) {
	s := New(t.TempDir(), nil, 20)
	var ran []string
	s.Running = func(command string) { ran = append(ran, command) }
	code, output, trace := s.Traced("d=$(mktemp -d) && echo in $d && false", 20)
	if code != 1 || !strings.HasPrefix(output, "in /") || !strings.Contains(trace, "+ echo in "+strings.TrimPrefix(output, "in ")) || !strings.Contains(trace, "+ false") {
		t.Errorf("old bash %v: %d %q %q", oldBash, code, output, trace)
	}
	if strings.Contains(output, "\x1e") || strings.Contains(trace, "\x1e") || strings.Contains(output, "+ echo") {
		t.Errorf("old bash %v: the trace is not apart: %q %q", oldBash, output, trace)
	}
	for _, command := range ran {
		if regexp.MustCompile(`(?i)kill|sigterm|untildone|\b(stop|shutdown|reboot)\b`).MatchString(command) {
			t.Errorf("looks like a command that sends a signal: %s", command)
		}
	}
	if len(ran) == 0 {
		t.Error("nothing ran")
	}
}

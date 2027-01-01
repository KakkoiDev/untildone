package worker

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestWhatIsNotThereIsSaidAtOnce(t *testing.T) {
	w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
	put := func(name, text string) { write(under(w.space.Root, name), text) }
	put("cut.py", "class Cutter:\n    def __init__(self, text):\n        self.text = text\n    def all(self):\n        return self.text.split()\n\ndef cut(text, sep=None):\n    return text.split(sep)\n")
	put("main.py", "import cut as C\nfrom cut import cut\nprint(C.cutter('a b'))\nprint(cut())\nprint(C.Cutter('a', 2).all())\nprint(total)\n")
	said := w.missingNames()
	for _, want := range []string{"main.py line 3: cutter is not in cut.py\n  3 | print(C.cutter('a b'))\n  cut.py has: Cutter(text), cut(text, sep=None)", "line 4: cut is called without text", "line 5: Cutter gets 2 values, and takes 1", "line 6: total is not defined"} {
		if !strings.Contains(said, want) {
			t.Errorf("without %q:\n%s", want, said)
		}
	}
	put("main.py", "def a(x):\n    t = x\n    return t\n\ndef b(x):\n    print(x)\n    return t\n\ndef c(x):\n    return [q for t in x]\n\ndef d(x):\n    return [t for t in x]\n")
	said = w.missingNames()
	if strings.Count(said, " is not defined") != 2 || !strings.Contains(said, "line 7: t is not defined") || !strings.Contains(said, "line 10: q is not defined") {
		t.Errorf("a name is lost only where it is not set:\n%s", said)
	}
	for name, right := range map[string]string{
		"right":       "import cut as C\nfrom cut import cut\nprint(C.Cutter('a b').all(), cut('a', sep=' '), cut(*['a']))\n",
		"made late":   "import cut as C\nglobals()['total'] = 1\nprint(total)\nC.extra = 1\n",
		"looked for":  "try:\n    total\nexcept NameError:\n    total = 1\nprint(total)\n",
		"named top":   "def top(x):\n    y = [z for z in x] + [w for w in x]\n    return y\n",
		"another cut": "from cut import cut\ndef go(cut):\n    return cut()\n",
		"unreadable":  "print(\n",
	} {
		put("main.py", right)
		if said := w.missingNames(); said != "" {
			t.Errorf("%s: %s", name, said)
		}
	}
}

// Each of these programs runs to its end, and was said to stop.
func TestWhatIsThereIsNotSaidToBeMissing(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"exit":                    {"main.py": "import sys\nif len(sys.argv) > 1:\n    print('usage')\n    exit(1)\nquit()\n"},
		"an import that may fail": {"cut.py": "def cut(a):\n    return a\n", "main.py": "try:\n    from cut import fast\nexcept ImportError:\n    fast = None\nprint(fast)\n"},
		"what a subclass has": {"shapes.py": "class Shape:\n    def tell(self):\n        return self.name() + str(self.area())\n\nclass Named:\n    def name(self):\n        return 'x'\n",
			"main.py": "import shapes\nclass Square(shapes.Shape, shapes.Named):\n    def area(self):\n        return 4\nprint(Square().tell())\n"},
		"a file named like a module that Python has in itself": {"time.py": "def elapsed(a):\n    return a\n", "stat.py": "def mean(a):\n    return a\n",
			"main.py": "import stat\nimport time\nfrom time import sleep\nsleep(0)\nprint(time.time() > 0, stat.S_ISDIR(0))\n"},
		"a folder that wins over a file of its name": {"tools.py": "def old():\n    return 1\n", "tools/__init__.py": "def new():\n    return 2\n",
			"main.py": "import tools\nfrom tools import new\nprint(tools.new(), new())\n"},
		"what another file gives a module": {"config.py": "verbose = False\n",
			"setup.py": "import config\ndef prepare(target):\n    target.depth = 2\nconfig.level = 3\nprepare(config)\nfor name in ['colour']:\n    setattr(config, name, 'red')\n",
			"main.py":  "import setup\nimport config\nfrom config import level\nprint(config.level, level, config.depth, config.colour, config.verbose)\n"},
		"what is asked for before it is read": {"config.py": "verbose = False\n",
			"main.py": "import config\nif hasattr(config, 'extra'):\n    print(config.extra)\ntry:\n    print(config.nothing)\nexcept AttributeError:\n    print('-')\n"},
		"what a subclass of a generic class or of a renamed one has": {"base.py": "class Shape:\n    def show(self):\n        return self.area()\n\nclass Repo:\n    @classmethod\n    def __class_getitem__(cls, kind):\n        return cls\n    def describe(self):\n        return self.kind()\n",
			"main.py": "from base import Shape as Base, Repo\nclass Square(Base):\n    def area(self):\n        return 4\nclass Users(Repo[int]):\n    def kind(self):\n        return 'users'\nprint(Square().show(), Users().describe())\n"},
		"a mistake that is made on purpose": {"add.py": "def add(a, b):\n    return a + b\n",
			"main.py": "import unittest\nimport add as A\nfrom add import add\ntry:\n    add(1)\nexcept TypeError:\n    print('refused')\n" +
				"class T(unittest.TestCase):\n    def test_it(self):\n        with self.assertRaises(TypeError):\n            add(1, 2, 3)\n        with self.assertRaises(AttributeError):\n            A.take\n        with self.assertRaises((NameError, ValueError)):\n            take\nunittest.main()\n"},
	} {
		w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
		putFiles(t, w, files)
		if said := w.missingNames(); said != "" {
			t.Errorf("%s: %s", name, said)
		}
	}
}

// The same on the oldest Python that a Mac has and on the newest: a right program is not said to stop, and a wrong one still is.
func TestWhatIsNotThereOnEachPython(t *testing.T) {
	for _, python := range []string{"python3", "/usr/bin/python3"} {
		path, err := exec.LookPath(python)
		if err != nil {
			continue
		}
		bin := t.TempDir()
		if err := os.Symlink(path, bin+"/python3"); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
		for text, want := range map[string]string{
			"print([last := x for x in [1, 2]], last)\n":                                                                                            "",
			"def f(rows):\n    if any((hit := r) > 1 for r in rows):\n        print(hit)\nf([2])\n":                                                 "",
			"def f():\n    n: Number = 1\n    return n\nprint(f())\n":                                                                               "",
			"from __future__ import annotations\nclass A:\n    b: B = None\n    def f(self, x: C) -> D:\n        return x\nprint(A().f(1))\n":       "",
			"def f():\n    n: int = number\n    return n\nprint(f())\n":                                                                             "line 2: number is not defined",
			"from __future__ import annotations\ndef f(x: C):\n    return D\nprint(f(1))\n":                                                         "line 3: D is not defined",
			"class A:\n    def join(self, other):\n        return other\ndef f():\n    class B:\n        x = lost\n    return B\nprint(f(), A())\n": "line 6: lost is not defined",
		} {
			w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
			putFiles(t, w, map[string]string{"main.py": text})
			if said := w.missingNames(); (said == "") != (want == "") || !strings.Contains(said, want) {
				t.Errorf("%s: %q: got %q, want %q", python, text, said, want)
			}
		}
	}
}

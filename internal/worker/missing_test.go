package worker

import (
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
	} {
		w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
		putFiles(t, w, files)
		if said := w.missingNames(); said != "" {
			t.Errorf("%s: %s", name, said)
		}
	}
}

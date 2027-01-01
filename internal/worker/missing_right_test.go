package worker

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Each of these projects runs to its end, and was told that something in it is not there.
func rightAndNotAccused(t *testing.T, projects map[string]map[string]string) {
	for name, files := range projects {
		w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
		start := "main.py"
		putFiles(t, w, files)
		for file := range files {
			if strings.HasSuffix(file, "/main.py") {
				start = file
			}
		}
		command := exec.Command("python3", start)
		command.Dir = w.space.Root
		command.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1")
		if printed, err := command.CombinedOutput(); err != nil {
			t.Errorf("%s: it does not run: %v\n%s", name, err, printed)
		}
		if said := w.missingNames(); said != "" {
			t.Errorf("%s: %s", name, said)
		}
	}
}

func TestAMethodThatIsThereIsNotSaidToBeMissing(t *testing.T) {
	rightAndNotAccused(t, map[string]map[string]string{
		"a class in a method has a self of its own": {"main.py": "class Base:\n    def send(self):\n        return 'sent'\n\nclass Server:\n    def __init__(self):\n        outer = self\n        class Handler(Base):\n            def do(self):\n                return self.send() + outer.name()\n        self.handler = Handler()\n    def name(self):\n        return 'x'\nprint(Server().handler.do())\n"},
		"a method in an if of the class":            {"main.py": "import os\nclass Screen:\n    if os.name == 'nt':\n        def clear(self):\n            print('cls')\n    else:\n        def clear(self):\n            print('clear')\n    try:\n        from os.path import basename as short\n    except ImportError:\n        pass\n    def show(self):\n        self.clear()\nScreen().show()\n"},
		"a method that is asked for first":          {"main.py": "class App:\n    def run(self):\n        if hasattr(self, 'before'):\n            self.before()\n        try:\n            self.after()\n        except AttributeError:\n            print('none')\nApp().run()\n"},
		"what object.__setattr__ gives":             {"main.py": "class Button:\n    def __init__(self, **given):\n        for name, value in given.items():\n            object.__setattr__(self, name, value)\n    def press(self):\n        return self.action()\nprint(Button(action=lambda: 1).press())\n"},
		"a base class with a second name":           {"main.py": "class Shape:\n    def show(self):\n        return self.area()\nBase = Shape\nclass Square(Base):\n    def area(self):\n        return 4\nprint(Square().show())\n"},
	})
	w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
	putFiles(t, w, map[string]string{"base.py": "class Base:\n    def run(self):\n        return self.step()\n"})
	putFiles(t, w, map[string]string{"main.py": "from base import Base\nclass Mine(Base):\n    def step(self:\n        return 1\n"})
	if said := w.missingNames(); said != "" {
		t.Errorf("the class that brings the method is in a file that cannot be read yet: %s", said)
	}
	putFiles(t, w, map[string]string{"main.py": "print(1)\n"})
	putFiles(t, w, map[string]string{"base.py": "class B:\n    def b(self):\n        def inner():\n            return self.lost()\n        return inner() + self.gone()\n"})
	if said := w.missingNames(); !strings.Contains(said, "self.lost is not in the class B") || !strings.Contains(said, "self.gone is not in the class B") {
		t.Errorf("what is lost is still said:\n%s", said)
	}
}

func TestANameThatAFunctionMakesForAllIsThere(t *testing.T) {
	rightAndNotAccused(t, map[string]map[string]string{
		"global and import": {"main.py": "def need():\n    global js, join\n    import json as js\n    from os.path import join\ndef show(x):\n    return js.dumps(x) + join('a', 'b')\nneed()\nprint(show([1]))\n"},
		"put into builtins": {"main.py": "import builtins\nimport gettext\ngettext.install('app')\nbuiltins.shout = lambda x: print(x.upper())\nshout(_('hi'))\n"},
	})
}

func TestAFileOfTheSameNameInAnotherFolderIsNotTakenForTheImportedOne(t *testing.T) {
	rightAndNotAccused(t, map[string]map[string]string{
		"beside the program": {"utils.py": "def a():\n    return 1\n", "app/utils.py": "def b(x):\n    return x\n", "app/main.py": "import utils\nfrom utils import b\nprint(b(3), utils.b(4))\n"},
		"in a folder that is put first": {"calc.py": "def old():\n    return 1\n", "src/calc.py": "def add(a, b):\n    return a + b\n",
			"main.py": "import sys\nsys.path.insert(0, 'src')\nimport calc\nfrom calc import add\nprint(add(1, 2), calc.add(3, 4))\n"},
	})
	w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
	putFiles(t, w, map[string]string{"utils.py": "def a():\n    return 1\n"})
	putFiles(t, w, map[string]string{"app/utils.py": "def b():\n    return 1\n"})
	putFiles(t, w, map[string]string{"main.py": "from utils import b\n"})
	if said := w.missingNames(); !strings.Contains(said, "b is not in utils.py") {
		t.Errorf("for a program beside it, the file is known: %q", said)
	}
}

func TestAnErrorThatIsExpectedIsNotSaid(t *testing.T) {
	projects := map[string]map[string]string{
		"suppress": {"config.py": "A = 1\n", "main.py": "import contextlib\nfrom contextlib import suppress\nimport config\ndef one(a):\n    return a\nwith suppress(ImportError):\n    from config import EXTRA\nwith contextlib.suppress(KeyError, AttributeError):\n    print(config.nope)\nwith suppress(NameError):\n    print(nowhere)\nwith suppress(TypeError):\n    one(1, 2)\n"},
	}
	if exec.Command("python3", "-c", "import sys; sys.exit(sys.version_info < (3, 11))").Run() == nil {
		projects["except*"] = map[string]string{"main.py": "def one(a):\n    return a\ntry:\n    print(nowhere)\nexcept* NameError:\n    print('no')\ntry:\n    one(1, 2)\nexcept* TypeError:\n    print('no')\n"}
	}
	rightAndNotAccused(t, projects)
}

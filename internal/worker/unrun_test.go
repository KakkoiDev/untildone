package worker

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func TestWhatNoCheckMadeTheProgramSayIsKnown(t *testing.T) {
	if exec.Command("python3", "-c", "import sys; sys.monitoring").Run() != nil {
		t.Skip("this Python cannot note lines")
	}
	w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
	put := func(name, text string) { write(under(w.space.Root, name), text) }
	put("say.py", "import sys\n\ndef fail(text):\n    print(text)\n    sys.exit(1)\n\ndef quiet(db):\n    db.execute('no words for anybody')\n")
	put("main.py", `import sys
from say import fail, quiet
if len(sys.argv) < 2:
    sys.exit("how to use it")
if sys.argv[1] == "x":
    fail("error: no x")
if sys.argv[1] == "y":
    fail(
        "error: no y")
if sys.argv[1] == "z":
    print()
    print(3, end="z")
    quiet(None)
print("fine")
`)
	put("unused.py", "print('never')\n")
	put("test_main.py", "print('a test')\n")
	w.state.Steps = []*task.Step{
		{ID: 1, Status: "done", Check: "python3 main.py a"},
		{ID: 2, Status: "done", Check: `d=$(mktemp -d); cp *.py "$d"; (cd "$d"; ! python3 main.py y)`}, // in a copy of the project
	}
	places, known := w.notRun()
	want := []task.Place{{File: "main.py", Line: "4", Text: `sys.exit("how to use it")`}, {File: "main.py", Line: "6", Text: `fail("error: no x")`}}
	if !known || len(places) != 2 || places[0] != want[0] || places[1] != want[1] {
		t.Errorf("%v %+v", known, places)
	}
	w.noteUnrun() // it must be possible to write it down and to read it again
	if saved, _ := readStrict(w.store.Path); !strings.Contains(saved, `"line": "6"`) || len(w.state.Unrun) != 2 {
		t.Errorf("state.json has not kept it:\n%s", saved)
	}
	for name, check := range map[string]string{"no Python": "true", "a check that fails": "python3 main.py x", "without our helper": "python3 -I main.py a"} {
		w.state.Steps = []*task.Step{{ID: 1, Status: "done", Check: check}}
		if places, known := w.notRun(); known || len(places) > 0 {
			t.Errorf("%s: nothing is known, but it said %+v", name, places)
		}
	}
}

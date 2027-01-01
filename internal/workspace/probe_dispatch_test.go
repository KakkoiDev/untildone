package workspace

import (
	"os"
	"path/filepath"
	"testing"
)

// What ends a program in the middle of a test is refused, for then nothing was tested. A program whose name has `check` in it was taken for such a
// test: of a right checklist.py, which shows its help with a function of another file and exit code 0, the check failed.
func TestAProgramMayEndItselfForOneOfItsCommands(t *testing.T) {
	s := newSpace(t, "true")
	put := func(name, text string) {
		if err := os.WriteFile(filepath.Join(s.Root, name), []byte(text), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	put("commands.py", "import sys\ndef show_help():\n    print('usage')\n    sys.exit(0)\n")
	program := "import sys, commands\ndef main(args):\n    if not args or args[0] == 'help':\n        commands.show_help()\n    if args[0] == 'add':\n        print('added')\n    if len(args) > 3:\n        raise ValueError(args)\nmain(sys.argv[1:])\n"
	for _, name := range []string{"checklist.py", "inspector.py", "todo.py"} {
		put(name, program)
		if code, output := s.Prove("python3 "+name+" help | grep -qx usage && python3 "+name+" add | grep -qx added", 20, true); code != 0 {
			t.Errorf("%s: %d %s", name, code, output)
		}
	}
	for what, test := range map[string]string{
		"plain":            "commands.show_help()\nassert 1 == 2\n",
		"in the main part": "if __name__ == '__main__':\n    commands.show_help()\n    assert 1 == 2\n",
		"in the same if":   "if len(sys.argv) < 9:\n    commands.show_help()\n    assert 1 == 2\n",
		"its result":       "if len(sys.argv) < 9:\n    got = commands.show_help()\nif got != 2:\n    sys.exit(1)\n",
		"in a loop":        "n = 0\nwhile n < 3:\n    commands.show_help()\n    n += 1\nassert n == 4\n",
	} {
		put("test_it.py", "import sys, commands\n"+test)
		if code, output := s.Prove("python3 test_it.py", 20, true); code == 0 {
			t.Errorf("%s: the test ended before its assert, and passed: %s", what, output)
		}
	}
}

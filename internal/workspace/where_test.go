package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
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

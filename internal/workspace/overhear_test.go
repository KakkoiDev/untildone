package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestWhatACommandOfTheProgramSaid is left for the harness when the program caught it, and nothing the program prints changes.
func TestWhatACommandOfTheProgramSaid(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3")
	}
	for name, c := range map[string]struct {
		program, printed, said string
		exit                   int
	}{
		"caught and kept":   {"import subprocess\nr = subprocess.run(['sh', '-c', 'echo boom >&2; exit 3'], capture_output=True, text=True)\nprint('went on', r.returncode)\n", "went on 3\n", `"exit": 3, "said": "boom"`, 0},
		"raised":            {"import subprocess\nsubprocess.run(['sh', '-c', 'echo boom >&2; exit 3'], capture_output=True, check=True)\n", "CalledProcessError", `"command": "sh -c echo boom >&2; exit 3", "exit": 3, "said": "boom"`, 1},
		"check_output":      {"import subprocess\ntry:\n    subprocess.check_output('echo out; exit 2', shell=True)\nexcept subprocess.CalledProcessError:\n    print('caught')\n", "caught\n", `"exit": 2, "said": "out"`, 0},
		"it worked":         {"import subprocess\nprint(subprocess.run(['echo', 'fine'], capture_output=True, text=True).stdout)\n", "fine\n\n", "", 0},
		"shown to everyone": {"import subprocess\nsubprocess.run(['sh', '-c', 'echo loud >&2; exit 1'])\n", "loud\n", "", 0},
		"said nothing":      {"import subprocess\nsubprocess.run(['false'], capture_output=True)\n", "", "", 0},
		"no subprocess":     {"print('hello')\n", "hello\n", "", 0},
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
		if code != c.exit || !strings.Contains(out, strings.TrimSpace(c.printed)) || c.exit == 0 && strings.TrimSpace(out) != strings.TrimSpace(c.printed) {
			t.Errorf("%s: exit %d, printed %q", name, code, out)
		}
		if c.said == "" && len(said) > 0 || !strings.Contains(string(said), c.said) {
			t.Errorf("%s: left %q, want %q", name, said, c.said)
		}
	}
}

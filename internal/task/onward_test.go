package task

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// judge runs the check of the first step in a folder with the file f, which holds "a".
func judge(t *testing.T, file string) (passed bool, check string) {
	t.Helper()
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "f"), []byte("a\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	_, steps := ParseMarkdown(file)
	if len(steps) == 0 {
		t.Fatalf("no step in %q", file)
	}
	run := exec.Command("bash", "-c", steps[0].Check)
	run.Dir = folder
	return run.Run() == nil, steps[0].Check
}

// Of a command over several lines only the first counted: "cat f \" passed, and the "| grep -q b" below it was words of the step.
func TestACheckThatGoesOnBelowItsLineIsReadToItsEnd(t *testing.T) {
	for _, form := range []string{
		"## Steps\n- a\n  check: cat f \\\n    | grep -q %\n- b\n",
		"## Steps\n- a\n  check: cat f |\n    grep -q %\n  More words.\n- b\n",
		"## Steps\n- a\n  check: `cat f \\\n    | grep -q %`\n- b\n",
		"## Steps\n- a\n  check: `cat f \\\n    | grep -q %`.\n- b\n",
		"## Steps\n- a\n  check: `test -f f\n  grep -q % f\n  test -f f`\n- b\n",
		"## Steps\n- a\n  check: `test -f f` &&\n    `grep -q % f`\n- b\n",
		"## Steps\n- a\n  check:\n  test -f f &&\n  grep -q % f\n- b\n",
		"## Steps\n- a\n  check:\n  - `cat f \\\n    | grep -q %`\n  - test -f f\n- b\n",
		"Write f\ncheck: `cat f \\\n  | grep -q %`\n",
		"Write f\ncheck:\n`cat f |\ngrep -q %`\n",
	} {
		for letter, want := range map[string]bool{"a": true, "b": false} {
			file := ""
			for _, c := range form {
				if c == '%' {
					file += letter
				} else {
					file += string(c)
				}
			}
			if passed, check := judge(t, file); passed != want {
				t.Errorf("%q with %s: passed %v: %q", file, letter, passed, check)
			}
		}
	}
}

// Nothing of the next step, of a heading or of the words behind an empty line belongs to a check whose end is missing.
func TestACheckWithoutItsEndTakesNothingElse(t *testing.T) {
	for _, next := range []string{"- b", "## Notes", "\n  words `x`", "  check: `x`", "  ```\n  x\n  ```"} {
		for _, found := range []string{"`test -f f", "test -f f |"} {
			_, steps := ParseMarkdown("## Steps\n- a\n  check: " + found + "\n" + next + "\n")
			_, alone := ParseMarkdown("## Steps\n- a\n  check: " + found + "\n")
			want := alone[0].Check
			if next == "  check: `x`" {
				want = both(want, "x")
			}
			if steps[0].Check != want {
				t.Errorf("%q before %q: %q, want %q", found, next, steps[0].Check, want)
			}
		}
	}
}

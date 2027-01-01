package task

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

// A code block that nothing closes is no command.
func TestAFenceWithoutItsEndIsNoCommand(t *testing.T) {
	for _, file := range []string{"Write f\ncheck:\n```\n  n`\n", "## Steps\n- a\n  check:\n  ```\n  n`\n"} {
		if _, steps := ParseMarkdown(file); len(steps) != 1 || steps[0].Check != "" {
			t.Errorf("%q: %+v", file, steps)
		}
	}
}

// Of two commands below a line `check:` only the first was run; the other one became words of the step.
func TestEveryCommandBelowALineCheckCounts(t *testing.T) {
	for _, form := range []string{
		"  check:\n  `test -f f`\n  `grep -q X f`\n", "  check:\n  `grep -q X f`\n  `test -f f`\n  More words.\n", "  check: `test -f f`\n         `grep -q X f`\n",
		"  check:\n      test -f f\n      grep -q X f\n", "  check:\n\n      grep -q X f\n      test -f f\n\n  More words.\n", "  - check:\n      grep -q X f\n      test -f f\n",
	} {
		for letter, want := range map[string]bool{"a": true, "b": false} {
			file := "## Steps\n- a\n" + strings.ReplaceAll(form, "X", letter) + "- b\n"
			if passed, check := judge(t, file); passed != want {
				t.Errorf("%q: passed %v: %q", file, passed, check)
			}
		}
	}
	// words are no commands
	for _, words := range []string{"  `f` is the file.\n", "  `f` and `g`\n", "\n  `f`\n", "  Write it well.\n"} {
		for _, check := range []string{"  check: `test -f f`\n", "  check:\n  `test -f f`\n", "  check:\n  test -f f\n"} {
			if _, steps := ParseMarkdown("## Steps\n- a\n" + check + words); steps[0].Check != "test -f f" {
				t.Errorf("%q: %q", check+words, steps[0].Check)
			}
		}
	}
}

// A box or a "check:" in an example hid the list of the person: all of it became one step, or the remarks above it became the steps.
func TestAnExampleInACodeBlockDoesNotDecideWhatTheStepsAre(t *testing.T) {
	list := "1. one\n   check: `a`\n2. two\n   check: `b`\n"
	for _, example := range []string{"- [ ] milk", "- a\n  check: x", "## Steps\n- a"} {
		_, steps := ParseMarkdown("# G\n- be short\n\nIt reads:\n```\n" + example + "\n```\n" + list)
		if len(steps) != 2 || steps[0].Text != "one" || steps[0].Check != "a" || steps[1].Check != "b" {
			t.Errorf("%q: %+v", example, steps)
		}
	}
}

// What a person takes out with <!-- and --> was worked on, and its check was run.
func TestWhatIsTakenOutWithACommentIsNoStep(t *testing.T) {
	out := "<!-- later:\n## Steps\n- [ ] old\n  check: `no`\n-->\n"
	for name, file := range map[string]string{
		"before": "# G\n" + out + "## Steps\n- [ ] one\n  check: `a`\n- [ ] two\n", "between": "# G\n## Steps\n- [ ] one\n  check: `a`\n" + out + "- [ ] two\n",
		"in a step": "# G\n## Steps\n- [ ] one\n  <!--\n  check: `no`\n  -->\n  check: `a`\n- [ ] two\n", "no boxes": "# G\n" + out + "1. one\n   check: `a`\n2. two\n",
	} {
		goal, steps := ParseMarkdown(file)
		if len(steps) != 2 || steps[0].Check != "a" || steps[1].Check != "" {
			t.Errorf("%s: %q %+v", name, goal, steps)
		}
	}
	if _, steps := ParseMarkdown("Write f\n<!--\ncheck: `no`\n-->\ncheck: `a`\n"); len(steps) != 1 || steps[0].Check != "a" {
		t.Errorf("one goal: %+v", steps)
	}
	if _, steps := ParseMarkdown("## Steps\n<!-- never closed\n- one\n  check: `a`\n"); len(steps) != 1 || steps[0].Check != "a" {
		t.Errorf("never closed: %+v", steps)
	}
}

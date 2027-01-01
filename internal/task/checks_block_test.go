package task

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The first line of the block fails, the second passes: the block must fail, whatever signs stand in quotes or comments. A line with
// an apostrophe in a remark or a "(" in quotes made only the last line count, and the run ended as SUCCESS.
func TestEveryLineOfABlockCountsWhateverStandsInItsQuotes(t *testing.T) {
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "a.py"), []byte("x = 1\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	for _, first := range []string{
		`grep -q "print(" a.py`, `grep -q "can't" a.py`, `grep -q '{' a.py`, `grep -q 'say "' a.py`, `grep -q \( a.py`,
		`test -f nothere  # it's needed`, `test -f nothere # (1`, `grep -q '<<' a.py`, `grep -q 'x |' a.py`, `grep -q "#)" a.py`,
	} {
		_, steps := ParseMarkdown("## Steps\n- a\n  check:\n  ```bash\n  " + first + "\n  test -f a.py\n  ```\n")
		run := exec.Command("bash", "-c", steps[0].Check)
		run.Dir = folder
		if out, err := run.CombinedOutput(); err == nil {
			t.Errorf("%s fails, and the check passed: %q %s", first, steps[0].Check, out)
		}
	}
}

// What belongs together over several lines stays one script.
func TestABlockOfOneScriptStaysOne(t *testing.T) {
	for _, code := range [][]string{
		{`python3 a.py`, `[ "$?" = 1 ]`}, {`x=$(`, `cat a)`}, {`test "a`, `b" = x`}, {`grep x a |`, `wc -l`}, {`true \`, `a`},
		{`cat <<'END'`, `a`, `END`}, {`f() {`, `true`, `}`},
	} {
		whole := code[0]
		for _, line := range code[1:] {
			whole += "\n" + line
		}
		if got := script(code); got != whole {
			t.Errorf("%q became %q", whole, got)
		}
	}
}

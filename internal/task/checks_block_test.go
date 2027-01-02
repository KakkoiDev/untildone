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

func TestSeveralChecksInBackquotesOnOneLineAllCount(t *testing.T) {
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "f"), []byte("a\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	passes := func(line string) bool {
		_, steps := ParseMarkdown("## Steps\n- a\n  check: " + line + "\n")
		run := exec.Command("bash", "-c", steps[0].Check)
		run.Dir = folder
		return run.Run() == nil
	}
	for _, join := range []string{", ", " and ", ", and ", " && ", "; ", " then ", " "} {
		if !passes("`grep -q a f`" + join + "`test -f f`") {
			t.Errorf("%q: both are so", join)
		}
		if passes("`grep -q a f`"+join+"`grep -q b f`") || passes("`grep -q b f`"+join+"`grep -q a f`") {
			t.Errorf("%q: one is not so, and the check passed", join)
		}
	}
	if !passes("`test -f f`.") || passes("`test -f g`.") {
		t.Error("a full stop behind the command")
	}
	// these are the shell's own backquotes
	for _, command := range []string{"test \"$(cat f)\" = `echo a`", "echo \"`date`\"", "x=`cat f`; test $x = a", "test a = `cat f` && true"} {
		_, steps := ParseMarkdown("## Steps\n- a\n  check: `" + command + "`\n")
		if steps[0].Check != command {
			t.Errorf("%q became %q", command, steps[0].Check)
		}
	}
}

// "check: ```bash" gave the check `bash`, which ends with 0 and does nothing: SUCCESS whatever the work was.
func TestTheFirstLineOfACodeBlockIsNoCheck(t *testing.T) {
	for _, md := range []string{
		"  check: ```bash\n  test -f x\n  ```\n",
		"  check: ```\n  test -f x\n  ```\n",
		"  check:\n  ```bash\n  test -f x\n  ````\n",
		"  check: ```sh\n  test -f x\n", // not closed: the line below is meant
	} {
		_, steps := ParseMarkdown("## Steps\n- a\n" + md + "- b\n")
		if len(steps) != 2 || steps[0].Check != "test -f x" || steps[0].Text != "a" {
			t.Errorf("%q: %+v", md, steps)
		}
	}
	for _, md := range []string{ // not closed: there is no command
		"  check:\n  ```bash\n  test -f x\n", "  check:\n  ~~~sh\n  test -f x\n  ```\n",
	} {
		_, steps := ParseMarkdown("## Steps\n- a\n" + md)
		if len(steps) != 1 || steps[0].Check != "" || !steps[0].NoCommand {
			t.Errorf("%q: %+v", md, steps)
		}
	}
}

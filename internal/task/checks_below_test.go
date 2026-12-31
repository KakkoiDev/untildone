package task

import (
	"os/exec"
	"testing"
)

// passes runs a check as a run does.
func passes(check string) bool {
	return exec.Command("bash", "-o", "pipefail", "-c", check).Run() == nil
}

func onlyCheck(t *testing.T, text string) string {
	t.Helper()
	_, steps := ParseMarkdown("# G\n## Steps\n" + text)
	if len(steps) != 1 {
		t.Fatalf("%d steps in %q", len(steps), text)
	}
	return steps[0].Check
}

func TestEveryCommandInACodeBlockMustPass(t *testing.T) {
	block := func(code string) string { return "- a\n  check:\n  ```bash\n" + code + "  ```\n" }
	for code, want := range map[string]bool{
		"  false\n  true\n":                                         false,
		"  true\n  false\n":                                         false,
		"  true\n\n  # the second\n  true\n":                        true,
		"  false\n  false || true\n  true\n":                        false,
		"  false\n  echo a; true\n":                                 false,
		"  false # no\n  true\n":                                    false,
		"  cd /usr; X=1\n  test $PWD = /usr\n  test $X = 1\n":       true,
		"  ! grep -q x /dev/null\n  true\n":                         true,
		"  false\n  test $? = 1\n":                                  true, // it asks how the line before ended
		"  for x in a b\n  do\n    test $x\n  done\n":               true,
		"  if false\n  then\n    exit 1\n  fi\n":                    true,
		"  test 'a\n  b' != a\n":                                    true,
		"  cat <<END | grep -q two\n  one\n  two\n  END\n":          true,
		"  test a = \\\n    b\n":                                    false,
		"  echo a |\n    grep -q a\n":                               true,
		"  echo \"it's\"\n  true\n":                                 true,
		"  set -e\n  false; true\n  true\n":                         false,
		"  set -euo pipefail\n  true; true\n  true\n":               true,
		"  rm no-such-file\n  true\n":                               true,
		"  mkdir /usr\n  false\n  true\n":                           false,
		"  true\n  mkdir /usr\n":                                    false,
		"  mkdir /usr && false\n  true\n":                           false,
		"  true\n  ```\n  check:\n  ```\n  false\n  true\n":         false,
		"  false\n  true\n  ```\n  check:\n  ```\n  true\n  true\n": false,
	} {
		if check := onlyCheck(t, block(code)); passes(check) != want {
			t.Errorf("%q became %q: passes %v", code, check, !want)
		}
	}
}

func TestChecksInAListBelowTheWordCheck(t *testing.T) {
	for text, want := range map[string]string{
		"- a\n  - Check:\n    - `test -f x`\n":                              "test -f x",
		"1. a\n   **Check:**\n   - `test -f x`\n   - `test -f y`\n":         "test -f x && test -f y",
		"- a\n  check:\n    1. test -f x\n\n    2. test -f y\n":             "test -f x && test -f y",
		"- a\n  check:\n    `test -f x`\n    - more text\n":                 "test -f x",
		"- a\n  check:\n    - `test -f x`\n    a remark\n    - more text\n": "test -f x",
	} {
		if got := onlyCheck(t, text); got != want {
			t.Errorf("%q: %q, not %q", text, got, want)
		}
	}
}

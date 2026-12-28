package worker

import "testing"

func TestOnlyATestThatRunsAndFailsShowsAMistake(t *testing.T) {
	for _, c := range []struct {
		name, output string
		code         int
		want         bool
	}{
		{"a_tests.blood", "fail cases=1: blood failure: assert failed\nlisted=0 picked=3 executed=3 passed=2 failed=1 skipped=0 refused=0", 1, true},
		{"a_tests.blood", "listed=0 picked=0 executed=0 passed=0 failed=0 skipped=0 refused=1", 1, false},
		{"a_tests.blood", "listed=0 picked=3 executed=3 passed=3 failed=0 skipped=0 refused=0", 0, false},
		{"a_tests.blood", "", 1, false},
		{"test_a.py", "AssertionError: -1 != 5\nFAILED (failures=1)", 1, true},
		{"test_a.py", "ImportError: cannot import name 'plus' from 'calc'", 1, false},
		{"test_a.py", "AssertionError: 1 != 2\nFAILED (failures=1, errors=1)", 1, false},
		{"test_a.py", "E   AssertionError: assert -1 == 5\n1 failed in 0.01s", 1, true},
	} {
		if got := showsMistake(c.name, c.code, c.output); got != c.want {
			t.Errorf("%s %q: %v", c.name, c.output, got)
		}
	}
}

func TestATestThatSaysNothingIsNotRun(t *testing.T) {
	const blood, python = "namespace a\npub fn to_json(text: str) -> str { text }\npub fn main() {}\n", "def add(a, b):\n    return a + b\n"
	for _, c := range []struct {
		program, test string
		good          bool
	}{
		{blood, blood, false}, // the program again
		{blood, "namespace a\ntest \"x\" {\n    assert to_json(\"a\") == \"a\"\n}\n", true},
		{blood, "namespace a\ntest \"x\" {\n    assert true\n}\n", false},
		{python, "from calc import add\ndef test_add():\n    assert add(1, 2) == 3\n", true},
		{python, "def test_add():\n    assert True\n", false},
		{"print(1)\n", "import subprocess\ndef test_it():\n    assert subprocess.run(['python3', 'a.py']).returncode == 0\n", true},
	} {
		if got := missesPoint(c.program, c.test); (got == "") != c.good {
			t.Errorf("%q: %q", c.test, got)
		}
	}
}

package worker

import "testing"

func TestACheckWithAWayAroundIt(t *testing.T) {
	for check, want := range map[string]string{
		"python3 -I ask.py docs red | diff -q - docs.txt && ! grep -q 'a || b' ask.py || grep -q 'def main' ask.py": "ask.py",
		"python3 a.py | grep -q x || test -s a.py":                       "a.py",
		"python3 a.py | grep -q x || python3 -m py_compile a.py":         "a.py",
		"python3 a.py | grep -q x":                                       "",
		"python3 a.py | grep -q 'x || grep -q y a.py'":                   "",
		"python3 a.py | grep -q x || python3 a.py | grep -q y":           "",
		"python3 a.py | grep -q x && (grep -q y a.py || grep -q z a.py)": "",
		"python3 a.py > out.txt || grep -q x out.txt":                    "",
		"grep -q x a.py || exit 1; python3 a.py | grep -q x":             "",
		"python3 -m pytest -q || grep -q 'def test' test_a.py":           "",
	} {
		if got := wayAround(check); got != want {
			t.Errorf("%s: %q, want %q", check, got, want)
		}
	}
}

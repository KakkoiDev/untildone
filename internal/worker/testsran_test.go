package worker

import "testing"

// With the Python of a Mac (3.9) unittest ends with 0 when it found no test, and a program that was not there was a SUCCESS.
func TestUnittestWithoutATestProvesNothing(t *testing.T) {
	for _, c := range []struct {
		check, output string
		want          bool
	}{
		{"python3 -m unittest", "\n----\nRan 0 tests in 0.000s\n\nOK\n", true},
		{"cd app && python3 -m unittest discover -q", "Ran 0 tests in 0.000s\n\nOK", true},
		{"python3 -m unittest", ".\nRan 1 test in 0.001s\n\nOK", false},
		{"python3 -m unittest && python3 app.py | grep -q 42", "Ran 0 tests in 0.000s\n\nOK", false},
		{"python3 app.py", "Ran 0 tests in 0.000s", false},
	} {
		if got := noTestsRan(c.check, c.output); got != c.want {
			t.Errorf("%s: %v", c.check, got)
		}
	}
}

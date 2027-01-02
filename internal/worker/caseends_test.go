package worker

import (
	"slices"
	"testing"
)

func TestACaseShowsHowTheProgramEnded(t *testing.T) {
	programs, rule := []string{"a.py", "b.sh"}, "When N is 0, it ends with exit code 2."
	for step, shown := range map[string]bool{
		"python3 a.py 0":                           true,
		"python3 ./a.py 0":                         true,
		"printf '%s' 'x; y\n' > t; python3 a.py t": true,
		"LANG=C python3 a.py 'a|b'":                true,
		"python3 a.py 0 2>&1":                      true,
		"python3 a.py 0 | head":                    false, // that is the end of head
		"python3 a.py 0; echo $?":                  false,
		"python3 a.py 0 || echo $?":                false,
		"run() { python3 a.py \"$@\"; }":           false,
		"bash b.sh 0":                              true,
		"./b.sh 0":                                 true,
		"bash try.sh":                              false, // a script of the person
		"cat a.py":                                 false,
		"printf '%s' 'python3 a.py 0\n' > try.sh":  false,
	} {
		want := step
		if shown {
			want += showsEnd
		}
		if got := withEnds(rule, []string{step}, programs); !slices.Equal(got, []string{want}) {
			t.Errorf("%q became %q", step, got)
		}
	}
	for rule, about := range map[string]bool{
		"The exit code is 1 when a line is bad, else 0.": true,
		"It prints `no` and ends with 1.":                true,
		"It exits with 0 also when nothing was found.":   true,
		"In that case the status code is 3.":             true,
		"Each line ends with 2 columns.":                 false,
		"`exit` ends the talk.":                          false,
		"The words are sorted.":                          false,
	} {
		if aboutEnd(rule) != about {
			t.Errorf("%q: %v", rule, !about)
		}
	}
}

func TestACaseShowsWhatGoesToStandardError(t *testing.T) {
	programs := []string{"a.py"}
	for rule, want := range map[string]string{
		"It prints `no` to standard error.":                   "python3 a.py 0" + setsAway + showsThem,
		"It prints `no` to stderr and ends with exit code 2.": "python3 a.py 0" + setsAway + showsEnd + showsThem,
		"It prints `no`.": "python3 a.py 0 2>&1",
	} {
		if got := withEnds(rule, []string{"python3 a.py 0 2>&1"}, programs); got[0] != want {
			t.Errorf("%s\n%q\n%q", rule, got[0], want)
		}
	}
	if got := crashIn(inOne("3\nstandard error: ValueError: no")); got != "ValueError: no" {
		t.Errorf("the crash is %q", got)
	}
}

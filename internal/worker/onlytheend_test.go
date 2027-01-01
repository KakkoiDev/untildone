package worker

import "testing"

func TestAPersonIsToldHowTheirCheckAllowsAnError(t *testing.T) {
	for check, want := range map[string]string{
		"bash wrong.sh | diff - wrong.out":           "{ bash wrong.sh || true; } | diff - wrong.out",
		"python3 p.py | sort | diff - a.out":         "",
		"cd x && python3 p.py | diff - a.out":        "", // it would hide that there is no x
		"diff <(python3 p.py) a.out":                 "",
		"python3 p.py 'a | b' | diff - a.out":        "",
		"python3 p.py || true":                       "",
		"python3 p.py x.txt 2>/dev/null | grep -q a": "{ python3 p.py x.txt 2>/dev/null || true; } | grep -q a",
	} {
		if got := EndsAsItMay(check); got != want {
			t.Errorf("%s: %q, not %q", check, got, want)
		}
	}
}

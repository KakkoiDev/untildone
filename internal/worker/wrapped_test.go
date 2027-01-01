package worker

import "testing"

func TestASentenceGoesOnInTheNextLine(t *testing.T) {
	for text, want := range map[string]string{
		"want.txt is what is printed for\n`python3 p.py`.":     "want.txt is what is printed for `python3 p.py`.",
		"prints what is in notes.txt\n  sorted by name.":       "prints what is in notes.txt sorted by name.",
		"for `python3 p.py\nin.txt`":                           "for `python3 p.py in.txt`",
		"prints what is in a.txt\n`python3 b.py` prints more":  "prints what is in a.txt\n`python3 b.py` prints more",
		"prints what is in a.txt\nb.txt is for `python3 b.py`": "prints what is in a.txt\nb.txt is for `python3 b.py`",
		"prints what is in a.txt\nIt is sorted.":               "prints what is in a.txt\nIt is sorted.",
		"prints what is in a.txt.\nsorted":                     "prints what is in a.txt.\nsorted",
		"prints what is in\n\nthe end":                         "prints what is in\n\nthe end",
		"this is for\n- a list":                                "this is for\n- a list",
		"```\none for\ntwo\n```\nand more\nis there":           "```\none for\ntwo\n```\nand more is there",
	} {
		if got := unwrapped(text); got != want {
			t.Errorf("%q: %q", text, got)
		}
	}
}

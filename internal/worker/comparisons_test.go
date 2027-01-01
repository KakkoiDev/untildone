package worker

import (
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// A person writes a comparison in many ways, and each of them is one.
func TestComparisonsOfAPerson(t *testing.T) {
	for check, want := range map[string]compared{
		"python3 x.py in.txt | diff - out.txt":                         {"python3 x.py in.txt", "out.txt"},
		"python x.py in.txt | diff out.txt -":                          {"python x.py in.txt", "out.txt"},
		"./x.sh in.txt | cmp -s - out.txt":                             {"./x.sh in.txt", "out.txt"},
		"diff <(python3 x.py in.txt) out.txt":                          {"python3 x.py in.txt", "out.txt"},
		"diff -u --color=never out.txt <(node x.js in.txt)":            {"node x.js in.txt", "out.txt"},
		"python3 x.py < in.txt > got.txt && diff got.txt 'my out.txt'": {"python3 x.py < in.txt", "'my out.txt'"},
		"python3 x.py in.txt > got.txt; cmp out.txt got.txt":           {"python3 x.py in.txt", "out.txt"},
		`test "$(python3 x.py in.txt)" = "$(cat out.txt)"`:             {"python3 x.py in.txt", "out.txt"},
		`[[ $(python3 x.py in.txt) == $(< out.txt) ]]`:                 {"python3 x.py in.txt", "out.txt"},
		"cat in.txt | python3 x.py | diff - out.txt":                   {"cat in.txt | python3 x.py", "out.txt"},
		"python3 x.py 'Q&A (1).txt' | diff - out.txt":                  {"python3 x.py 'Q&A (1).txt'", "out.txt"},
		`diff out.txt <(python3 x.py "a;b.txt")`:                       {`python3 x.py "a;b.txt"`, "out.txt"},
		`python3 x.py R\&D.txt | diff - out.txt`:                       {`python3 x.py R\&D.txt`, "out.txt"},
		"python3 -c 'import x' | diff - out.txt":                       {"python3 -c 'import x'", "out.txt"},
	} {
		if found := comparedIn(&task.Step{Check: check, CheckFrom: "user"}); len(found) != 1 || found[0] != want {
			t.Errorf("%s: %q", check, found)
		}
	}
	for _, check := range []string{"python3 x.py > got.txt && diff a.txt b.txt", "python3 x.py | sort | diff - out.txt", "diff a.py b.py", "python3 -c 'import x; x.f()' | diff - out.txt", `test "$(python3 x.py)" = 42`} {
		if found := comparedIn(&task.Step{Check: check, CheckFrom: "user"}); len(found) != 0 {
			t.Errorf("%s: %q", check, found)
		}
	}
}

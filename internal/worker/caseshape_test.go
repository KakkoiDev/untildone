package worker

import (
	"slices"
	"testing"
)

func TestTheLinesOfAScriptAreTheCommandsOfTheCase(t *testing.T) {
	script := "#!/bin/bash\n# try it\nrm -f a.db\n\nlib() {\n  python3 lib.py a.db \"$@\"\n}\nlib return 1 M\nlib exit\nfor n in 1 2; do\n  lib top $n\ndone\n"
	want := []string{"rm -f a.db", "lib() {\n  python3 lib.py a.db \"$@\"\n}", "lib return 1 M", "lib exit", "for n in 1 2; do\n  lib top $n\ndone"}
	if got := unfolded([]string{"bash", "./try.sh"}, map[string]string{"try.sh": script}); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	for _, other := range []string{"lib a || exit 1\nlib b\n", "set -e\nlib a\n", "cat <<E\na\nE\n", "cd \"$(dirname \"$0\")\"\n", "for n in 1; do\n"} {
		if got := unfolded([]string{"bash", "try.sh"}, map[string]string{"try.sh": other}); got != nil {
			t.Errorf("%q becomes %q", other, got)
		}
	}
	if got := unfolded([]string{"bash", "other.sh"}, map[string]string{"try.sh": script}); got != nil {
		t.Errorf("not a script of the case: %q", got)
	}
}

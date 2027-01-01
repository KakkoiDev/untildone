package engine

import (
	"context"
	"strings"
	"testing"
)

// The person is asked whether these checks prove what they want, so each of them has to be there to its last line.
func TestACheckOfSeveralLinesIsShownWhole(t *testing.T) {
	first := "diff list.txt - <<'EOF'\n1. one\n2. two\n   PROBLEM: three\nEOF"
	got, err := real(t).Check(context.Background(), "# G\n\n## Steps\n- [ ] Write list.txt\n  check:\n  ```bash\n  "+strings.ReplaceAll(first, "\n", "\n  ")+
		"\n  ```\n- [ ] Write b.txt\n  check: `nosuchcommand b.txt`\n- [ ] Write c.txt\n", t.TempDir())
	if err != nil || len(got) != 3 {
		t.Fatalf("%q %v", got, err)
	}
	if got[0] != (CheckResult{Step: "Write list.txt", Check: first}) {
		t.Errorf("%q", got[0])
	}
	if got[1].Step != "Write b.txt" || got[1].Check != "nosuchcommand b.txt" || !strings.HasPrefix(got[1].Problem, "it cannot run: ") || strings.Contains(got[1].Problem, "\n") {
		t.Errorf("%q", got[1])
	}
	if got[2] != (CheckResult{Step: "Write c.txt"}) {
		t.Errorf("%q", got[2])
	}
}

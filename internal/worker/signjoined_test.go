package worker

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
)

func TestACommandThatBeginsWithASignBelongsToTheOneBefore(t *testing.T) {
	w, _ := idle(t, nil, func(int, *asked) answer { return answer{} })
	start := []string{"python3", "proxy.py"}
	run := []any{"python3", "proxy.py", "rules.txt", "hosts.txt"}
	for _, c := range []struct {
		commands []any
		want     string
	}{
		// Real: a right program was UNPROVEN for it.
		{[]any{[]any{"printf", "%s", "a.com x\nw.a.com y\n"}, []any{">", "rules.txt"}, []any{"printf", "%s", "w.a.com\n"}, []any{">", "hosts.txt"}, run},
			"printf %s 'a.com x\nw.a.com y\n' > rules.txt\nprintf %s 'w.a.com\n' > hosts.txt\npython3 proxy.py rules.txt hosts.txt"},
		{[]any{[]any{"echo", "a.com x"}, []any{">rules.txt"}, run}, "echo 'a.com x' > rules.txt\npython3 proxy.py rules.txt hosts.txt"},
		{[]any{run, []any{">", "out.txt"}, []any{"cat", "out.txt"}}, "python3 proxy.py rules.txt hosts.txt > out.txt\ncat out.txt"},
		{[]any{run, run}, "python3 proxy.py rules.txt hosts.txt\npython3 proxy.py rules.txt hosts.txt"},
	} {
		if got := strings.Join(w.caseSteps(py.NewObject("files", []any{}, "commands", c.commands), start), "\n"); got != c.want {
			t.Errorf("%v:\n%s\nwant\n%s", c.commands, got, c.want)
		}
	}
}

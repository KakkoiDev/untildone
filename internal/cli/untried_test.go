package cli

import (
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/worker"
)

// Shown in the second design review (finding 3): with `--check COMMAND` as the only proof the finished program gets no further look, and with an
// example it is run six times, varied and asked about its rules. Both reports ended in the same "Nothing else was tried".
func TestAProgramThatOnlyACommandChecksIsSaidNotToBeTriedWithOtherInput(t *testing.T) {
	const line = "  The program was NOT tried with other input: no check compares what it prints with an example\n  Nothing else was tried."
	compare, _ := worker.Compare("python3 median.py n.txt", "n.out")
	files := map[string]string{"n.out": "2\n", "n.txt": "1\n2\n9\n", "median.py": "print(2)\n"}
	for _, c := range []struct {
		name, check, made, status string
		said                      bool
	}{
		{"a command of the person", "python3 median.py n.txt | grep -qx 2", "median.py", "done", true},
		{"an example", compare, "median.py", "done", false},
		{"no program", "grep -q ok out.txt", "out.txt", "done", false},
		{"not done", "python3 median.py n.txt | grep -qx 2", "median.py", "settled", false},
	} {
		text := reportIn(t, files, func(s *task.State) {
			s.Status = map[string]string{"done": "done", "settled": "finished"}[c.status]
			s.Steps = []*task.Step{{ID: 1, Text: "Write it", Check: c.check, CheckFrom: "user", Status: c.status, Turns: 1, Attempts: 1, Creates: []string{c.made}}}
		})
		if c.said {
			says(t, text, []string{"SUCCESS: every check passes.", line}, nil)
		} else {
			says(t, text, nil, []string{"NOT tried with other input"})
		}
	}
}

package plan

import (
	"context"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
)

// TestStrangeTalks: whatever the model proposes and the person types, in any order, the talk goes on, and it can be opened again.
func TestStrangeTalks(t *testing.T) {
	replies := []string{"", "{", "[]", "null", `{"steps": 5}`, `{"steps": [null, 5, {"text": 3}, {"text": "Write a.py", "file": ["x"]}]}`, `{"options": [null, {"name": "a", "how": "b", "needs": [5, ""], "sources": 3}]}`,
		`{"understanding": [{}], "questions": "x"}`, `{"missing": [null, {"words": 5}, {"words": "the sum of", "case": "a", "input": 7}]}`, `{"queries": ["a", null]}`, `{"command": ["x"]}`, `{"input": null, "output": 5}`,
		restated, queries, options, checklist, example, `{"steps": [{"text": "Write sum.py that adds numbers of a file", "file": "../up.py"}, {"text": "x y z words here", "file": ""}]}`}
	answers := []string{"", " ", "ok", "yes", "no", "back", "1", "2", "3", "0", "-1", "99999999999999999999", "edit 1", "edit 2 Write b.py: b", "delete 1", "delete 2", "add", "move 1 2", "move 2 1", "move 1", "edit", "file", "none", "n", "y",
		"sum.py", "Write sum.py: prints the sum of the numbers", "a\nb", "'", "`", "\x00", "3\n4", "python3 sum.py", "other", "EDIT 1 x", "\u212a", "/etc/passwd", "I want the sum of a file"}
	for seed := range uint64(12) {
		r := rand.New(rand.NewPCG(seed, 1))
		k := begin(t)
		k.Engine.Ask = func(context.Context, string, *py.Object, int) (string, error) {
			return replies[r.IntN(len(replies))], nil
		}
		trail := ""
		func() {
			defer func() {
				if wrong := recover(); wrong != nil {
					t.Errorf("seed %d: %v after %s", seed, wrong, trail)
				}
			}()
			for range 60 {
				q, err := k.Next(context.Background())
				if err != nil {
					trail += fmt.Sprintf(" [%v]", err)
					return
				}
				answer := answers[r.IntN(len(answers))]
				if r.IntN(3) == 0 {
					answer = []string{"ok", "yes", "1", "Write sum.py: prints the sum"}[r.IntN(4)]
				}
				trail += fmt.Sprintf(" %s:%q", q.Name, answer)
				_ = k.Answer(context.Background(), answer)
				if r.IntN(15) == 0 {
					k.open()
					k.Engine.Ask = func(context.Context, string, *py.Object, int) (string, error) {
						return replies[r.IntN(len(replies))], nil
					}
				}
			}
		}()
	}
}

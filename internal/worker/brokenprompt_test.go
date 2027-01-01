package worker

import (
	"fmt"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// TestWhoWritesIsToldWhatIsBroken: the check of the step passes, and the change broke a finished step. The prompt for the next version of the file said
// "Now it fails: exit 0", and nothing of the step that was broken.
func TestWhoWritesIsToldWhatIsBroken(t *testing.T) {
	for off, told := range map[string]bool{"": true, "broke-stays-said": false} {
		t.Setenv("UNTILDONE_WITHOUT", off)
		w := loop(t, task.Item{Text: "x.txt says one", Check: "grep one x.txt || { echo line 7 is wrong; exit 1; }"}, task.Item{Text: "x.txt says two", Check: "grep two x.txt"})
		putFiles(t, w, map[string]string{"x.txt": "one\n"})
		w.state.Steps[0].Status = "done"
		step := w.state.Steps[1]
		a := began(w, step)
		a.writes("x.txt", "two\n")
		for which, said := range map[string]string{"writer": w.job(step, w.wish(step, "x.txt", "", ""), "x.txt"), "brief": w.brief(step, "named")(nil, 9000)} {
			if strings.Contains(said, "line 7 is wrong") != told || strings.Contains(said, "BROKE finished work") != told || told && strings.Contains(said, "the check fails: your answer") ||
				strings.Contains(said, "Now it fails:\nexit 0") == (told || which == "brief") {
				t.Errorf("without %q, %s:\n%s", off, which, said)
			}
		}
		a.writes("x.txt", "three\n") // now the check of the step itself fails: that comes first
		if said := w.job(step, w.wish(step, "x.txt", "", ""), "x.txt"); strings.Contains(said, "BROKE") || !strings.Contains(said, "Now it fails:\nexit 1") {
			t.Errorf("without %q:\n%s", off, said)
		}
	}
}

// TestATaskIsNotCutWhileThereIsRoom: who writes a file saw 18 of the 40 rules of a task, in a prompt of which three quarters were empty.
func TestATaskIsNotCutWhileThereIsRoom(t *testing.T) {
	rules := func(word string, n int) string {
		rows := []string{}
		for i := range n {
			rows = append(rows, fmt.Sprintf("%s %d: the command c%d prints the word w%d and ends with exit code %d when it is given nothing.", word, i, i, i, i))
		}
		return strings.Join(rows, "\n")
	}
	count := func(said, word string) (n int) {
		for strings.Contains(said, fmt.Sprintf("%s %d:", word, n)) {
			n++
		}
		return n
	}
	japanese := strings.Repeat("これは大切な説明の行です。", 3000)
	for _, c := range []struct {
		off, goal, step string
		ctx, big        int
		goals, steps    int // so many rules have to be there, -1: not all
	}{
		{"", rules("Rule", 40), "Write shop.py", 8192, 0, 40, 0},
		{"whole-task", rules("Rule", 40), "Write shop.py", 8192, 0, -1, 0},
		{"", rules("Rule", 40), rules("Rule", 40), 8192, 0, 40, 0}, // a task without steps
		{"", rules("Rule", 30), rules("Order", 30), 8192, 0, 30, 30},
		{"", rules("Rule", 400), rules("Order", 30), 8192, 0, -1, 30}, // the step comes first
		{"", rules("Rule", 400), rules("Order", 400), 8192, 9000, -1, -1},
		{"", japanese, japanese + "x", 8192, 0, 0, 0},
	} {
		t.Setenv("UNTILDONE_WITHOUT", c.off)
		w := loop(t, task.Item{Text: c.step, Check: "false"})
		w.state.Goal, w.cfg.Ctx, w.cfg.ReplyTokens = c.goal, c.ctx, ReplyRoom(c.ctx)
		if c.big > 0 {
			putFiles(t, w, map[string]string{"shop.py": strings.Repeat("a = 1\n", c.big/6)})
		}
		step := w.state.Steps[0]
		began(w, step)
		room := newConversation("s", nil, c.ctx, w.cfg.ReplyTokens).budget()
		for which, p := range map[string]struct {
			said string
			most int
		}{"writer": {w.job(step, "Write the complete content of shop.py.", "shop.py"), w.jobRoom()}, "brief": {w.brief(step, "named")(nil, room), room}} {
			for word, want := range map[string]int{"Rule": c.goals, "Order": c.steps} {
				if got := count(p.said, word); want >= 0 && got != want || want < 0 && got == max(count(c.goal, word), count(c.step, word)) {
					t.Errorf("without %q, %s: %d of %s, and %d are wanted", c.off, which, got, word, want)
				}
			}
			if c.big == 0 && c.off == "" && len(p.said) > p.most+200 { // in bytes: a letter of three bytes is about a token
				t.Errorf("%s: %d bytes for a room of %d", which, len(p.said), p.most)
			}
		}
	}
}

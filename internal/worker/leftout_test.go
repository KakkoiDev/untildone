package worker

import (
	"fmt"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func TestAFileWithoutRoomIsNamed(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Repair shop.py", Check: "python3 shop.py"}}, func(int, *asked) answer { return answer{} })
	s := w.state.Steps[0]
	putFiles(t, w, map[string]string{"small.py": "a = 1\n", "shop.py": strings.Repeat("s = 1\n", 20000)})
	if text := w.job(s, "Now write it.", "shop.py"); !strings.Contains(text, "no room to show them: shop.py (120000 bytes)") {
		t.Errorf("shop.py is left out without a word: %.600q", text)
	}
	t.Setenv("UNTILDONE_WITHOUT", "left-out-said")
	if text := w.job(s, "Now write it.", "shop.py"); strings.Contains(text, "no room to show") {
		t.Errorf("without the rule: %.600q", text)
	}
}

func TestWishesThatAreCutAreCounted(t *testing.T) {
	var items []task.Item
	for n := range 9 {
		items = append(items, task.Item{Text: fmt.Sprintf("Add wish%d to shop.py", n), Check: "true"})
	}
	w, _ := idle(t, items, func(int, *asked) answer { return answer{} })
	got := w.also(w.state.Steps[0], "shop.py")
	if !strings.Contains(got, "wish6") || strings.Contains(got, "wish7") || !strings.HasSuffix(got, "\n- and 2 more that are not listed here") {
		t.Errorf("%q", got)
	}
	t.Setenv("UNTILDONE_WITHOUT", "wishes-counted")
	if got := w.also(w.state.Steps[0], "shop.py"); strings.Contains(got, "more that") {
		t.Errorf("without the rule: %q", got)
	}
}

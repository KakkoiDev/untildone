package worker

import (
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

package worker

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// TestAQuestionThatDidNotFitIsAskedWhole: the window was smaller than it was thought to be. The refused request was counted as the only try of a
// question that the whole run hangs on, and the next try had a hole in the middle of the question itself.
func TestAQuestionThatDidNotFitIsAskedWhole(t *testing.T) {
	question := "Which of the files goes in? START " + strings.Repeat("and mind this ", 60) + "END"
	for _, tries := range []int{1, 2} {
		got := []string{}
		w, model := idle(t, []task.Item{{Text: "x", Check: "false"}}, func(_ int, q *asked) answer {
			got = append(got, q.last)
			return answer{text: `{"answer": "a.txt"}`}
		})
		model.window = 600
		chosen := ""
		for value := range w.structured("TASK\n"+strings.Repeat("some words of the task ", 500)+"\n\n"+question, object(py.NewObject("answer", oneOf("a.txt", "b.txt"))), tries) {
			chosen = value.String("answer")
			break
		}
		if chosen != "a.txt" {
			t.Errorf("%d tries: no answer came", tries)
		}
		if len(got) > 0 && (!strings.Contains(got[0], question) || !strings.Contains(got[0], "characters left out")) {
			t.Errorf("%d tries: the question was cut: %s", tries, got[0])
		}
	}
}

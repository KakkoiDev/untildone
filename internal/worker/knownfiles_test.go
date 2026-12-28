package worker

import (
	"path/filepath"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func TestAFileThatNobodyAskedFor(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Write a.blood and save what it prints in stats.txt"}}, func(int, *asked) answer { return answer{} })
	w.state.Goal = "See notes.md"
	fill(t, w, map[string]string{"access.log": "x\n"})
	for check, want := range map[string]string{
		"ls step1.sh && cat step1.sh":                           "step1.sh",
		"grep -q x access.log && test -s step1.sh":              "step1.sh",
		"test -s stats.txt && cat notes.md && cat ./access.log": "",
		"/tmp/step_check.sh":                                    "/tmp/step_check.sh", "bash step.sh && true": "step.sh", "blood run a.blood -- x": "",
		"test ! -e old.txt":                "",
		"grep -q 'cat old.txt' access.log": "",
		"cat /etc/hosts.txt":               "",
	} {
		if got := w.invented(check); got != want {
			t.Errorf("%s: %q, want %q", check, got, want)
		}
	}
}

func TestWhatAnEarlierStepMade(t *testing.T) {
	const text = "Then save what it prints for access.log in stats.txt."
	w, _ := idle(t, []task.Item{{Text: text}}, func(int, *asked) answer { return answer{} })
	fill(t, w, map[string]string{"access.log": "x\n"})
	must(w.space.Save(filepath.Join(w.store.Dir, "original")))
	if got := w.madeBefore(text); got != nil {
		t.Error("it is not there", got)
	}
	fill(t, w, map[string]string{"stats.txt": "200 5\n"})
	if got := w.madeBefore(text); len(got) != 1 || got[0] != "stats.txt" {
		t.Error("an earlier step made it", got)
	}
	if got := w.madeBefore("Change access.log"); got != nil {
		t.Error("that is a file of the person", got)
	}
}

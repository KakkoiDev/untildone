package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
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

// The model server may load for minutes before the first worker starts. Nothing went wrong then.
func TestTheStartOfARunIsNoProblem(t *testing.T) {
	l, dir, began := local(t), t.TempDir(), time.Now().Add(-time.Minute)
	write(t, under(dir, "state.json"), fmt.Sprintf(`{"goal":"x","status":"running","run_began":%d}`, began.Unix()))
	lock, err := os.Create(under(dir, "lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	now := func(want string) {
		t.Helper()
		if p, err := l.Project(dir); err != nil || p.Now != want {
			t.Errorf("%q, want %q %v", p.Now, want, err)
		}
	}
	now("starting")
	beat := under(dir, "heartbeat.json")
	write(t, beat, fmt.Sprintf(`{"due":%d,"note":"model"}`, began.Add(-time.Hour).Unix()))
	_ = os.Chtimes(beat, began.Add(-2*time.Hour), began.Add(-2*time.Hour))
	now("starting") // it is from the run before
	_ = os.Chtimes(beat, time.Now(), time.Now())
	now("starting again after a problem") // a worker of this run has broken its promise
}

// The word behind "cut off:" has to say something to a person, also when the program learned a new one.
func TestEveryReasonToCutAReplyHasWords(t *testing.T) {
	files, _ := filepath.Glob("../../../internal/*/*.go")
	var found []string
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		data, _ := os.ReadFile(file)
		for _, m := range regexp.MustCompile(`(?:\bCut: |\bCut = |\.cut\()"([\w-]+)"`).FindAllStringSubmatch(string(data), -1) {
			found = append(found, m[1])
			if why(m[1]) == m[1] {
				t.Errorf("%s cuts a reply with %q, for which there are no words", file, m[1])
			}
		}
	}
	if !slices.Contains(found, "echo") || !slices.Contains(found, "repetition") {
		t.Error("the places were not found:", found)
	}
}

// "It is right" is no wish for more work.
func TestAYesOfThePersonIsNotToldAsMoreWork(t *testing.T) {
	l, dir := real(t), t.TempDir()
	model(t, l)
	path, err := l.SaveTask(Unread(oneStep), dir) // a draft: its checks are the model's until somebody says that they are right
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Add(path, dir, false); err != nil {
		t.Fatal(err)
	}
	stopAtTheEnd(t, l)
	if err := l.StartQueue(); err != nil {
		t.Fatal(err)
	}
	until(t, "the end of the line", func() bool { return !l.QueueRunning() })
	if task := only(t, l); task.Project.Verdict != "UNPROVEN" {
		t.Fatalf("%+v", task)
	}
	if err := l.Accept(1); err != nil {
		t.Fatal(err)
	}
	events, _, err := l.Events(dir, 0)
	if err != nil || len(events) == 0 {
		t.Fatal(events, err)
	}
	if last := events[len(events)-1]; last.Kind != "rework" || last.Text != "A person looked at the result and said that it is right. The checks run once more." {
		t.Errorf("%+v", last)
	}
}

// A folder has one run at a time. What the person changed in the file of its task since, and who finished there before, does not matter.
func TestARunIsSeenAlsoWhenItsFileWasEditedAndAnotherTaskEndedThere(t *testing.T) {
	l, dir := local(t), t.TempDir()
	a := write(t, filepath.Join(dir, "TASK.md"), "# First\n\n## Steps\n- [ ] Write a\n")
	b := write(t, filepath.Join(dir, "TASK-2.md"), "# Second, edited\n\n## Steps\n- [ ] Write b\n")
	write(t, under(dir, "lock"), "")
	lock, err := os.Open(under(dir, "lock"))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	queueOf(t, l, map[string]any{"id": 1, "task": a, "dir": dir, "status": "finished", "record": 1.4e9}, map[string]any{"id": 2, "task": b, "dir": dir, "status": "running"})
	shown := func(goal string, created float64) Task {
		t.Helper()
		write(t, under(dir, "state.json"), fmt.Sprintf(`{"goal":%q,"status":"running","created":%f,"steps":[{"id":1,"text":"Write b"}]}`, goal, created))
		list, err := l.Tasks()
		if err != nil || len(list) != 2 {
			t.Fatal(list, err)
		}
		return list[1]
	}
	if task := shown("Second", 1.5e9); task.Status != Running || !task.Orphan() || len(task.Project.Steps) != 1 {
		t.Errorf("its queue was killed and it works on, but the screen says: %+v", task)
	}
	for goal, created := range map[string]float64{"First, before it was edited": 1.4e9, "First": 1.5e9} {
		if task := shown(goal, created); task.Project.Exists {
			t.Errorf("the record of the first task is shown as that of the second: %+v", task)
		}
	}
}

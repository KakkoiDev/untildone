package engine

import (
	"context"
	"fmt"
	"os"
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

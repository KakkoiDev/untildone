package bench

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestWorkedIsUntilTheLastRecordThatWasWritten: the time of a run that went on without the bench is read from its files.
func TestWorkedIsUntilTheLastRecordThatWasWritten(t *testing.T) {
	project, since := t.TempDir(), time.Now().Add(-time.Hour)
	at := func(name string, after time.Duration) {
		path := filepath.Join(project, recordsDir, name)
		os.MkdirAll(filepath.Dir(path), 0o777)
		if strings.HasSuffix(name, "/") {
			os.MkdirAll(path, 0o777)
		} else if err := os.WriteFile(path, nil, 0o666); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, since.Add(after), since.Add(after)); err != nil {
			t.Fatal(err)
		}
	}
	from := float64(since.UnixMicro()) / 1e6
	if got := worked(project, from); got != 0 {
		t.Errorf("without records: %v", got)
	}
	at("journal.jsonl", 3*time.Second)
	at("replies.json", 5*time.Second) // a reply that came after the last line of the journal
	at("snapshot/", 50*time.Second)   // a folder changes when something in it does, which says less
	if got := worked(project, from); got < 4.99 || got > 5.01 {
		t.Errorf("until the last file: %v", got)
	}
	if got := worked(project, from+60); got != 0 {
		t.Errorf("the bench has looked since: %v", got)
	}
	at("state.json", 2*time.Hour) // a clock that was set back since
	if got := worked(project, from); got < 3599 || got > 3601 {
		t.Errorf("never later than now: %v", got)
	}
}

// TestARunThatWentOnAloneBeforeTheFirstNote: the bench is killed right after it started the run, before it could note
// anything, and the run does all its work alone. Its time is the time of that work, not of the look at a finished run.
func TestARunThatWentOnAloneBeforeTheFirstNote(t *testing.T) {
	b := newBed(t)
	steps, hidden := "", ""
	for _, name := range []string{"a", "b", "c", "d", "e"} {
		steps += "- [ ] Write " + name + ".txt\n  check: `grep -q right " + name + ".txt`\n"
		hidden += "grep -qx right " + name + ".txt\n"
	}
	b.put("cases/one/TASK.md", "# Write one\n\n## Steps\n"+steps)
	b.put("cases/one/hidden-check.txt", hidden)
	b.delay = 300 * time.Millisecond // five replies: a second and a half
	b.act = func(_, step string) string { return "echo right > " + strings.Fields(step)[1] }
	args := []string{"run", "--model", "good", "--runs", "1"}
	cmd := b.command(args...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	b.until(func() bool { return len(b.left()) == 1 })
	cmd.Process.Kill()
	cmd.Wait()
	notes := b.inWork("*/*.json")
	if len(notes) != 1 {
		t.Fatal(notes)
	}
	alone := b.left()
	if err := os.Remove(notes[0]); err != nil { // as if the kill had come a moment earlier
		t.Fatal(err)
	}
	project := filepath.Join(strings.TrimSuffix(notes[0], ".json"), "project")
	b.until(func() bool { return readRecords(project).Status == "done" && !locked(project) })
	for _, pid := range alone {
		syscall.Kill(pid, 0)
	}
	b.says(0, args...)
	rows := b.rows()
	if len(rows) != 1 || !rows[0].Passed || rows[0].Seconds < 1.4 || rows[0].Seconds > 60 {
		t.Errorf("%+v", rows)
	}
}

package bench

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

// With --jobs 2 the hidden check of one run is at work while the model of another run is. The text of the check was a word of the command line of
// its shell, and so in every list of processes: a model that types `ps aux` to find the server it has started read the hidden check of a case, and
// in a second try of the same case that of its own.
func TestTheTextOfAHiddenCheckIsInNoListOfProcesses(t *testing.T) {
	c := &Case{Dir: t.TempDir(), Lines: []line{{1, `test -z "$no_such_word_of_the_check" && sleep 3 && nosuchprogram_of_the_check`}}}
	done := make(chan verdict)
	go func() { done <- c.check(t.TempDir(), 30, nil) }()
	seen, working := "", false
	for range 40 {
		time.Sleep(50 * time.Millisecond)
		out, _ := exec.Command("ps", "-eo", "args").Output()
		if seen += string(out); strings.Contains(string(out), "sleep 3") {
			working = true
			break
		}
	}
	v := <-done
	if !working {
		t.Fatalf("the check was not seen at work: %+v", v)
	}
	if strings.Contains(seen, "no_such_word_of_the_check") {
		t.Error("the list of processes shows the hidden check")
	}
	// it is the same check as before: every message under its name, the same exit code
	if len(v.failed) != 1 || v.problem != "line 1 of hidden-check.txt cannot run: nosuchprogram_of_the_check: command not found" || !strings.Contains(v.log, "exit 127") {
		t.Errorf("%+v", v)
	}
}

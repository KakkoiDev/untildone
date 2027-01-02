package workspace

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/actions"
)

func act(tool string, pairs ...string) *actions.Action { return actions.New(tool, "", pairs...) }

func has(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Errorf("%.600q does not contain %q", text, part)
		}
	}
}

func TestMissingLeadingDirectoryCannotFallBackOutsideProject(t *testing.T) {
	s := newSpace(t, ":")
	missing := filepath.Join(s.Root, "does-not-exist")
	for _, fallback := range []string{"~", "/"} {
		ok, output := s.Act(act("run", "command", "cd "+missing+" || cd "+fallback+"; pwd"))
		if !ok || output != "exit 0\n"+s.Root {
			t.Errorf("fallback %q: %t %q, want project folder %q", fallback, ok, output, s.Root)
		}
	}
	if !exists("/workspace") {
		ok, output := s.Act(act("run", "command", "cd /workspace || cd ~; pwd"))
		if !ok || output != "exit 0\n"+s.Root {
			t.Errorf("workspace fallback: %t %q", ok, output)
		}
	}
	if err := os.Mkdir(filepath.Join(s.Root, "sub"), 0o777); err != nil {
		t.Fatal(err)
	}
	ok, output := s.Act(act("run", "command", "cd sub || cd /; pwd"))
	if !ok || output != "exit 0\nsub" {
		t.Errorf("existing directory: %t %q", ok, output)
	}
}

func TestAScriptThatStartsItself(t *testing.T) {
	s := newSpace(t, "printf 'echo no\\nbash s.sh | cat\\n' > s.sh")
	group := 0
	s.OnChild = func(pid int) error { group = max(group, pid); return nil }
	started := time.Now()
	code, text := s.Run("bash s.sh", 60, false)
	if code != RanAway || time.Since(started) > 40*time.Second {
		t.Error(code, time.Since(started))
	}
	has(t, text, "[stopped: it started more than 300 processes. Does a script start itself?]")
	time.Sleep(300 * time.Millisecond)
	if _, err := os.Stat("/proc/self"); err == nil {
		if out := bash(t, "/", "ps -A -o pgid=,stat= | awk '$1 == "+itoa(group)+" && $2 !~ /Z/' | wc -l"); strings.TrimSpace(out) != "0" {
			t.Error("still there:", out)
		}
	}
}

// The same, but every one in a group of its own. At most 2047 of them, for at most 20 s, should nobody end them.
func TestAScriptThatStartsItselfOutsideOfTheGroup(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only found with /proc")
	}
	s := newSpace(t, `printf 'test $1 -gt 9 && exec sleep 20\nsetsid bash s.sh $(($1+1)) &\nsetsid bash s.sh $(($1+1)) &\nsleep 20\n' > s.sh`)
	code, text := s.Run("bash s.sh 0", 60, false)
	if code != RanAway {
		t.Error(code)
	}
	has(t, text, "[stopped: it started more than 300 processes. Does a script start itself?]")
	if out := bash(t, "/", "grep -lsz '^UNTILDONE_WORKS_IN="+s.Root+"$' /proc/[0-9]*/environ | wc -l"); strings.TrimSpace(out) != "0" {
		t.Error("still there:", out)
	}
}

func TestACommandNobodyCouldBeToldOfDoesNotBegin(t *testing.T) {
	s, told := newSpace(t, ":"), []int{}
	s.OnChild = func(pid int) error {
		told = append(told, pid)
		return &os.PathError{Op: "open", Path: s.at(".untildone/heartbeat.tmp"), Err: syscall.EROFS}
	}
	if code, text := s.Run("touch began", 0, false); code != NotStarted || text != "could not start: [Errno 30] Read-only file system" || exists(s.at("began")) {
		t.Error(code, text)
	}
	if len(told) != 2 || told[1] != 0 {
		t.Error(told)
	}
}

func itoa(n int) string {
	text := ""
	for ; n > 0; n /= 10 {
		text = string(rune('0'+n%10)) + text
	}
	return text
}

// A case that the model thought up works in a copy of the project that its script takes away at its end. Each one that hung left its copy in /tmp.
func TestAStoppedCommandTakesAwayWhatItMade(t *testing.T) {
	for name, command := range map[string]string{
		"its time is over":   "bash case.sh python3 -c 'while True: pass' | cat",
		"it prints for ever": "bash case.sh yes",
		"it does not listen": "(trap '' TERM; while :; do sleep 0.1; done) & bash case.sh sleep 60",
	} {
		t.Run(name, func(t *testing.T) {
			left := t.TempDir()
			t.Setenv("LEFT", left)
			s := newSpace(t, `echo 'folder=$(mktemp -d "$LEFT/copy.XXXX"); trap "rm -rf $folder" EXIT; cp case.sh $folder; cd $folder; "$@"; true' > case.sh`)
			started := time.Now()
			s.Run(command, 1, false)
			if spent := time.Since(started); spent > 15*time.Second {
				t.Error("it took", spent)
			}
			if entries, _ := os.ReadDir(left); len(entries) > 0 {
				t.Error("still there:", entries)
			}
		})
	}
}

func TestEndlessOutput(t *testing.T) {
	s := newSpace(t, ":")
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	code, text := s.Run("echo first; yes", 30, false)
	runtime.ReadMemStats(&after)
	if code != RanAway || len(text) > 41_000 || after.TotalAlloc-before.TotalAlloc > 20_000_000 {
		t.Error(code, len(text), after.TotalAlloc-before.TotalAlloc)
	}
	has(t, text, "y\ny\n", "\n[stopped: it printed more than 50 MB. Print only what is needed, with head, tail or grep]")
}

func TestWhatLeavesTheGroupHoldsNothingUp(t *testing.T) {
	s := newSpace(t, ":")
	started := time.Now()
	code, text := s.Run("python3 -c 'import os, time\nif os.fork() == 0:\n  os.setsid()\n  print(\"away\", flush=True)\n  time.sleep(4)'; echo ended", 30, false)
	if code != 0 || time.Since(started) > 3*time.Second {
		t.Error(code, time.Since(started))
	}
	has(t, text, "ended")
}

// A server that the program of a model starts in a session of its own held its port after the check, also on a Mac: the next check then asked
// the server of the program as it was before.
func TestAServerInASessionOfItsOwnEndsWithTheCommand(t *testing.T) {
	s := newSpace(t, ":")
	code, text := s.Run("python3 -c 'import subprocess, sys, time\nprint(subprocess.Popen([sys.executable, \"-c\", \"import time; time.sleep(30)\"], start_new_session=True).pid)\ntime.sleep(0.5)'", 30, false)
	pid, err := strconv.Atoi(text)
	if code != 0 || err != nil {
		t.Fatal(code, text)
	}
	defer syscall.Kill(pid, syscall.SIGKILL)
	for until := time.Now().Add(2 * time.Second); syscall.Kill(pid, 0) == nil; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(until) {
			t.Fatal("it lives on")
		}
	}
}

// A case works on a copy of the project and takes it away when it ends. Of each case whose program went on for ever the whole copy stayed in the
// folder for temporary files: after a night with an interpreter there were two.
func TestACaseThatIsStoppedTakesItsCopyAway(t *testing.T) {
	s, there := newSpace(t, ":"), filepath.Join(t.TempDir(), "copy")
	os.WriteFile(filepath.Join(s.Root, "case.sh"), []byte("mkdir '"+there+"'; trap 'rm -rf \""+there+"\"' EXIT\ncd '"+there+"'\npython3 -c 'while True: pass'\n"), 0o666)
	code, _ := s.Run("bash case.sh | cat", 1, false)
	if _, err := os.Stat(there); code != TimedOut || err == nil {
		t.Error("the copy is still there", code)
	}
	started := time.Now() // and nothing can hold that up
	if code, _ := s.Run("trap '' TERM; while true; do sleep 0.1; done", 1, false); code != TimedOut || time.Since(started) > 5*time.Second {
		t.Error(code, time.Since(started))
	}
}

func TestTheHeartBeatsWhileACommandRuns(t *testing.T) {
	s := newSpace(t, ":")
	var beats []time.Time
	children := []int{}
	s.Beat = func(due float64, note string) {
		if due != 15 || note != "tool" {
			t.Error(due, note)
		}
		beats = append(beats, time.Now())
	}
	s.OnChild = func(pid int) error { children = append(children, pid); return nil }
	s.Run("sleep 3", 0, false)
	for i := 1; i < len(beats); i++ {
		if beats[i].Sub(beats[i-1]) > 5*time.Second {
			t.Error("silent for", beats[i].Sub(beats[i-1]))
		}
	}
	if len(beats) < 5 || len(children) != 2 || children[0] == 0 || children[1] != 0 {
		t.Error(len(beats), children)
	}
}

func TestAPanicInTheHeartStillEndsTheCommand(t *testing.T) {
	s, ended := newSpace(t, ":"), false
	s.Beat = func(float64, string) { panic("no") }
	s.OnChild = func(pid int) error { ended = pid == 0; return nil }
	func() {
		defer func() { recover() }()
		s.Run("sleep 100", 0, false)
	}()
	if !ended {
		t.Error("left behind")
	}
}

func TestThePrefixRunsTheCommand(t *testing.T) {
	s := newSpace(t, "printf '#!/bin/sh\\necho via; exec \"$@\"\\n' > box; chmod 755 box")
	for _, c := range []struct {
		prefix []string
		code   int
		want   string
	}{
		{[]string{"env", "A=1"}, 0, "1"}, {[]string{"./box"}, 0, "via"},
		{[]string{"no-such-box", "-x"}, 126, "could not start: [Errno 2] No such file or directory: 'no-such-box'"},
		{[]string{"/no/box"}, 126, "could not start: [Errno 2] No such file or directory: '/no/box'"},
		{[]string{s.Root}, 126, "could not start: [Errno 13] Permission denied: '" + s.Root + "'"},
	} {
		s.Prefix = c.prefix
		if code, text := s.Run("echo $A", 0, false); code != c.code || text != c.want {
			t.Error(c.prefix, code, text)
		}
	}
	s.Prefix = nil
	if code, text := s.Run("echo "+strings.Repeat("x", 3_000_000), 0, false); code != 126 || text != "could not start: [Errno 7] Argument list too long: 'bash'" && runtime.GOOS == "linux" {
		t.Error(code, text[:min(len(text), 200)])
	}
	os.RemoveAll(s.Root)
	if code, text := s.Run("echo", 0, false); code != 126 || text != "could not start: [Errno 2] No such file or directory: '"+s.Root+"'" {
		t.Error(code, text)
	}
}

func TestAFailedAssertIsExplained(t *testing.T) {
	s := newSpace(t, "mkdir .untildone")
	code, text := s.Run(`python3 -c "def f(): return 'Hello Ana'
assert f() == 'Hello, Ana!', 'greets'"`, 0, true)
	if code != 1 {
		t.Error(code)
	}
	has(t, text, "ACTUAL VALUE: f() is 'Hello Ana'", "EXPECTED VALUE: 'Hello, Ana!'", "DIFFERENCE: ")
	has(t, read(t, s.at(".untildone/reached")), "<string>\t2")
	if s.probe == "" || strings.HasPrefix(s.probe, s.Root) {
		t.Error(s.probe)
	}
	// Somebody changed it: it is written again.
	os.WriteFile(s.probe+"/sitecustomize.py", []byte("raise SystemExit(9)"), 0o666)
	if code, _ := s.Run("python3 -c 'print(1)'", 0, true); code != 0 {
		t.Error(code)
	}
	t.Setenv("HOME", "/dev/null")
	t.Setenv("XDG_CACHE_HOME", "")
	s.probe = ""
	_, text = s.Run(`python3 -c "x = 1; assert x == 2"`, 0, true)
	has(t, text, "ACTUAL VALUE: x is 1")
	os.RemoveAll(s.probe)
}

func TestCommandsHaveAUTF8Locale(t *testing.T) {
	s := newSpace(t, ":")
	for _, c := range [][4]string{{"", "", "", "C.UTF-8"}, {"", "", "C", "C.UTF-8"}, {"", "POSIX", "en_US.UTF-8", "C.UTF-8"}, {"C", "", "", ""}, {"", "", "en_US.UTF-8", ""}, {"", "de_DE", "C", "de_DE"}} {
		t.Setenv("LC_ALL", c[0])
		t.Setenv("LC_CTYPE", c[1])
		t.Setenv("LANG", c[2])
		want := c[3]
		if runtime.GOOS == "darwin" && want == "C.UTF-8" {
			want = "UTF-8"
		}
		if _, got := s.Run("echo $LC_CTYPE 2>/dev/null", 0, false); !strings.HasSuffix(got, want) || want == "" && got != "" {
			t.Errorf("%q: %q", c, got)
		}
	}
}

// TestNoCommandOutlastsTheRun: with two seconds of the run left a command has two seconds, whatever its own limit is. When the
// limit is behind (the last look at the end), it has its own time again.
func TestNoCommandOutlastsTheRun(t *testing.T) {
	s := newSpace(t, ":")
	left := 2.0
	s.Left = func() float64 { return left }
	started := time.Now()
	if code, text := s.Prove("sleep 60", 300, false); code == 0 || time.Since(started) > 20*time.Second || !strings.Contains(text, "[stopped after ") {
		t.Errorf("exit %d after %v: %s", code, time.Since(started), text)
	}
	if code, text := s.Run("sleep 60", 0, false); code == 0 || time.Since(started) > 40*time.Second {
		t.Errorf("a command of the model: exit %d after %v: %s", code, time.Since(started), text)
	}
	for _, now := range []float64{-5, 1e9} { // a quick look after the limit is whole
		left = now
		if code, text := s.Run("sleep 3 && echo whole", 30, false); code != 0 || text != "whole" {
			t.Errorf("with %v s left: exit %d: %s", now, code, text)
		}
	}
	left, started = -5, time.Now()
	if code, _ := s.Prove("sleep 60", 300, false); code == 0 || time.Since(started) > AfterTheLimit*time.Second+10*time.Second {
		t.Errorf("after the limit: exit %d after %v", code, time.Since(started))
	}
}

func TestACommandInACopyEndsWithTheRun(t *testing.T) {
	s := newSpace(t, "echo 1 > a")
	s.Left = func() float64 { return 1 }
	twin := must(s.Twin(s.at(".untildone/twin")))
	if code, out := twin.Run("sleep 6", 5, false); code != TimedOut || !strings.Contains(out, "stopped after 1s") {
		t.Error(code, out)
	}
}

func TestAnExitCodeOfTheProgramIsNoLimit(t *testing.T) {
	s := newSpace(t, "")
	if code, out := s.Run("echo a; exit 124", 5, false); code != 124 || out != "a" {
		t.Errorf("%d %q", code, out)
	}
}

// A full disk was waited out for a minute and a half at each command, also when the time of the run was over.
func TestTheWaitForRoomEndsWithTheRun(t *testing.T) {
	s, ends := New(t.TempDir(), nil, 60), time.Now().Add(1500*time.Millisecond)
	s.Left = func() float64 { return time.Until(ends).Seconds() }
	s.OnChild = func(pid int) error {
		if pid == 0 {
			return nil
		}
		return syscall.ENOSPC
	}
	code, text := s.Run("true", 0, false)
	if late := time.Since(ends); code != NotStarted || !strings.Contains(text, "No space left") || late > 3*time.Second {
		t.Errorf("%d %q, %v after the end", code, text, late)
	}
}

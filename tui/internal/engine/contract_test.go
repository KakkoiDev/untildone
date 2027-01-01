package engine

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"

	"github.com/KakkoiDev/untildone/tui/e2e/fakemodel"
)

// These tests run the real command: $UNTILDONE_BIN when it is set, else the program of this clone.

var programDir string

var program = sync.OnceValues(func() (string, error) {
	dir, err := os.MkdirTemp("", "untildone-contract-")
	programDir = dir
	if err != nil {
		return "", err
	}
	bin := filepath.Join(dir, "untildone")
	out, err := exec.Command("go", "build", "-o", bin, "../../../cmd/untildone").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%w: %s", err, out)
	}
	return bin, nil
})

func real(t testing.TB) *Local {
	t.Helper()
	bin := os.Getenv("UNTILDONE_BIN")
	if bin == "" {
		var err error
		if bin, err = program(); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("UNTILDONE_BIN", bin)
	return local(t)
}

func model(t testing.TB, l *Local) *fakemodel.Model {
	t.Helper()
	m := fakemodel.New()
	if err := m.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Stop)
	if err := l.Save(Settings{URL: m.URL(), Hours: 1}); err != nil {
		t.Fatal(err)
	}
	return m
}

func until(t testing.TB, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(90 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("did not happen in time: %s", what)
}

// only is the single task in line.
func only(t testing.TB, l *Local) Task {
	t.Helper()
	list, err := l.Tasks()
	if err != nil || len(list) != 1 {
		t.Fatal(list, err)
	}
	return list[0]
}

func stopAtTheEnd(t testing.TB, l *Local) {
	t.Cleanup(func() {
		if err := l.StopQueue(); err != nil {
			t.Error(err)
		}
	})
}

const oneStep = "# Say hello\n\nIn a text file.\n\n## Steps\n- [ ] Write hello.txt with the word hello\n  check: `grep -q hello hello.txt`\n"

func TestRealVersion(t *testing.T) {
	if v, err := real(t).Version(); err != nil || !strings.HasPrefix(v, "untildone ") {
		t.Fatal(v, err)
	}
}

func TestRealLine(t *testing.T) {
	l := real(t)
	dir, err := filepath.EvalSymlinks(t.TempDir()) // on a Mac /var is a link, and the engine names the real folder
	if err != nil {
		t.Fatal(err)
	}
	path, err := l.SaveTask(oneStep, filepath.Join(dir, "new", "project"))
	if err != nil {
		t.Fatal(err)
	}
	goals := []string{path, "it's \"quoted\" $HOME `ls` \\n", "two\nlines", "-v is an option to explain", "--first", "日本語で書く"}
	for i, goal := range goals {
		if id, err := l.Add(goal, dir, i == 2); err != nil || id != i+1 {
			t.Fatalf("%q: %d %v", goal, id, err)
		}
	}
	list, err := l.Tasks()
	if err != nil || len(list) != len(goals) {
		t.Fatal(list, err)
	}
	for i, task := range list {
		if task.Source != goals[i] || task.Dir != dir || task.Status != Waiting || task.First != (i == 2) || task.Project.Exists {
			t.Errorf("%+v", task)
		}
	}
	if list[0].Goal != "Say hello" || list[2].Goal != "two" {
		t.Errorf("%q %q", list[0].Goal, list[2].Goal)
	}
	order := func() string {
		out := ""
		list, _ := l.Tasks()
		for _, t := range Line(list) {
			out += strconv.Itoa(t.ID)
		}
		return out
	}
	for _, c := range [][3]string{{"5", "first", "512346"}, {"5", "down", "152346"}, {"1", "last", "523461"}, {"1", "up", "523416"}, {"1", "first", "152346"}, {"5", "last", "123465"}, {"5", "up", "123456"}} {
		id, _ := strconv.Atoi(c[0])
		if err := l.Move(id, c[1]); err != nil || order() != c[2] {
			t.Errorf("%v: %s %v", c, order(), err)
		}
	}
	if err := l.Move(9, "first"); err == nil || !strings.Contains(err.Error(), "there is no task 9") {
		t.Error(err)
	}
	if l.Remove(2) != nil {
		t.Error("remove")
	}
	if err := l.Remove(2); err == nil || !strings.Contains(err.Error(), "not in line any more") {
		t.Error(err)
	}
	if list, _ = l.Tasks(); len(list) != 5 {
		t.Error(len(list))
	}
	file := write(t, filepath.Join(dir, "file"), "x")
	for _, c := range [][3]string{{"", dir, "what you want"}, {"x", "", "project folder"}, {"x", "~", "home folder"}, {"x", l.home + "/", "home folder"}, {"x", "/", "home folder"},
		{"x", file, "is a file"}, {"nothing.md", dir, "does not exist"}, {"a\x00b", dir, "NUL"}, {strings.Repeat("long ", 1<<20), dir, "too long"}} {
		if _, err := l.Add(c[0], c[1], false); err == nil || !strings.Contains(err.Error(), c[2]) {
			t.Errorf("%.20q in %q: %v", c[0], c[1], err)
		}
	}
	link := filepath.Join(dir, "link")
	_ = os.Symlink(l.home, link)
	if _, err := l.Add("x", link, false); err == nil {
		t.Error("a link to the home folder is the home folder")
	}
	deep := filepath.Join(dir, strings.Repeat("d", 200), strings.Repeat("e", 60))
	if _, err := l.SaveTask(oneStep, deep); err == nil || !strings.Contains(err.Error(), "too long") {
		t.Error(err)
	}
}

func TestSaveTaskNeverOverwrites(t *testing.T) {
	l, dir := local(t), t.TempDir()
	write(t, filepath.Join(dir, "TASK.md"), "mine")
	for _, c := range [][2]string{{"a\n", "TASK-2.md"}, {"a", "TASK-2.md"}, {"b\n", "TASK-3.md"}, {"a\n", "TASK-2.md"}} {
		path, err := l.SaveTask(c[0], dir)
		if err != nil || filepath.Base(path) != c[1] {
			t.Fatal(c, path, err)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "TASK.md")); string(data) != "mine" {
		t.Error("overwritten")
	}
	for _, c := range [][2]string{{" \n", dir}, {"x", "~"}, {"x", ""}} {
		if _, err := l.SaveTask(c[0], c[1]); err == nil {
			t.Error(c)
		}
	}
	if path, err := l.SaveTask("x", "~/project"); err != nil || path != filepath.Join(l.home, "project", "TASK.md") {
		t.Error(path, err)
	}
}

func TestRealCheck(t *testing.T) {
	l, dir := real(t), t.TempDir()
	write(t, filepath.Join(dir, "there.txt"), "x")
	got, err := l.Check(context.Background(), `# Goal
## Steps
- [ ] Good one
  check: `+"`grep -q a new.txt`"+`
- [ ] Passes already
  second line
  check: test -e there.txt
- [ ] No check
- [ ] Cannot run
  check: nosuchcommand --x
- [ ] Weak
  check: test -s other.txt
- [ ] Changes something
  check: touch made.txt; false
`, dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := range got { // the bash 3.2 of a Mac names no line
		got[i].Problem = strings.Replace(got[i].Problem, "bash: line 1: ", "bash: ", 1)
	}
	want := []CheckResult{{"Good one", "grep -q a new.txt", ""}, {"Passes already", "test -e there.txt", "it already passes, before any work"}, {"No check", "", ""},
		{"Cannot run", "nosuchcommand --x", "it cannot run: bash: nosuchcommand: command not found"}, {"Weak", "test -s other.txt", ""},
		{"Changes something", "touch made.txt; false", "it changes files; a check may only look at or run the result"}}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	missing := filepath.Join(dir, "not", "yet")
	if got, err = l.Check(context.Background(), oneStep, missing); err != nil || len(got) != 1 || got[0].Problem != "" {
		t.Error(got, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "not")); err == nil {
		t.Error("a check made the folder")
	}
	if got, err = l.Check(context.Background(), "just a goal", dir); err != nil || len(got) != 0 {
		t.Error(got, err)
	}
	if _, err = l.Check(context.Background(), "\n", dir); err == nil {
		t.Error("an empty task")
	}
}

func TestCheckOutput(t *testing.T) {
	got := checksIn("note: there is no goal\n1. a\n   check: x\n   PROBLEM: it cannot run: one\n2 more\n\nthree\n2. b\n   no check: the model will propose one\n2 steps, 1 with a problem\n")
	if len(got) != 2 || got[0] != (CheckResult{"a", "x", "it cannot run: one\n2 more\nthree"}) || got[1] != (CheckResult{Step: "b"}) {
		t.Errorf("%q", got)
	}
	if got = checksIn("1. a\n   check: x\n   PROBLEM: it cannot run\n1 step, 1 with a problem\n"); len(got) != 1 || got[0].Problem != "it cannot run" {
		t.Errorf("%q", got)
	}
}

// Trying a check can cost files that nobody can put back. The command says so, and the screen called such a check as it should be.
func TestACheckThatDestroysFilesHasAProblem(t *testing.T) {
	l, dir := real(t), t.TempDir()
	write(t, filepath.Join(dir, "dist", "app.js"), "made\n")
	got, err := l.Check(context.Background(), "# G\n## Steps\n- [ ] Build\n  check: rm -rf dist; grep -q a b.txt\n- [ ] Next\n  check: grep -q a c.txt\n", dir)
	if err != nil || len(got) != 2 || !strings.Contains(got[0].Problem, "could not be put back: dist") || got[1].Problem != "" {
		t.Errorf("%q, %v", got, err)
	}
	got = checksIn("1. a\n   check: x\n   note: it changed or removed what could not be put back: big\n   PROBLEM: it cannot run: one\ntwo\n2. b\n2 steps, 1 with a problem\n")
	if want := "it changed or removed what could not be put back: big\nit cannot run: one\ntwo"; len(got) != 2 || got[0].Problem != want {
		t.Errorf("%q", got)
	}
}

func TestCancelledCheckEndsWhatItStarted(t *testing.T) {
	l, dir := real(t), t.TempDir()
	ctx, stop := context.WithCancel(context.Background())
	mark := filepath.Join(l.home, "pid")
	go func() {
		for i := 0; i < 1000 && len(small(mark)) == 0; i++ {
			time.Sleep(20 * time.Millisecond)
		}
		stop()
	}()
	_, err := l.Check(ctx, "# G\n## Steps\n- [ ] a\n  check: echo $$ > "+mark+"; sleep 50\n", dir)
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	pid := pidIn(mark)
	until(t, "the end of the check", func() bool { return pid > 0 && !living(pid) })
}

func TestRealDraft(t *testing.T) {
	l := real(t)
	m := model(t, l)
	dir := filepath.Join(t.TempDir(), "not", "there")
	text, err := l.Draft(context.Background(), "- write hello.txt with a greeting", dir)
	if err != nil || !strings.HasPrefix(text, "# - write hello.txt with a greeting") || !strings.Contains(text, "## Steps") || strings.Contains(text, "<!--") { // the person reads it in the editor
		t.Fatal(text, err)
	}
	if _, err := os.Stat(filepath.Dir(dir)); err == nil {
		t.Error("a draft made the folder")
	}
	if _, err := l.Draft(context.Background(), " ", dir); err == nil {
		t.Error("a draft of nothing")
	}
	m.Set(fakemodel.Hold)
	ctx, stop := context.WithTimeout(context.Background(), 2*time.Second)
	defer stop()
	started := time.Now()
	if _, err := l.Draft(ctx, "x", dir); !errors.Is(err, context.DeadlineExceeded) || time.Since(started) > 8*time.Second {
		t.Error(err, time.Since(started))
	}
	m.Stop()
	if _, err := l.Draft(context.Background(), "x", dir); err == nil || !strings.Contains(err.Error(), "no model server at "+m.URL()) {
		t.Error(err)
	}
	if left, _ := filepath.Glob(filepath.Join(os.TempDir(), "untildone-tui-*")); len(left) > 0 {
		t.Error("left behind:", left)
	}
}

func TestProbe(t *testing.T) {
	l := local(t)
	m := model(t, l)
	if s := l.Probe(context.Background(), m.URL()+"/"); !s.Up || !slices.Equal(s.Models, m.Names) || s.Error != "" {
		t.Errorf("%+v", s)
	}
	if s := l.Probe(context.Background(), strings.TrimSuffix(m.URL(), "/v1")); s.Up || !strings.Contains(s.Error, "ends in /v1") {
		t.Errorf("%+v", s)
	}
	m.Stop()
	if s := l.Probe(context.Background(), m.URL()); s.Up || !strings.Contains(s.Error, "Is it started?") {
		t.Errorf("%+v", s)
	}
	if s := l.Probe(context.Background(), "what is this"); s.Up || !strings.Contains(s.Error, "is not a server address") {
		t.Errorf("%+v", s)
	}
}

func TestRealQueueFromStartToEnd(t *testing.T) {
	l, dir := real(t), t.TempDir()
	m := model(t, l)
	if err := l.StartQueue(); err == nil || !strings.Contains(err.Error(), "nothing is waiting") {
		t.Fatal(err)
	}
	if err := l.StopQueue(); err != nil {
		t.Fatal("nothing to stop is fine:", err)
	}
	path, err := l.SaveTask(oneStep, dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = l.Add(path, dir, false); err != nil {
		t.Fatal(err)
	}
	m.Set(fakemodel.Hold)
	if err := l.StartQueue(); err != nil {
		t.Fatal(err)
	}
	stopAtTheEnd(t, l)
	if !l.QueueRunning() || l.StartQueue() != nil {
		t.Fatal("not running")
	}
	until(t, "waiting for the model", func() bool { return only(t, l).Project.Now == "waiting for the model's answer" })
	task := only(t, l)
	if p := task.Project; task.Status != Running || !p.Alive || p.Status != "running" || p.Steps[0].Status != "active" || p.Steps[0].Check != "grep -q hello hello.txt" || p.Steps[0].CheckFrom != "user" {
		t.Errorf("%+v", task)
	}
	if err := l.Remove(1); err == nil || !strings.Contains(err.Error(), "Stop the queue first") {
		t.Error(err)
	}

	if err := l.StopQueue(); err != nil {
		t.Fatal(err)
	}
	if task = only(t, l); l.QueueRunning() || task.Status != Waiting || task.Project.Alive || task.Project.Status != "interrupted" {
		t.Errorf("after the stop: %+v", task)
	}
	m.Set(fakemodel.Good)
	if err := l.StartQueue(); err != nil {
		t.Fatal(err)
	}
	until(t, "the end of the line", func() bool { return !l.QueueRunning() })
	task = only(t, l)
	if p := task.Project; task.Status != Finished || task.Result != "done, every check passed" || p.Status != "done" || p.Steps[0].Status != "done" || p.Ended.Before(p.Created) || p.Alive || p.Model != m.Names[0] {
		t.Errorf("%+v", task)
	}
	if report := l.Report(dir); !strings.HasPrefix(report, "SUCCESS: every check passes.\ndone: 1/1 steps") || steppedIn(t, report) != task.Project.Rescues {
		t.Errorf("%d rescues\n%s", task.Project.Rescues, report)
	}
	events, _, err := l.Events(dir, 0)
	if err != nil {
		t.Fatal(err)
	}
	texts := ""
	for _, e := range events {
		texts += e.Text + "\n"
	}
	for _, want := range []string{"The work starts with the model fake-small.", "The work was stopped.", "Step 1 is done: its check passes.", "The work is over: every step is done."} {
		if !strings.Contains(texts, want) {
			t.Errorf("%q is missing in\n%s", want, texts)
		}
	}
	talk, _, err := l.Exchanges(dir, 0)
	if err != nil || len(talk) == 0 || talk[0].New[0].Role != "system" || talk[len(talk)-1].Reply == "" {
		t.Errorf("%+v %v", talk, err)
	}
	info, err := os.Stat(l.logPath())
	if err != nil || info.Mode().Perm() != 0o600 || !strings.Contains(l.logSince(0), "1/1 tasks finished") {
		t.Errorf("%v %v\n%s", info, err, l.logSince(0))
	}
	if err := l.StartQueue(); err == nil {
		t.Error("everything is finished, so there is nothing to start")
	}
}

// A test binary with this set is a screen: it starts the queue and waits to be killed.
func TestMain(m *testing.M) {
	if os.Getenv("ENGINE_TEST_SCREEN") != "" {
		if err := NewLocal("", nil).StartQueue(); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		fmt.Println("started")
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	code := m.Run()
	if programDir != "" {
		_ = os.RemoveAll(programDir)
	}
	os.Exit(code)
}

func TestRunnerOutlivesTheScreenAndItsTerminal(t *testing.T) {
	l, dir := real(t), t.TempDir()
	m := model(t, l)
	m.Set(fakemodel.Hold)
	path, _ := l.SaveTask(oneStep, dir)
	if _, err := l.Add(path, dir, false); err != nil {
		t.Fatal(err)
	}
	screen := exec.Command(os.Args[0])
	screen.Env = append(os.Environ(), "ENGINE_TEST_SCREEN=1")
	terminal, err := pty.Start(screen) // a session of its own, with this terminal
	if err != nil {
		t.Fatal(err)
	}
	stopAtTheEnd(t, l)
	buf := make([]byte, 4096)
	n, _ := terminal.Read(buf)
	if !strings.Contains(string(buf[:n]), "started") {
		t.Fatalf("%s", buf[:n])
	}
	until(t, "a working task", func() bool { return only(t, l).Project.Alive })
	runner := pidIn(l.runningPath())
	if runner > 0 {
		if group, err := syscall.Getpgid(runner); err != nil || group != runner {
			t.Error("the runner is in the group", group, "of somebody else", err)
		}
		for _, fd := range []string{"0", "1", "2"} {
			if to, err := os.Readlink(fmt.Sprintf("/proc/%d/fd/%s", runner, fd)); err == nil && (strings.Contains(to, "pts") || strings.Contains(to, "tty")) {
				t.Error("it holds the terminal:", to)
			}
		}
	}
	_ = syscall.Kill(-screen.Process.Pid, syscall.SIGHUP)
	_ = terminal.Close()
	_ = screen.Process.Kill()
	_ = screen.Wait()
	time.Sleep(500 * time.Millisecond)
	if !l.QueueRunning() {
		t.Fatal("the queue died with the screen")
	}
	m.Set(fakemodel.Good)
	until(t, "the end of the line", func() bool { return !l.QueueRunning() })
	if task := only(t, l); task.Status != Finished {
		t.Errorf("%+v", task)
	}
}

func TestKilledRunner(t *testing.T) {
	l, dir := real(t), t.TempDir()
	m := model(t, l)
	m.Set(fakemodel.Hold)
	if _, err := l.Add("write x.txt", dir, false); err != nil {
		t.Fatal(err)
	}
	if err := l.StartQueue(); err != nil {
		t.Fatal(err)
	}
	stopAtTheEnd(t, l)
	runner := 0
	until(t, "the process number of the runner", func() bool { // it has the lock a moment before it writes the number
		runner = pidIn(l.runningPath())
		return runner != 0
	})
	until(t, "a working task", func() bool { return only(t, l).Project.Alive })
	group, _ := exec.Command("pgrep", "-g", fmt.Sprint(runner)).Output()
	_ = syscall.Kill(runner, syscall.SIGKILL)
	until(t, "the end of the runner", func() bool { return !l.QueueRunning() })
	if task := only(t, l); task.Status != Running {
		t.Errorf("the task itself still works: %+v", task)
	}
	if err := l.StartQueue(); err == nil || !strings.Contains(err.Error(), "still being worked on") {
		t.Error("a second worker in the folder of the first:", err)
	}
	for _, pid := range strings.Fields(string(group)) {
		var n int
		_, _ = fmt.Sscan(pid, &n)
		_ = syscall.Kill(n, syscall.SIGTERM)
	}
	until(t, "a task that waits again", func() bool { return only(t, l).Status == Waiting })
}

// script makes a command that stands for another engine.
func script(t *testing.T, text string) *Local {
	t.Helper()
	path := write(t, filepath.Join(t.TempDir(), "my untildone"), "#!/bin/sh\n"+text)
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("UNTILDONE_BIN", path)
	return local(t)
}

func TestCommandThatIsMissingOldOrBroken(t *testing.T) {
	expect := func(err error, words string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), words) {
			t.Errorf("%v\ndoes not say %q", err, words)
		}
	}
	all := func(l *Local, words string) {
		t.Helper()
		dir := t.TempDir()
		_, err := l.Version()
		expect(err, words)
		_, err = l.Add("x", dir, false)
		expect(err, words)
		_, err = l.Draft(context.Background(), "x", dir)
		expect(err, words)
		_, err = l.Check(context.Background(), oneStep, dir)
		expect(err, words)
		queueOf(t, l, map[string]any{"id": 1, "task": "x", "dir": dir, "status": "waiting"})
		expect(l.Remove(1), words)
		expect(l.StartQueue(), words)
	}
	t.Setenv("UNTILDONE_BIN", "")
	path := os.Getenv("PATH")
	t.Setenv("PATH", t.TempDir())
	all(local(t), "go install github.com")
	t.Setenv("PATH", path)
	t.Setenv("UNTILDONE_BIN", "/nowhere/untildone --x")
	all(local(t), "UNTILDONE_BIN is not there")
	t.Setenv("UNTILDONE_BIN", "'")
	all(local(t), "cannot be understood")
	all(script(t, "echo 'usage: untildone' >&2; echo \"untildone: error: argument cmd: invalid choice: 'x'\" >&2; exit 2"), "Update it with")
	all(script(t, "printf 'Traceback (most recent call last):\\n  File\\nModuleNotFoundError: No module named x\\n'; exit 1"), "ModuleNotFoundError")
	all(script(t, "exit 7"), "exit code 7")
	all(script(t, "echo '\033[31mIt is broken\033[0m'; exit 3"), "It is broken")

	_, err := script(t, "echo 'usage: untildone' >&2; exit 2").Version()
	expect(err, "too old for this screen. Update it with: go install")
	_, err = script(t, "echo hello").Version()
	expect(err, "this is not untildone")
	if v, err := script(t, "echo untildone 9.1").Version(); v != "untildone 9.1" || err != nil {
		t.Error("a path with a space in it", v, err)
	}
	t.Setenv("UNTILDONE_BIN", "")
	t.Setenv("PATH", "/usr/bin:/bin")
	l := local(t)
	_ = os.Chmod(write(t, filepath.Join(l.home, ".local/bin/untildone"), "#!/bin/sh\necho untildone 1.0\n"), 0o755)
	if v, err := l.Version(); v != "untildone 1.0" {
		t.Error("in ~/.local/bin", v, err)
	}
}

func TestStopOfAnOldEngine(t *testing.T) {
	l := script(t, "echo \"untildone queue: error: argument action: invalid choice: 'stop' (choose from add, run, remove)\" >&2; exit 2")
	lock, err := os.Create(write(t, l.runningPath(), ""))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	if !l.QueueRunning() {
		t.Fatal("the lock was not seen")
	}
	if err := l.StopQueue(); err == nil || !strings.Contains(err.Error(), "Update it with") {
		t.Error(err)
	}
}

// Whoever starts while the screen looks must get the lock at the first try.
func TestLookingDoesNotDisturb(t *testing.T) {
	l := local(t)
	path := write(t, l.runningPath(), "")
	end := make(chan bool)
	for range 4 {
		go func() {
			for {
				select {
				case <-end:
					return
				default:
					l.QueueRunning()
				}
			}
		}()
	}
	defer close(end)
	for i := range 3000 {
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			t.Fatal("the screen had the lock, try", i)
		}
		file.Close()
	}
}

func TestQueueNames(t *testing.T) {
	for path, want := range map[string]string{"/a/queue.json": "/a/queue.running", "/a/queue": "/a/queue.running", "/a/.queue": "/a/.queue.running", "/a.b/q.x.json": "/a.b/q.x.running"} {
		t.Setenv("UNTILDONE_QUEUE", path)
		if got := NewLocal("", nil).runningPath(); got != want {
			t.Error(path, got)
		}
	}
}

package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/supervisor"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The test program is untildone, too: everything it starts (the worker, the runs of the queue) has the same environment.
func TestMain(m *testing.M) {
	if os.Getenv("TEST_AS_PROGRAM") != "" {
		os.Exit(Main(os.Args[1:]))
	}
	os.Exit(m.Run())
}

// project is a folder, a home of its own and the program.
type project struct {
	*testing.T
	base, root string
}

func newProject(t *testing.T) *project {
	base := resolve(t.TempDir())
	p := &project{t, base, filepath.Join(base, "ws")}
	for _, name := range []string{"ws", "home"} {
		if err := os.Mkdir(filepath.Join(base, name), 0o777); err != nil {
			t.Fatal(err)
		}
	}
	p.put("a.txt", "a\n")
	return p
}

func (p *project) put(name, text string) {
	p.Helper()
	path := filepath.Join(p.root, name)
	os.MkdirAll(filepath.Dir(path), 0o777)
	if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
		p.Fatal(err)
	}
}

func (p *project) text(name string) string {
	data, _ := os.ReadFile(filepath.Join(p.root, name))
	return string(data)
}

func (p *project) command(args ...string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], args...)
	cmd.Dir = p.root
	cmd.Env = append(os.Environ(), "TEST_AS_PROGRAM=1", "TZ=UTC", "HOME="+filepath.Join(p.base, "home"), "UNTILDONE_QUEUE="+filepath.Join(p.base, "line/queue.json"),
		"UNTILDONE_URL=http://127.0.0.1:9/v1", "UNTILDONE_MODEL=", "UNTILDONE_API_KEY=")
	return cmd
}

// says runs a command to its end and compares the exit code.
func (p *project) says(code int, args ...string) string {
	p.Helper()
	var out bytes.Buffer
	cmd := p.command(args...)
	cmd.Stdout, cmd.Stderr = &out, &out
	late := time.AfterFunc(time.Minute, func() { cmd.Process.Kill() })
	defer late.Stop()
	cmd.Run()
	if got := cmd.ProcessState.ExitCode(); got != code {
		p.Fatalf("%q: exit code %d, want %d\n%s", args, got, code, out.String())
	}
	return out.String()
}

func (p *project) until(what func() bool) {
	p.Helper()
	for range 600 {
		if what() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	p.Fatal("it did not happen")
}

// model is a server that answers each request with what script says; "" is a model it does not have.
func model(t *testing.T, script func(n int) string) (url string, count func() int) {
	var mu sync.Mutex
	n := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/props":
			io.WriteString(w, `{"default_generation_settings": {"n_ctx": 8192}}`)
		case r.Method == "GET":
			io.WriteString(w, `{"data": [{"id": "tiny"}]}`)
		default:
			io.Copy(io.Discard, r.Body)
			mu.Lock()
			k := n
			n++
			mu.Unlock()
			said := script(k)
			if said == "" {
				http.NotFound(w, r)
				return
			}
			fmt.Fprintf(w, "data: {\"choices\": [{\"delta\": {\"content\": %s}, \"finish_reason\": \"stop\"}]}\n\ndata: [DONE]\n\n", py.Dumps(said, true))
		}
	}))
	t.Cleanup(server.Close)
	return server.URL + "/v1", func() int { mu.Lock(); defer mu.Unlock(); return n }
}

const write = `{"thought": "", "tool": "write_file", "path": "out.txt", "content": "ok\n"}`

func always(text string) func(int) string { return func(int) string { return text } }

func slowly(d time.Duration) func(int) string {
	return func(int) string { time.Sleep(d); return write }
}

// testdata/project was shown by the Python version.
func TestReportAndLogAsPythonShowsThem(t *testing.T) {
	var want map[string]string
	data, err := os.ReadFile("testdata/records.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	p := newProject(t)
	p.root = filepath.Join(p.root, "p")
	if err := os.CopyFS(p.root, os.DirFS("testdata/project")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(p.root, "records"), filepath.Join(p.root, ".untildone")); err != nil {
		t.Fatal(err)
	}
	for command, text := range want {
		if command == "markdown" {
			steps := []*task.Step{{Text: "a\n b", Check: "x `y`"}, {Text: "c"}}
			if got := markdown("  Title\n\n more  \n", steps); got != text {
				t.Errorf("%q, want %q", got, text)
			}
			continue
		}
		if got := p.says(0, strings.Fields(command)...); got != text {
			t.Errorf("%s:\n%s\nwant:\n%s", command, got, text)
		}
	}
}

func TestRunToTheEndAndTheRecords(t *testing.T) {
	p := newProject(t)
	url, count := model(t, always(write))
	out := p.says(0, "run", "make out.txt", "--check", "grep -q ok out.txt", "--url", url)
	if out != "done: 1/1 steps, 1 turns, model tiny\n  [x] 1. make out.txt  attempts 1, turns 1\n" || p.text(".untildone/report.txt") != out || count() != 1 {
		t.Errorf("%q, %d requests", out, count())
	}
	if out := p.says(0, "run", "--quiet", "--url", url); out != "" { // nothing left to do
		t.Errorf("%q", out)
	}
	p.says(0, "run", "make out.txt", "--check", "grep -q ok a.txt out.txt", "--url", url) // another check is another task
	if old, _ := filepath.Glob(filepath.Join(p.root, ".untildone/previous-*/state.json")); len(old) != 1 {
		t.Error(old)
	}
}

func TestWhatCannotRunIsSaidAtOnce(t *testing.T) {
	p := newProject(t)
	url, _ := model(t, always(""))
	p.put("empty.md", "\n")
	for want, args := range map[string][]string{
		"NIGHT.md does not exist":                        {"run", "NIGHT.md"},
		"empty.md is empty":                              {"run", "empty.md"},
		"nothing to continue here; give a task":          {"run"},
		"refusing to work in your home folder or /: the": {"run", "x", "--dir", "../home"},
		"model 'no' is not on this server. It has: tiny": {"run", "x", "--url", url, "--model", "no"},
		"no model server at http://127.0.0.1:9/v1":       {"draft", "x"},
		"nothere.md does not exist":                      {"queue", "add", "nothere.md"},
		"refusing to work in your home folder or /: use": {"queue", "add", "x", "--dir", "/"},
	} {
		if args[0] == "run" && len(args) == 1 {
			os.RemoveAll(filepath.Join(p.root, ".untildone"))
		}
		if out := p.says(3, args...); !strings.Contains(out, want) {
			t.Errorf("%q: %q", args, out)
		}
	}
	if out := p.says(2, "run", "x", "--hours", "0.0002"); !strings.Contains(out, "No model server answers at http://127.0.0.1:9/v1") {
		t.Error(out)
	}
}

// Python changed the records first and looked for another run afterwards.
func TestASecondRunLeavesTheFirstAlone(t *testing.T) {
	p := newProject(t)
	store, _ := task.Open(p.root)
	if err := store.Create("first", []task.Item{{Text: "a", Check: "false"}}, []string{}, task.Config{}); err != nil {
		t.Fatal(err)
	}
	lock, err := supervisor.Lock(store)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	before := p.text(".untildone/state.json")
	if out := p.says(3, "run", "second", "--check", "false"); !strings.HasPrefix(out, "already running in this folder") {
		t.Error(out)
	}
	if p.text(".untildone/state.json") != before {
		t.Error("the state has changed")
	}
}

func TestTheTerminalMayGoAway(t *testing.T) {
	p := newProject(t)
	url, _ := model(t, slowly(300*time.Millisecond))
	p.says(0, "queue", "add", "make out.txt", "--check", "grep -q ok out.txt")
	p.says(0, "queue", "add", "make out.txt again", "--check", "grep -q ok out.txt a.txt")
	cmd := p.command("queue", "run", "--url", url)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pipe.Read(make([]byte, 10))
	pipe.Close()
	syscall.Kill(-cmd.Process.Pid, syscall.SIGHUP)
	if err := cmd.Wait(); err != nil {
		t.Error(err)
	}
	if out := p.says(0, "queue"); !strings.HasPrefix(out, "2/2 tasks finished") {
		t.Error(out)
	}
}

func TestStoppingTheQueueFromElsewhere(t *testing.T) {
	p := newProject(t)
	url, count := model(t, slowly(500*time.Millisecond))
	p.says(0, "queue", "stop") // nothing runs
	p.says(0, "queue", "add", "make out.txt", "--check", "grep -q ok out.txt")
	cmd := p.command("queue", "run", "--url", url, "--quiet")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p.until(func() bool { return count() > 0 })
	if out := p.says(3, "queue", "run"); !strings.HasPrefix(out, "this queue is already running") {
		t.Error(out)
	}
	p.says(0, "queue", "stop")
	if cmd.Wait(); cmd.ProcessState.ExitCode() != 130 {
		t.Error(cmd.ProcessState)
	}
	if out := p.says(0, "queue"); !strings.Contains(out, "waiting") {
		t.Error(out)
	}
	p.says(0, "queue", "run", "--url", url, "--quiet")
}

func TestATaskThatCannotRunIsLeftAfterThreeTimes(t *testing.T) {
	p := newProject(t)
	p.put("gone/TASK.md", "x\n## Steps\n- a\n  check: `true`\n")
	p.says(0, "queue", "add", "gone/TASK.md")
	os.Remove(filepath.Join(p.root, "gone/TASK.md"))
	if out := p.says(1, "queue", "run"); !strings.Contains(out, "[!] 1.") || !strings.Contains(out, "could not run (exit 3), 3 times back in line") {
		t.Error(out)
	}
	p.says(0, "queue", "remove", "1")
	p.says(1, "queue", "remove", "1")
}

// A goal may look like an option. And a word among the options made every task fail with 2, "out of time", again and again without a pause.
func TestStrangeWordsInTheQueue(t *testing.T) {
	p := newProject(t)
	url, _ := model(t, always(write))
	p.says(0, "queue", "add", "--check", "grep -q ok out.txt", "--", "-make out.txt")
	for _, wrong := range [][]string{{"word"}, {"--check", "x"}, {"--dir", "x"}, {"--sliec", "2"}} {
		p.says(2, append([]string{"queue", "run", "--url", url}, wrong...)...)
	}
	if out := p.says(0, "queue", "run", "--url", url); !strings.Contains(out, "[x] 1. -make out.txt") {
		t.Error(out)
	}
}

// Exit 2 means that the time is up. When it comes early, there is another limit, which more rounds do not change.
func TestATaskThatStopsBeforeItsTimeDoesNotGoRoundForEver(t *testing.T) {
	p := newProject(t)
	url, _ := model(t, always(`{"thought": "", "tool": "run", "command": "true"}`))
	p.says(0, "queue", "add", "make out.txt", "--check", "grep -q ok out.txt")
	if out := p.says(1, "queue", "run", "--url", url, "--attempts", "1", "--turns", "1"); !strings.Contains(out, "not finished: it stopped before its time (exit 2), 3 times back in line") {
		t.Error(out)
	}
}

func TestTheQueueWaitsForARunThatIsStillAtWork(t *testing.T) {
	p := newProject(t)
	url, _ := model(t, always(write))
	p.says(0, "queue", "add", "make out.txt", "--check", "grep -q ok out.txt")
	store, _ := task.Open(p.root)
	lock, err := supervisor.Lock(store)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(2*time.Second, func() { lock.Close() })
	if out := p.says(0, "queue", "run", "--url", url); !strings.Contains(out, "another run still works in "+p.root) {
		t.Error(out)
	}
}

func TestADamagedQueueIsLeftAlone(t *testing.T) {
	p := newProject(t)
	p.says(0, "queue", "add", "x")
	p.put("../line/queue.json", `[{"id": 1, "task": "x", `)
	for _, args := range [][]string{{"queue"}, {"queue", "add", "y"}, {"queue", "remove", "1"}, {"queue", "run"}} {
		if out := p.says(3, args...); !strings.Contains(out, "queue.json") {
			t.Errorf("%q: %q", args, out)
		}
	}
	if text := p.text("../line/queue.json"); text != `[{"id": 1, "task": "x", ` {
		t.Error(text)
	}
}

// Python left the state at "running".
func TestTheTimeEndsWhileThereIsNoServer(t *testing.T) {
	p := newProject(t)
	p.says(2, "run", "x", "--check", "false", "--hours", "0.0002")
	if out := p.says(0, "status"); !strings.HasPrefix(out, "incomplete: 0/1") {
		t.Error(out)
	}
	if out := p.says(0, "log", "--last", "1"); !strings.Contains(out, " end status=incomplete ") {
		t.Error(out)
	}
}

func TestAKeyIsForItsOwnerOnly(t *testing.T) {
	p := newProject(t)
	url, _ := model(t, always(write))
	cmd := p.command("run", "make out.txt", "--check", "grep -q ok out.txt", "--url", url)
	cmd.Env = append(cmd.Env, "UNTILDONE_API_KEY=secret")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	info, err := os.Stat(filepath.Join(p.root, ".untildone/state.json"))
	if err != nil || info.Mode().Perm() != 0o600 || !strings.Contains(p.text(".untildone/state.json"), "secret") {
		t.Error(info.Mode(), err)
	}
}

func TestCheckFindsWhatWouldGoWrongAtNight(t *testing.T) {
	p := newProject(t)
	p.put("TASK.md", "Goal\n## Steps\n- a\n  check: `test -s a.txt`\n- b\n  check: `grep -q 'x out.txt`\n- c\n  check: `grepp x`\n- d\n- e\n  check: `test -f e.txt`\n- f\n  check: `grep -q ok out.txt`\n")
	out := p.says(1, "check")
	for _, words := range []string{"already passes", "unexpected EOF", "command not found", "the model will propose one", "ok, but weak", "ok: it runs, and fails now as it should", "6 steps, 3 with a problem"} {
		if !strings.Contains(out, words) {
			t.Errorf("%q is missing in\n%s", words, out)
		}
	}
	p.says(3, "check", "nothere.md")
	p.says(0, "draft", "--out", "new.md")
	p.says(3, "draft", "--out", "new.md")
	if out := p.says(0, "check", "new.md"); !strings.Contains(out, "2 steps, ready to run") {
		t.Error(out)
	}
}

func TestSame(t *testing.T) {
	old := &task.State{Goal: "g", Steps: []*task.Step{{Text: "a", Check: "x", CheckFrom: "user"}, {Text: "b", Check: "y", CheckFrom: "model"}}}
	for _, c := range []struct {
		old   *task.State
		goal  string
		steps []task.Item
		want  bool
	}{
		{nil, "g", nil, false}, {old, "g", nil, true}, {old, "h", nil, false}, {old, "g", []task.Item{{Text: "a", Check: "x"}, {Text: "b"}}, true},
		{old, "g", []task.Item{{Text: "a", Check: "x"}, {Text: "b", Check: "y"}}, false}, {old, "g", []task.Item{{Text: "a", Check: "x"}}, false},
	} {
		if got := same(c.old, c.goal, c.steps); got != c.want {
			t.Errorf("%q %v: %v", c.goal, c.steps, got)
		}
	}
}

func TestTheAssignment(t *testing.T) {
	root := resolve(t.TempDir())
	t.Chdir(root)
	os.WriteFile("T.md", []byte("goal\r\n## Steps\r\n- a\r\n- b\r\n  check: `x`\r\n- c\r\n"), 0o666)
	goal, steps, protect, wrong := assignment(&Args{Task: "T.md", Check: "last", Protect: []string{"*.py"}}, root)
	if goal != "goal" || wrong != "" || !reflect.DeepEqual(steps, []task.Item{{Text: "a"}, {Text: "b", Check: "x"}, {Text: "c", Check: "last"}}) || !reflect.DeepEqual(protect, []string{"*.py", "T.md"}) {
		t.Errorf("%q %q %q %q", goal, steps, protect, wrong)
	}
	if _, _, protect, _ = assignment(&Args{Task: "T.md"}, filepath.Join(root, "sub")); len(protect) != 0 {
		t.Error(protect)
	}
	if goal, steps, _, _ = assignment(&Args{Task: "Write a haiku.md", Check: "c"}, root); goal != "Write a haiku.md" || steps[0] != (task.Item{Text: goal, Check: "c"}) {
		t.Error(goal, steps)
	}
}

func TestResolve(t *testing.T) {
	root := resolve(t.TempDir())
	os.Mkdir(filepath.Join(root, "real"), 0o777)
	os.Symlink("real", filepath.Join(root, "link"))
	if got := resolve(filepath.Join(root, "link/new/../deep/er")); got != filepath.Join(root, "real/deep/er") {
		t.Error(got)
	}
}

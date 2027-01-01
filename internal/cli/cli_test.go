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
	"regexp"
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
		if os.Getenv("UNTILDONE_TEST_SETTINGS") != "" {
			forTests = "yes"
		}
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
	journal := p.text(".untildone/journal.jsonl") // what did happen: without it a failure on another machine says nothing
	p.Fatalf("it did not happen; the journal ends:\n%s", journal[max(0, len(journal)-2500):])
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
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			k := n
			n++
			mu.Unlock()
			said := script(k)
			if said == "" {
				http.NotFound(w, r)
				return
			}
			if said == write && bytes.Contains(body, []byte("You write one file")) { // asked for the file at once (the rule straight-to-file)
				said = "```\nok\n```"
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

// testdata/records.json: what the first version (in Python) showed of testdata/project; the report since then begins with a verdict (P160).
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
		if command == "status" { // the first version left out the options that a command of the report needs
			text = regexp.MustCompile(`(?m)(untildone rework.*)$`).ReplaceAllString(text, "$1 --url u")
		}
		text = strings.Replace(text, "1 worker restart;", "1 restart after a crash or a freeze;", 1) // people do not know what a worker is
		if got := p.says(0, strings.Fields(command)...); got != text {
			t.Errorf("%s:\n%s\nwant:\n%s", command, got, text)
		}
	}
}

func TestRunToTheEndAndTheRecords(t *testing.T) {
	p := newProject(t)
	url, count := model(t, always(write))
	out := p.says(0, "run", "make out.txt", "--check", "grep -q ok out.txt", "--url", url)
	if out != "SUCCESS: every check passes.\ndone: 1/1 steps, 1 turn, model tiny\n  [x] 1. make out.txt  attempts 1, turns 1\n  new files: out.txt\n\n"+
		"WHAT WAS TESTED\n  Step 1: this passes: grep -q ok out.txt\n  Nothing else was tried. If something that matters to you is missing here, say it: untildone rework \"...\" --url "+url+"\n" || p.text(".untildone/report.txt") != out || count() != 1 {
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
		"a.txt is a file. --dir takes":                   {"queue", "add", "x", "--dir", "a.txt"},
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

// The folder was made writable and the model worked in it.
func TestAFolderThatThePersonMadeReadOnlyStaysSo(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root may write everywhere")
	}
	p := newProject(t)
	if err := os.Chmod(p.root, 0o555); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(p.root, 0o755)
	if out := p.says(3, "run", "make out.txt", "--check", "test -f out.txt"); !strings.Contains(out, "it has to be allowed to write there") {
		t.Error(out)
	}
	if info, err := os.Stat(p.root); err != nil || info.Mode().Perm() != 0o555 {
		t.Error("the rights of the folder have changed:", info.Mode(), err)
	}
}

// The report said "the model made nothing" when the file could not be written.
func TestTheReportNamesAReadOnlyFile(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root may write everywhere")
	}
	p := newProject(t)
	p.put("out.txt", "old\n")
	p.put("made/x", "")
	for name, mode := range map[string]os.FileMode{"out.txt": 0o444, "made": 0o555} {
		if err := os.Chmod(filepath.Join(p.root, name), mode); err != nil {
			t.Fatal(err)
		}
	}
	defer os.Chmod(filepath.Join(p.root, "made"), 0o755)
	store, _ := task.Open(p.root)
	if err := store.Create("g", []task.Item{{Text: "Change out.txt and write made/new.txt.", Check: "grep -q ok out.txt"}}, []string{}, task.Config{}); err != nil {
		t.Fatal(err)
	}
	if out := report(store, false); !strings.Contains(out, "read-only, so nothing could be written there: out.txt, made/.") {
		t.Error(out)
	}
}

func TestTheReportSaysThatAProgramIsNotInstalled(t *testing.T) {
	step := &task.Step{ID: 1, Text: "a", Status: "settled", Turns: 30, Check: "nosuchpython9 a.py | grep -q hi", LastCheck: "bash: nosuchpython9: command not found"}
	said := func() string { return strings.Join(wentWrong(&task.State{Steps: []*task.Step{step}}, nil), "\n") }
	if !strings.Contains(said(), "nosuchpython9 is not installed on this computer") {
		t.Error(said())
	}
	step.Check, step.LastCheck = "bash run.sh", "bash: line 3: ech: command not found" // a mistake in the script of the model
	if strings.Contains(said(), "is not installed") {
		t.Error(said())
	}
}

func TestAProjectFolderThatIsALinkToNothingIsSaidToBeOne(t *testing.T) {
	p := newProject(t)
	link := filepath.Join(p.base, "link")
	if err := os.Symlink(filepath.Join(p.base, "gone"), link); err != nil {
		t.Fatal(err)
	}
	if out := p.says(3, "run", "x", "--dir", link); !strings.Contains(out, "gone, which is not there") {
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

// Killed between the old record and the new one, the folder had none: the next run began anew, without what the person had asked for with rework,
// and ended as SUCCESS.
func TestTheRecordStaysUntilTheNewOneTakesItsPlace(t *testing.T) {
	p := newProject(t)
	store, _ := task.Open(p.root)
	if err := store.Create("first", []task.Item{{Text: "a", Check: "false"}}, []string{}, task.Config{}); err != nil {
		t.Fatal(err)
	}
	store.Log("turn")
	before := p.text(".untildone/state.json")
	back, err := setAside(store)
	if err != nil {
		t.Fatal(err)
	}
	kept, _ := filepath.Glob(filepath.Join(p.root, ".untildone/previous-*/*"))
	if p.text(".untildone/state.json") != before || len(kept) != 2 {
		t.Error("the folder has no record now, or the copy of it is not whole:", kept)
	}
	back()
	kept, _ = filepath.Glob(filepath.Join(p.root, ".untildone/previous-*"))
	if p.text(".untildone/state.json") != before || len(store.Journal()) != 1 || len(kept) != 0 {
		t.Error("not as before:", kept)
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
	url, count := model(t, slowly(2*time.Second)) // the second runner waits half a second for the lock: then the first must still be at work
	p.says(0, "queue", "stop")                    // nothing runs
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
	if out := p.says(1, "queue", "run"); !strings.Contains(out, "[!] 1.") || !strings.Contains(out, "could not run (exit 3): ") || !strings.Contains(out, "gone/TASK.md does not exist") || !strings.Contains(out, "3 times back in line") {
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
	os.Remove(filepath.Join(p.base, "line/queue.last")) // nothing to go back to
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

func TestADamagedQueueComesBack(t *testing.T) {
	p := newProject(t)
	p.says(0, "queue", "add", "x")
	p.put("../line/queue.json", "[")
	if out := p.says(0, "queue", "add", "y"); !strings.Contains(out, "was damaged. It is kept as queue.damaged-") || !strings.Contains(out, "task 2 is in line") {
		t.Error(out)
	}
	if out := p.says(0, "queue"); !strings.HasPrefix(out, "0/2 tasks finished\n") {
		t.Error(out)
	}
}

func TestADraftForAnotherFolderLeavesThisOneAlone(t *testing.T) {
	p := newProject(t)
	p.put("TASK.md", "mine\n")
	p.put("there/b.txt", "b\n")
	p.says(0, "draft", "--dir", "there")
	if p.text("TASK.md") != "mine\n" || p.text("there/TASK.md") != blank {
		t.Error(p.text("TASK.md"), p.text("there/TASK.md"))
	}
	p.put("there/TASK.md", "old\n")
	p.says(3, "draft", "--dir", "there")
	p.says(0, "draft", "--dir", "there", "--out", "a.txt") // a.txt is in this folder only
	p.says(3, "draft")
	if p.text("TASK.md") != "mine\n" || p.text("there/TASK.md") != "old\n" || p.text("a.txt") != "a\n" || p.text("there/a.txt") != blank {
		t.Error("the wrong file was written")
	}
	p.says(0, "draft", "--dir", "there", "--force")
	if p.text("TASK.md") != "mine\n" || p.text("there/TASK.md") != blank {
		t.Error("the wrong file was replaced")
	}
}

// Python left the state at "running".
func TestTheTimeEndsWhileThereIsNoServer(t *testing.T) {
	p := newProject(t)
	p.says(2, "run", "x", "--check", "false", "--hours", "0.0002")
	if out := p.says(0, "status"); !(strings.HasPrefix(out, "FAILED: the time you allowed (--hours) ran out") && strings.Contains(out, "\nincomplete: 0/1")) {
		t.Error(out)
	}
	if out := p.says(0, "log", "--last", "1"); !strings.Contains(out, " end status=incomplete ") {
		t.Error(out)
	}
}

// An older version kept the key in state.json. The next run takes it out, also of the records it puts aside.
func TestTheKeyOfAnOlderVersionGoes(t *testing.T) {
	for _, goal := range []string{"make out.txt", "another task"} {
		p := newProject(t)
		url, _ := model(t, always(write))
		p.says(0, "run", "make out.txt", "--check", "grep -q ok out.txt", "--url", url)
		old := strings.Replace(p.text(".untildone/state.json"), `"api_key": ""`, `"api_key": "sk-from-long-ago"`, 1)
		if !strings.Contains(old, "long-ago") {
			t.Fatal(old)
		}
		p.put(".untildone/state.json", old)
		p.says(0, "run", goal, "--check", "grep -q ok out.txt", "--url", url)
		if out, _ := exec.Command("grep", "-rl", "long-ago", p.root).Output(); len(out) != 0 {
			t.Errorf("%s: %s", goal, out)
		}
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
		t.Errorf("%q %+v %q %q", goal, steps, protect, wrong)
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

// clocked is a run with a clock that the test can set, and its worker.
func (p *project) clocked(args ...string) (cmd *exec.Cmd, set func(seconds string), worker func() int) {
	file := filepath.Join(p.base, "clock")
	cmd = p.command(append([]string{"run", "make out.txt", "--check", "grep -q ok out.txt"}, args...)...)
	cmd.Env = append(cmd.Env, fmt.Sprintf(`UNTILDONE_TEST_SETTINGS={"grace": 1, "poll": 0.2, "clock": %q}`, file))
	if err := cmd.Start(); err != nil {
		p.Fatal(err)
	}
	p.Cleanup(func() { cmd.Process.Kill(); cmd.Wait() })
	return cmd, func(seconds string) { os.WriteFile(file, []byte(seconds), 0o666) }, func() int {
		pid, _ := task.ReadObject(filepath.Join(p.root, ".untildone/heartbeat.json")).Get("pid").(int64)
		return int(pid)
	}
}

func TestAClockThatJumps(t *testing.T) {
	for _, jump := range []string{"864000", "-864000"} {
		p := newProject(t)
		url, count := model(t, func(n int) string {
			if n < 4 {
				time.Sleep(700 * time.Millisecond)
				return `{"thought": "", "tool": "run", "command": "sleep 0.5"}`
			}
			return write
		})
		cmd, set, _ := p.clocked("--url", url, "--hours", "0.1")
		p.until(func() bool { return count() == 2 })
		set(jump)
		cmd.Wait()
		if code := cmd.ProcessState.ExitCode(); code != 0 || strings.Contains(p.text(".untildone/journal.jsonl"), "worker_restart") {
			t.Errorf("%s: exit code %d\n%s", jump, code, p.text(".untildone/journal.jsonl"))
		}
	}
}

func TestAClockThatJumpsBackHidesNothing(t *testing.T) {
	p := newProject(t)
	url, count := model(t, func(int) string {
		time.Sleep(300 * time.Millisecond)
		return `{"thought": "", "tool": "list_files", "path": "."}`
	})
	cmd, set, worker := p.clocked("--url", url, "--hours", "0.006", "--first-token-seconds", "2") // 21.6 s; the promise is at most 7 s
	began := time.Now()
	// A second request, so that the worker's last word is the short promise of a request and not the long one of its start.
	// Not a word of the journal: what the worker writes there before its first request changes with its rules.
	p.until(func() bool { return worker() != 0 && count() >= 2 })
	set("-864000")
	frozen := worker()
	syscall.Kill(frozen, syscall.SIGSTOP)
	p.until(func() bool { return strings.Contains(p.text(".untildone/journal.jsonl"), "no sign of life") })
	if err := cmd.Wait(); cmd.ProcessState.ExitCode() != 2 || time.Since(began) > 50*time.Second {
		t.Error(err, time.Since(began))
	}
}

// A paused container, or a virtual machine in a laptop that was closed: nobody is late.
func TestStandingStillTogetherIsNotFrozen(t *testing.T) {
	p := newProject(t)
	url, count := model(t, func(n int) string { time.Sleep(time.Second); return write })
	cmd, _, worker := p.clocked("--url", url, "--first-token-seconds", "3")
	p.until(func() bool { return count() == 1 })
	keeper, busy := cmd.Process.Pid, worker()
	syscall.Kill(busy, syscall.SIGSTOP)
	syscall.Kill(keeper, syscall.SIGSTOP)
	time.Sleep(20 * time.Second)
	syscall.Kill(keeper, syscall.SIGCONT)
	time.Sleep(500 * time.Millisecond)
	syscall.Kill(busy, syscall.SIGCONT)
	cmd.Wait()
	if journal := p.text(".untildone/journal.jsonl"); cmd.ProcessState.ExitCode() != 0 || strings.Contains(journal, "worker_restart") {
		t.Error(cmd.ProcessState, journal)
	}
}

func TestOnlyTheTicksOfTheBeginningCount(t *testing.T) {
	steps := []task.Item{{Text: "a", Ticked: true}, {Text: "b"}, {Text: "c", Check: "x", Ticked: true}}
	store, err := task.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store.Create("g", steps, nil, task.Config{})
	if s := store.State.Steps; s[0].Status != "done" || s[0].CheckFrom != "none" || s[1].Status != "todo" || s[2].Status != "todo" || s[2].CheckFrom != "user" {
		t.Errorf("%+v %+v %+v", s[0], s[1], s[2])
	}
	if note := lateTicks(store.State, steps); note != "" {
		t.Error(note)
	}
	later := []task.Item{{Text: "a"}, {Text: "b", Ticked: true}, {Text: "c", Check: "x"}}
	if note := lateTicks(store.State, later); !same(store.State, "g", later) || !strings.Contains(note, "The tick of step 1, 2 was changed") {
		t.Error(note)
	}
	store.State.Steps[1].Status = "done"
	if note := lateTicks(store.State, []task.Item{steps[0], {Text: "b", Ticked: true}, steps[2]}); note != "" {
		t.Error(note)
	}
}

// A rewritten README takes its headings along: the help must not point to one that is gone.
func TestTheLinksOfTheHelpLeadSomewhere(t *testing.T) {
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	there := map[string]bool{"readme": true} // of the page itself
	for line := range strings.Lines(string(readme)) {
		if title, is := strings.CutPrefix(line, "## "); is {
			there[strings.ReplaceAll(regexp.MustCompile(`[^a-z0-9 -]`).ReplaceAllString(strings.ToLower(strings.TrimSpace(title)), ""), " ", "-")] = true
		}
	}
	files, _ := filepath.Glob("help/*.txt")
	if len(files) < 8 {
		t.Fatal(files)
	}
	for _, file := range files {
		text, _ := os.ReadFile(file)
		for _, link := range regexp.MustCompile(`untildone#([a-z0-9-]+)`).FindAllStringSubmatch(string(text), -1) {
			if !there[link[1]] {
				t.Errorf("%s: README.md has no #%s", file, link[1])
			}
		}
	}
}

// "~/my shop/TASK.md" has to stand between quotes for its space, and then the shell leaves the ~ there.
func TestATaskInTheHomeFolderBetweenQuotesIsNoGoal(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if _, wrong := goalOf("~/my shop/TASK.md", ""); !strings.Contains(wrong, "does not exist") {
		t.Error(wrong)
	}
	os.Mkdir(filepath.Join(home, "my shop"), 0o777)
	os.WriteFile(filepath.Join(home, "my shop", "TASK.md"), []byte("x"), 0o666)
	if _, wrong := goalOf("~/my shop/TASK.md", ""); !strings.HasSuffix(wrong, "'"+home+"/my shop/TASK.md'") {
		t.Error(wrong)
	}
	if file, wrong := goalOf("write what ~/notes has to say into a.md", ""); file || wrong != "" {
		t.Error(wrong)
	}
}

// An empty task file is said to be empty by every command that reads one, with what to type next.
func TestAnEmptyTaskFileIsNotTakenIn(t *testing.T) {
	p := newProject(t)
	p.put("empty.md", "\n")
	for _, args := range [][]string{{"run", "empty.md"}, {"check", "empty.md"}, {"queue", "add", "empty.md"}} {
		if out := p.says(3, args...); !strings.Contains(out, `empty.md is empty. Write into it what you want, or: untildone draft "what you want" --out empty.md --force`) {
			t.Errorf("%q: %q", args, out)
		}
	}
	if out := p.says(0, "queue"); !strings.Contains(out, "0/0") {
		t.Error(out)
	}
}

// TASK typed for TASK.md would be worked on as a goal of one word, for hours.
func TestAFileNameWithoutItsEndingIsNoGoal(t *testing.T) {
	p := newProject(t)
	p.put("TASK.md", "# x\n\n## Steps\n- [ ] y\n  check: `false`\n")
	for _, args := range [][]string{{"run", "TASK"}, {"run", "TASK", "--dry-run"}, {"queue", "add", "TASK"}} {
		if out := p.says(3, args...); !strings.Contains(out, "there is no file TASK. Did you mean: TASK.md") {
			t.Errorf("%q: %q", args, out)
		}
	}
}

// A mistake in a settings file names the command that was typed.
func TestASettingsMistakeNamesTheCommand(t *testing.T) {
	p := newProject(t)
	p.put("untildone.conf", "mdel = x\n")
	for _, command := range []string{"run", "draft", "plan"} {
		args := []string{command}
		if command == "plan" {
			args = append(args, "--answers", "a.txt")
		}
		if out := p.says(2, args...); !strings.HasPrefix(out, "untildone "+command+": ") || !strings.Contains(out, "More: untildone "+command+" --help") {
			t.Errorf("%q: %q", command, out)
		}
	}
}

// An empty `check:` is said, and two backquotes are no check that passes.
func TestAnEmptyCheckIsSaid(t *testing.T) {
	p := newProject(t)
	p.put("t.md", "# G\n\n## Steps\n- [ ] one\n  check:\n- [ ] two\n  check: ``\n- [ ] three\n  check: `false`\n")
	out := p.says(1, "check", "t.md")
	for _, want := range []string{"1. one\n   PROBLEM: its line `check:` names no command", "2. two\n   PROBLEM: its line `check:`", "3 steps, 2 with a problem"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q lacks %q", out, want)
		}
	}
	if out := p.says(0, "run", "t.md", "--dry-run"); !strings.Contains(out, "the line `check:` of step 1, 2 names no command") {
		t.Errorf("%q", out)
	}
}

// A folder with the name of the task file does not send the person in a circle.
func TestAFolderCalledTaskFile(t *testing.T) {
	p := newProject(t)
	os.Mkdir(filepath.Join(p.root, "TASK.md"), 0o777)
	for _, args := range [][]string{{"check"}, {"run", "TASK.md"}, {"check", "--dir", "TASK.md"}} {
		if out := p.says(3, args...); !strings.Contains(out, "TASK.md is a folder, not a file") && !strings.Contains(out, "a folder, not a file") {
			t.Errorf("%q: %q", args, out)
		}
	}
}

// What would be dropped without a word is refused.
func TestAWordThatWouldBeDropped(t *testing.T) {
	p := newProject(t)
	for want, args := range map[string][]string{
		"--check is given twice": {"run", "x", "--check", "true", "--check", "false", "--dry-run"},
		"GOAL is empty":          {"draft", ""},
	} {
		if out := p.says(2, args...); !strings.Contains(out, want) {
			t.Errorf("%q: %q", args, out)
		}
	}
	p.says(0, "run", "x", "--check", "false", "--check", "false", "--dry-run")
	out := p.says(0, "run", "x", "--dir", "new", "--effort", "3", "--attempts", "2", "--dry-run")
	for _, want := range []string{"not there yet", "tries   3 for one step", "at most 2 attempts"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q lacks %q", out, want)
		}
	}
}

// A run says which folder it made and which model it took: a typo and a 19 GB model are seen at once.
func TestARunSaysWhatItChose(t *testing.T) {
	p := newProject(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/props":
			io.WriteString(w, `{"default_generation_settings": {"n_ctx": 8192}}`)
		case r.Method == "GET":
			io.WriteString(w, `{"data": [{"id": "huge"}, {"id": "tiny"}]}`)
		default:
			said := write
			if body, _ := io.ReadAll(r.Body); bytes.Contains(body, []byte("You write one file")) {
				said = "```\nok\n```"
			}
			fmt.Fprintf(w, "data: {\"choices\": [{\"delta\": {\"content\": %s}, \"finish_reason\": \"stop\"}]}\n\ndata: [DONE]\n\n", py.Dumps(said, true))
		}
	}))
	defer server.Close()
	out := p.says(0, "run", "make out.txt", "--check", "grep -q ok out.txt", "--url", server.URL+"/v1", "--dir", "new")
	for _, want := range []string{"made the folder " + filepath.Join(p.root, "new"), "taking huge, the first of the server (it has: huge, tiny). Another one: --model"} {
		if !strings.Contains(out, want) {
			t.Errorf("%q lacks %q", out, want)
		}
	}
}

// Damaged records are said to be damaged, and are kept.
func TestDamagedRecordsAreSaid(t *testing.T) {
	p := newProject(t)
	p.put(".untildone/state.json", `{"status":`)
	for _, c := range []struct {
		code int
		args []string
	}{{1, []string{"status"}}, {3, []string{"run"}}, {3, []string{"rework"}}} {
		if out := p.says(c.code, c.args...); !strings.Contains(out, "state.json cannot be read") {
			t.Errorf("%q: %q", c.args, out)
		}
	}
	p.says(2, "run", "x", "--check", "false", "--hours", "0.0002")
	if kept, _ := filepath.Glob(filepath.Join(p.root, ".untildone/state.json.damaged*")); len(kept) != 1 {
		t.Error(kept)
	}
}

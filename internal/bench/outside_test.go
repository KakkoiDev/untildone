package bench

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
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// These tests start the real program and look at what it prints and leaves behind. The model is a server that does what a test says.

var program string

func TestMain(m *testing.M) {
	temp, err := os.MkdirTemp("", "bench-test-")
	if err == nil {
		program = filepath.Join(temp, "untildone")
		var out []byte
		if out, err = exec.Command("go", "build", "-o", program, "../../cmd/untildone").CombinedOutput(); err != nil {
			err = fmt.Errorf("%w: %s", err, out)
		}
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(temp)
	os.Exit(code)
}

// bed is a folder with a home of its own, and a model server.
type bed struct {
	*testing.T
	base, home, dir, url string
	env                  []string

	mu      sync.Mutex
	act     func(model, step string) string // the shell command for this step; "" is nonsense, "done" the word done
	delay   time.Duration
	asked   int
	waiting atomic.Int32 // requests that came, answered or not
	models  []string
	away    bool
	key     string // the server wants it
	serve   func()
}

func newBed(t *testing.T) *bed {
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b := &bed{T: t, base: base, home: filepath.Join(base, "home-of-zoe"), dir: filepath.Join(base, "private-place"), models: []string{"good", "liar"}}
	for _, dir := range []string{b.home, b.dir} {
		if err := os.Mkdir(dir, 0o777); err != nil {
			t.Fatal(err)
		}
	}
	b.act = func(model, step string) string {
		if model == "liar" {
			return "echo wrong > out.txt"
		}
		return "echo right > out.txt"
	}
	server := httptest.NewUnstartedServer(b)
	b.url = "http://" + server.Listener.Addr().String() + "/v1"
	b.serve = sync.OnceFunc(server.Start) // with the first command: until then a test may change everything without the lock
	t.Cleanup(func() { b.endAll(); b.serve(); server.CloseClientConnections(); server.Close() })
	return b
}

var stepLine = regexp.MustCompile(`YOUR STEP NOW \(\d+\)\n(.*)`)

func (b *bed) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	away, models, delay := b.away, b.models, b.delay
	b.mu.Unlock()
	switch {
	case b.key != "" && r.Header.Get("Authorization") != "Bearer "+b.key:
		http.Error(w, "no key", 401)
	case away:
		http.Error(w, "away", 503)
	case r.URL.Path == "/props":
		io.WriteString(w, `{"default_generation_settings": {"n_ctx": 8192}}`)
	case r.URL.Path == "/v1/models":
		list := []map[string]string{}
		for _, m := range models {
			list = append(list, map[string]string{"id": m})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": list})
	case r.URL.Path != "/v1/chat/completions":
		http.NotFound(w, r)
	default:
		var body struct {
			Model     string
			MaxTokens int `json:"max_tokens"`
			Messages  []struct{ Content string }
		}
		json.NewDecoder(r.Body).Decode(&body)
		if !strings.Contains(strings.Join(models, " "), body.Model) {
			http.NotFound(w, r)
			return
		}
		b.waiting.Add(1)
		io.Copy(io.Discard, r.Body) // to its end, else it is not seen when the client goes
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return
		}
		b.mu.Lock()
		b.asked++
		said, command, found := "?", "", stepLine.FindStringSubmatch(body.Messages[min(1, len(body.Messages)-1)].Content)
		if found != nil {
			command = b.act(body.Model, found[1])
		}
		b.mu.Unlock()
		if found != nil {
			switch command {
			case "":
			case "done":
				said = `{"thought": "It is all done.", "tool": "done"}`
			default:
				data, _ := json.Marshal(map[string]string{"thought": "", "tool": "run", "command": command})
				said = string(data)
			}
		}
		data, _ := json.Marshal(said)
		fmt.Fprintf(w, "data: {\"choices\": [{\"delta\": {\"content\": %s}, \"finish_reason\": \"stop\"}]}\n\ndata: [DONE]\n\n", data)
	}
}

func (b *bed) set(change func()) { b.mu.Lock(); defer b.mu.Unlock(); change() }

func (b *bed) put(name, text string) {
	b.Helper()
	path := filepath.Join(b.dir, name)
	os.MkdirAll(filepath.Dir(path), 0o777)
	if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
		b.Fatal(err)
	}
}

// simple is a case with a weak check in TASK.md, and a hidden one that knows better.
func (b *bed) simple(names ...string) {
	for _, name := range names {
		b.put("cases/"+name+"/TASK.md", "# Write a file\n\n## Steps\n- [ ] Write out.txt for "+name+"\n  check: `test -s out.txt`\n")
		b.put("cases/"+name+"/hidden-check.txt", "grep -qx right out.txt\n")
	}
}

func (b *bed) command(args ...string) *exec.Cmd {
	b.serve()
	cmd := exec.Command(program, append([]string{"bench"}, args...)...)
	cmd.Dir = b.dir
	for _, pair := range os.Environ() {
		if !strings.HasPrefix(pair, "UNTILDONE") && !strings.HasPrefix(pair, "XDG_") && !strings.HasPrefix(pair, "PWD=") && !strings.HasPrefix(pair, "HOME=") {
			cmd.Env = append(cmd.Env, pair)
		}
	}
	cmd.Env = append(cmd.Env, "HOME="+b.home, "PWD="+b.dir, "UNTILDONE_QUEUE="+filepath.Join(b.base, "queue.json"), "UNTILDONE_URL="+b.url,
		"UNTILDONE_WITHOUT=straight-to-file") // act is a command, not the content of a file
	cmd.Env = append(cmd.Env, b.env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd
}

// says runs a command to its end and compares the exit code.
func (b *bed) says(code int, args ...string) (out, messages string) {
	b.Helper()
	cmd := b.command(args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Start(); err != nil {
		b.Fatal(err)
	}
	late := time.AfterFunc(2*time.Minute, func() { cmd.Process.Kill() })
	defer late.Stop()
	cmd.Wait()
	if got := cmd.ProcessState.ExitCode(); got != code {
		b.Fatalf("%q: exit code %d, want %d\n%s\n%s", args, got, code, stdout.String(), stderr.String())
	}
	return stdout.String(), stderr.String()
}

func (b *bed) text(name string) string {
	data, _ := os.ReadFile(filepath.Join(b.dir, name))
	return string(data)
}

func (b *bed) rows() []Row {
	b.Helper()
	rows, _, err := readRows(filepath.Join(b.dir, "bench-results.jsonl"))
	if err != nil {
		b.Fatal(err)
	}
	return rows
}

func (b *bed) has(text string, wanted ...string) {
	b.Helper()
	for _, w := range wanted {
		if !strings.Contains(text, w) {
			b.Errorf("%q is missing in:\n%s", w, text)
		}
	}
}

func (b *bed) until(what func() bool) {
	b.Helper()
	for range 1200 {
		if what() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	b.Fatal("it did not happen")
}

// inWork are files in the work folder of the bench.
func (b *bed) inWork(pattern string) (found []string) {
	for _, cache := range []string{".cache", "Library/Caches"} {
		more, _ := filepath.Glob(filepath.Join(b.home, cache, "untildone", pattern))
		found = append(found, more...)
	}
	return found
}

// left are the runs that are still at work somewhere: process numbers of `untildone run`.
func (b *bed) left() (pids []int) {
	for _, note := range b.inWork("*/*.json") {
		var s sitting
		data, _ := os.ReadFile(note)
		if json.Unmarshal(data, &s) == nil && s.Pid > 0 && locked(filepath.Join(strings.TrimSuffix(note, ".json"), "project")) {
			pids = append(pids, s.Pid)
		}
	}
	return pids
}

// busy: a command runs in one of the projects, or has just ended.
func (b *bed) busy() bool {
	return slices.ContainsFunc(b.inWork("*/*/project"), func(project string) bool { return commandOf(project) != "" })
}

func (b *bed) endAll() {
	for range 400 {
		pids := b.left()
		if len(pids) == 0 {
			return
		}
		for _, pid := range pids {
			syscall.Kill(pid, syscall.SIGTERM)
		}
		time.Sleep(50 * time.Millisecond)
	}
	b.Error("a run is still at work")
}

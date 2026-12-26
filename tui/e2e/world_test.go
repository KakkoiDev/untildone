package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/tui/e2e/fakemodel"
)

var (
	built   = map[string]string{}
	buildMu sync.Mutex
	binDir  string
)

func TestMain(m *testing.M) {
	var err error
	if binDir, err = os.MkdirTemp("", "untildone-e2e-"); err != nil {
		panic(err)
	}
	code := m.Run()
	_ = os.RemoveAll(binDir)
	os.Exit(code)
}

// binary builds a program of this module once; with the race detector when the tests have it too.
func binary(t testing.TB, pkg string) string {
	t.Helper()
	return build(t, pkg, raceFlags...)
}

func build(t testing.TB, pkg string, flags ...string) string {
	t.Helper()
	buildMu.Lock()
	defer buildMu.Unlock()
	key := pkg + strings.Join(flags, "")
	if built[key] == "" {
		out := filepath.Join(binDir, strconv.Itoa(len(built)), filepath.Base(pkg))
		args := append(append([]string{"build"}, flags...), "-o", out, pkg)
		if text, err := exec.Command("go", args...).CombinedOutput(); err != nil {
			t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, text)
		}
		built[key] = out
	}
	return built[key]
}

// World is one person's machine: an empty home, a model server and the real untildone.
type World struct {
	t     testing.TB
	Home  string
	Queue string
	Model *fakemodel.Model
	Env   []string
}

func NewWorld(t testing.TB) *World {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	clone, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	w := &World{t: t, Home: home, Queue: filepath.Join(home, ".untildone", "queue.json"), Model: fakemodel.New()}
	if err := w.Model.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Model.Stop)
	engine := os.Getenv("E2E_ENGINE")
	if engine == "" {
		engine = "python3 -m untildone"
	}
	w.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH"), "LANG=C.UTF-8", "TERM=xterm-256color", "UNTILDONE_QUEUE=" + w.Queue,
		"UNTILDONE_BIN=" + engine, "PYTHONPATH=" + clone, "PYTHONDONTWRITEBYTECODE=1", "UNTILDONE_URL=" + w.Model.URL(), "TMPDIR=" + os.TempDir(), "GORACE=exitcode=0 log_path=" + filepath.Join(home, "race")}
	t.Cleanup(w.reap)
	t.Cleanup(w.races)
	return w
}

// Set changes one variable of the environment.
func (w *World) Set(name, value string) {
	env := []string{}
	for _, e := range w.Env {
		if !strings.HasPrefix(e, name+"=") {
			env = append(env, e)
		}
	}
	w.Env = append(env, name+"="+value)
}

// Folder makes a project folder in the home folder.
func (w *World) Folder(name string) string {
	dir := filepath.Join(w.Home, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		w.t.Fatal(err)
	}
	return dir
}

func (w *World) command(args ...string) *exec.Cmd {
	for _, e := range w.Env {
		if bin, ok := strings.CutPrefix(e, "UNTILDONE_BIN="); ok {
			args = append(strings.Fields(bin), args...)
		}
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env, cmd.Dir = w.Env, w.Home
	return cmd
}

// Engine runs untildone as a person would in another terminal.
func (w *World) Engine(args ...string) string {
	w.t.Helper()
	out, err := w.command(args...).CombinedOutput()
	if err != nil {
		w.t.Fatalf("untildone %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

type Row struct {
	ID                        int
	Task, Dir, Status, Result string
	Rounds                    int
	First                     bool
}

func (w *World) Rows() []Row {
	data, _ := os.ReadFile(w.Queue)
	var rows []Row
	_ = json.Unmarshal(data, &rows)
	return rows
}

// Wait polls something outside of the terminal.
func (w *World) Wait(what string, wait time.Duration, ok func() bool) {
	w.t.Helper()
	for end := time.Now().Add(wait); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if ok() {
			return
		}
	}
	w.t.Fatalf("after %s still not: %s\nqueue: %+v", wait, what, w.Rows())
}

func (w *World) Finished(n int) func() bool {
	return func() bool {
		done := 0
		for _, r := range w.Rows() {
			if r.Status == "finished" {
				done++
			}
		}
		return done >= n
	}
}

// Processes are those that work for this world: its home folder is in their environment. Without /proc, `ps` tells.
func (w *World) Processes() map[int]string {
	mark, found := "HOME="+w.Home, map[int]string{}
	if runtime.GOOS == "linux" {
		entries, _ := filepath.Glob("/proc/[0-9]*/environ")
		for _, path := range entries {
			env, err := os.ReadFile(path)
			if err != nil || !bytes.Contains(append(env, 0), []byte(mark+"\x00")) {
				continue
			}
			pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(path)))
			line, _ := os.ReadFile(filepath.Join(filepath.Dir(path), "cmdline"))
			found[pid] = string(bytes.ReplaceAll(line, []byte{0}, []byte(" ")))
		}
		return found
	}
	out, _ := exec.Command("ps", "-axEww", "-o", "pid=,command=").Output()
	for _, line := range strings.Split(string(out), "\n") {
		if pid, rest, ok := strings.Cut(strings.TrimSpace(line), " "); ok && strings.Contains(line, mark+" ") {
			n, _ := strconv.Atoi(pid)
			found[n] = rest
		}
	}
	return found
}

// Runners are the processes of `untildone queue run`.
func (w *World) Runners() (pids []int) {
	for pid, line := range w.Processes() {
		if strings.Contains(line, "queue run") {
			pids = append(pids, pid)
		}
	}
	return pids
}

// races fails the test for every data race the screen reported.
func (w *World) races() {
	logs, _ := filepath.Glob(filepath.Join(w.Home, "race.*"))
	for _, path := range logs {
		text, _ := os.ReadFile(path)
		for _, one := range strings.Split(string(text), "==================\n") {
			// Bubble Tea 2.4.1 itself: the size is written by its SIGWINCH handler and by RequestWindowSize, with the same value.
			if strings.Contains(one, "DATA RACE") && strings.Count(one, "bubbletea/v2.(*Program).checkResize()") < 2 {
				w.t.Error(one)
			}
		}
	}
}

func (w *World) reap() {
	if w.t.Failed() {
		w.t.Logf("queue: %+v", w.Rows())
		logs, _ := filepath.Glob(filepath.Join(filepath.Dir(w.Queue), "*.log"))
		for _, path := range logs {
			text, _ := os.ReadFile(path)
			w.t.Logf("%s:\n%s", path, text[max(0, len(text)-3000):])
		}
	}
	for range 20 { // the ones that were just being started, too
		left := w.Processes()
		if len(left) == 0 {
			return
		}
		for pid := range left {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
		time.Sleep(50 * time.Millisecond)
	}
	w.t.Logf("not killed: %v", w.Processes())
}

// throttle lets a process run only this part of the time, in slices of 100 ms, as a CPU quota does.
func throttle(pid int, share float64) (stop func()) {
	quit, gone := make(chan struct{}), make(chan struct{})
	on := time.Duration(share * float64(100*time.Millisecond))
	go func() {
		defer close(gone)
		for {
			_ = syscall.Kill(pid, syscall.SIGSTOP)
			time.Sleep(100*time.Millisecond - on)
			_ = syscall.Kill(pid, syscall.SIGCONT)
			select {
			case <-quit:
				return
			case <-time.After(on):
			}
		}
	}()
	return func() { close(quit); <-gone }
}

func write(t testing.TB, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func task(goal string, steps ...string) string {
	out := "# " + goal + "\n\n## Steps\n"
	for _, s := range steps {
		text, check, _ := strings.Cut(s, " :: ")
		out += fmt.Sprintf("- [ ] %s\n  check: `%s`\n", text, check)
	}
	return out
}

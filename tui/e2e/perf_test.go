package e2e

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The goals are for a small machine that does nothing else; the limits are generous, because CI machines are busy.
// Real numbers: go test ./e2e -run Speed -v

func speedBinary(t *testing.T) string {
	if raceFlags != nil {
		t.Skip("the race detector makes everything slow; run this without -race")
	}
	return binary(t, program)
}

func (w *World) row(id int, dir, status, result string) map[string]any {
	return map[string]any{"id": id, "task": fmt.Sprintf("Write page%d.txt with a greeting", id), "dir": dir, "check": "", "status": status,
		"rounds": 0, "errors": 0, "result": result, "first": false}
}

// Fill puts tasks in the queue file, each with a folder in which something has run, without running anything.
func (w *World) Fill(tasks, bigJournal int) {
	rows := []map[string]any{}
	for n := 1; n <= tasks; n++ {
		dir := w.Folder(fmt.Sprintf("many/p%03d", n))
		status, result := "finished", "done, every check passed"
		if n > tasks/2 {
			status, result = "waiting", ""
		}
		rows = append(rows, w.row(n, dir, status, result))
		w.state(dir, fmt.Sprintf("Write page%d.txt with a greeting", n), status == "finished")
	}
	data, _ := json.Marshal(rows)
	write(w.t, w.Queue, string(data))
	if bigJournal > 0 {
		w.journal(filepath.Join(w.Home, "many/p001/.untildone/journal.jsonl"), bigJournal)
	}
}

func (w *World) state(dir, goal string, done bool) {
	status, step, now := "interrupted", "todo", float64(time.Now().Unix())
	if done {
		status, step = "done", "done"
	}
	steps := []map[string]any{}
	for i := 1; i <= 4; i++ {
		steps = append(steps, map[string]any{"id": i, "text": fmt.Sprintf("Write part%d.txt", i), "check": fmt.Sprintf("grep -q hello part%d.txt", i), "check_from": "user",
			"status": step, "attempts": 1, "turns": 2, "last_check": "exit 0\n"})
	}
	data, _ := json.Marshal(map[string]any{"goal": goal, "created": now - 3600, "ended": now - 1800, "status": status, "model": "fake-small", "turns": 8, "steps": steps, "notes": []string{}})
	write(w.t, filepath.Join(dir, ".untildone/state.json"), string(data))
	write(w.t, filepath.Join(dir, ".untildone/journal.jsonl"), fmt.Sprintf("{\"t\": %.2f, \"event\": \"worker_start\", \"model\": \"fake-small\"}\n", now-3600))
}

func (w *World) journal(path string, size int) {
	f, err := os.Create(path)
	if err != nil {
		w.t.Fatal(err)
	}
	defer f.Close()
	out, now := bufio.NewWriterSize(f, 1<<20), float64(time.Now().Unix())-90000
	for n, wrote := 1, 0; wrote < size; n++ {
		k, _ := fmt.Fprintf(out, `{"t": %.2f, "event": "turn", "tool": "write_file", "call": "write_file part%d.txt", "ok": true, "changed": true, "check": false, "partial": false, "step": 1, "attempt": %d, "turn": %d, "s": 5.7, "first_s": 0.5, "tokens": 35, "prompt": 450, "cut": ""}`+"\n",
			now+float64(n)/10, n%9, n/8+1, n)
		wrote += k
	}
	if err := out.Flush(); err != nil {
		w.t.Fatal(err)
	}
}

// usage is what a process and the children it waited for have used: CPU time so far, memory now and at most.
func usage(t *testing.T, pid int) (cpu time.Duration, now, peak int) {
	t.Helper()
	if runtime.GOOS == "linux" {
		data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
		if err != nil {
			t.Fatal(err)
		}
		fields := strings.Fields(string(data[strings.LastIndexByte(string(data), ')')+2:]))
		ticks := 0
		for _, f := range fields[11:15] { // utime, stime and the same for children
			n, _ := strconv.Atoi(f)
			ticks += n
		}
		status, _ := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
		for _, line := range strings.Split(string(status), "\n") {
			if f := strings.Fields(line); len(f) == 3 && f[0] == "VmRSS:" {
				now, _ = strconv.Atoi(f[1])
			} else if len(f) == 3 && f[0] == "VmHWM:" {
				peak, _ = strconv.Atoi(f[1])
			}
		}
		return time.Duration(ticks) * 10 * time.Millisecond, now >> 10, peak >> 10
	}
	out, err := exec.Command("ps", "-o", "rss=,time=", "-p", strconv.Itoa(pid)).Output()
	f := strings.Fields(string(out))
	if err != nil || len(f) != 2 {
		t.Fatalf("ps: %v %q", err, out)
	}
	now, _ = strconv.Atoi(f[0])
	for _, part := range strings.Split(f[1], ":") { // 0:00.12
		n, _ := strconv.ParseFloat(part, 64)
		cpu = cpu*60 + time.Duration(n*float64(time.Second))
	}
	return cpu, now >> 10, now >> 10
}

// frame is the screen with its colours: a moved selection may change nothing else.
func (p *Term) frame() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.screen.Render()
}

// Answer is the time from a key to a screen that differs.
func (p *Term) Answer(key string) time.Duration {
	p.t.Helper()
	before := p.frame()
	start := time.Now()
	p.Send(keys[key])
	for {
		p.mu.Lock()
		changed := p.changed
		p.mu.Unlock()
		if p.frame() != before {
			return time.Since(start)
		}
		select {
		case <-changed:
		case <-time.After(patience):
			p.t.Fatalf("%q changed nothing:\n%s", key, p.Picture())
		}
	}
}

func middle(list []time.Duration) (median, worst time.Duration) {
	slices.Sort(list)
	return list[len(list)/2].Round(100 * time.Microsecond), list[len(list)-1].Round(100 * time.Microsecond)
}

func number(t *testing.T, what string, got, goal, limit any, bad bool) {
	t.Helper()
	line := fmt.Sprintf("NUMBER %-42s %-10v goal %v", what, got, goal)
	t.Log(line)
	if path := os.Getenv("E2E_NUMBERS"); path != "" {
		if f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			_, _ = fmt.Fprintln(f, line)
			_ = f.Close()
		}
	}
	if bad {
		t.Errorf("%s: %v, more than the limit %v", what, got, limit)
	}
}

func TestSpeedFirstScreen(t *testing.T) {
	bin := speedBinary(t)
	for _, tasks := range []int{0, 500} {
		w := NewWorld(t)
		if tasks > 0 {
			w.Fill(tasks, 0)
		}
		var times []time.Duration
		for range 10 {
			start := time.Now()
			p := Start(t, Options{Env: w.Env, Dir: w.Home}, bin, "ui")
			ready := func(s string) bool {
				return missing(s, []string{"Tasks"}) == "" && (tasks == 0 || strings.Contains(s, "page"))
			}
			times = append(times, p.Until("the tasks", patience, ready).Sub(start))
			p.Press("q")
			p.Exit(patience)
		}
		median, worst := middle(times)
		number(t, fmt.Sprintf("first screen, %d tasks (worst %v)", tasks, worst), median, "100ms", "1.5s", median > 1500*time.Millisecond)
	}
}

func TestSpeedKeys(t *testing.T) {
	bin := speedBinary(t)
	w := NewWorld(t)
	w.Fill(500, 0)
	p := Start(t, Options{Env: w.Env, Dir: w.Home}, bin, "ui")
	p.See("page")
	p.Quiet()
	var times []time.Duration
	for n := range 60 {
		times = append(times, p.Answer([]string{"down", "down", "up"}[n%3]))
		time.Sleep(20 * time.Millisecond)
	}
	median, worst := middle(times)
	number(t, fmt.Sprintf("key to screen, 500 tasks (worst %v)", worst), median, "50ms", "400ms", median > 400*time.Millisecond)
	p.Quiet()
	start := time.Now()
	p.Send(strings.Repeat(keys["down"], 300) + strings.Repeat(keys["up"], 300) + "?") // an arrow key held down
	took := p.Until("the help after 600 keys", patience, func(s string) bool { return strings.Contains(s, "Help") }).Sub(start)
	number(t, "600 arrow keys at once", took.Round(time.Millisecond), "", "10s", took > 10*time.Second)
	p.Press("esc")
	p.Press("q")
	p.Exit(patience)
}

func TestSpeedIdle(t *testing.T) {
	bin := speedBinary(t)
	w := NewWorld(t)
	w.Fill(500, 0)
	p := Start(t, Options{Env: w.Env, Dir: w.Home}, bin, "ui")
	p.See("page")
	time.Sleep(2 * time.Second)
	before, _, _ := usage(t, p.PID())
	bytes := len(p.Raw())
	time.Sleep(20 * time.Second)
	after, _, _ := usage(t, p.PID())
	share := float64(after-before) / float64(20*time.Second) * 100
	t.Logf("wrote %d bytes to the terminal while idle", len(p.Raw())-bytes)
	number(t, "CPU over 20 idle seconds, 500 tasks", fmt.Sprintf("%.2f%%", share), "1%", "5%", share > 5)
	p.Press("q")
	p.Exit(patience)
}

func TestSpeedMemory(t *testing.T) {
	bin := speedBinary(t)
	w := NewWorld(t)
	w.Fill(500, 200<<20)
	p := Start(t, Options{Env: w.Env, Dir: w.Home}, bin, "ui")
	p.See("page")
	_, now, _ := usage(t, p.PID())
	number(t, "memory, 500 tasks", fmt.Sprintf("%d MB", now), "50 MB", "120 MB", now > 120)
	start := time.Now()
	p.openBigJournal()
	t.Log(p.Picture())
	number(t, "opening a journal of 200 MB", time.Since(start).Round(time.Millisecond), "", "10s", time.Since(start) > 10*time.Second)
	time.Sleep(3 * time.Second)
	_, now, peak := usage(t, p.PID())
	number(t, fmt.Sprintf("memory, 200 MB journal open (peak %d MB)", peak), fmt.Sprintf("%d MB", now), "50 MB", "150 MB", peak > 150)
	p.Press("q")
	p.Exit(patience)
}

func TestSpeedBinarySize(t *testing.T) {
	_ = speedBinary(t)
	for _, flags := range [][]string{nil, {"-trimpath", "-ldflags=-s -w"}} {
		info, err := os.Stat(build(t, program, flags...))
		if err != nil {
			t.Fatal(err)
		}
		mb := float64(info.Size()) / (1 << 20)
		number(t, "binary "+strings.Join(flags, " "), fmt.Sprintf("%.1f MB", mb), "", "60 MB", mb > 60)
	}
}

// As on a Raspberry Pi: the screen gets a tenth of a CPU.
func TestSpeedTenthOfACPU(t *testing.T) {
	bin := speedBinary(t)
	w := NewWorld(t)
	w.Fill(500, 0)
	start := time.Now()
	p := Start(t, Options{Env: w.Env, Dir: w.Home}, bin, "ui")
	stop := throttle(p.PID(), 0.1)
	defer stop()
	first := p.Until("the tasks", patience, func(s string) bool { return strings.Contains(s, "page") }).Sub(start)
	number(t, "a tenth of a CPU: first screen", first.Round(time.Millisecond), "", "10s", first > 10*time.Second)
	time.Sleep(3 * time.Second)
	var times []time.Duration
	for n := range 30 {
		times = append(times, p.Answer([]string{"down", "down", "up"}[n%3]))
	}
	median, worst := middle(times)
	number(t, fmt.Sprintf("a tenth of a CPU: key to screen (worst %v)", worst), median, "", "2s", median > 2*time.Second)
}

package e2e

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/term"
	"github.com/charmbracelet/x/vt"
	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

// patience is how long a test waits for something that should come soon. E2E_PATIENCE (seconds) for slow machines.
var patience = func() time.Duration {
	if n, err := strconv.Atoi(os.Getenv("E2E_PATIENCE")); err == nil {
		return time.Duration(n) * time.Second
	}
	return 30 * time.Second
}()

// Term is a program in a real pseudo terminal, with an emulator that knows what a person would see.
type Term struct {
	t             testing.TB
	name          string
	cmd           *exec.Cmd
	master, slave *os.File
	before        *term.State // the terminal's settings before the program touched them

	mu      sync.Mutex
	screen  *vt.Emulator
	raw     bytes.Buffer
	modes   map[int]bool // private modes that are switched on
	changed chan struct{}

	exited chan struct{} // the program is gone
	closed chan struct{} // nothing holds the terminal any more
	code   int
	hung   atomic.Bool
}

type Options struct {
	Env           []string
	Dir           string
	Width, Height int
}

func Start(t testing.TB, o Options, name string, args ...string) *Term {
	t.Helper()
	if o.Width == 0 {
		o.Width, o.Height = 80, 24
	}
	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	p := &Term{t: t, name: strings.Join(append([]string{name}, args...), " "), master: master, slave: slave,
		screen: vt.NewEmulator(o.Width, o.Height), modes: map[int]bool{}, changed: make(chan struct{}), exited: make(chan struct{}), closed: make(chan struct{})}
	p.screen.SetCallbacks(vt.Callbacks{
		EnableMode:  func(m ansi.Mode) { p.modes[m.Mode()] = true },
		DisableMode: func(m ansi.Mode) { delete(p.modes, m.Mode()) },
	})
	if err := pty.Setsize(master, &pty.Winsize{Rows: uint16(o.Height), Cols: uint16(o.Width)}); err != nil {
		t.Fatal(err)
	}
	if p.before, err = state(master); err != nil {
		t.Fatal(err)
	}
	p.cmd = exec.Command(name, args...)
	p.cmd.Env, p.cmd.Dir = o.Env, o.Dir
	p.cmd.Stdin, p.cmd.Stdout, p.cmd.Stderr = slave, slave, slave
	p.cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go p.read()
	go func() { _, _ = io.Copy(master, p.screen) }() // the terminal's answers to questions of the program
	go func() {
		_ = p.cmd.Wait()
		p.code = p.cmd.ProcessState.ExitCode()
		close(p.exited)
	}()
	t.Cleanup(p.end)
	return p
}

func (p *Term) read() {
	defer close(p.closed)
	buf, fd := make([]byte, 64*1024), int(p.master.Fd())
	for {
		// A blocked read would keep the master open, also after Close. The timeout only limits how late a hangup comes.
		var ready unix.FdSet
		ready.Set(fd)
		if n, err := unix.Select(fd+1, &ready, nil, nil, &unix.Timeval{Usec: 50_000}); p.hung.Load() {
			return
		} else if n < 1 || err != nil {
			continue
		}
		n, err := p.master.Read(buf)
		if n > 0 {
			p.mu.Lock()
			p.raw.Write(buf[:n])
			_, _ = p.screen.Write(buf[:n])
			close(p.changed)
			p.changed = make(chan struct{})
			p.mu.Unlock()
		}
		if err != nil {
			return
		}
	}
}

func (p *Term) end() {
	if p.t.Failed() {
		p.t.Logf("%s, at the end of the test:\n%s", p.name, p.Picture())
		for _, sign := range []string{"WARNING: DATA RACE", "panic:", "Caught panic", "fatal error:"} {
			if raw := p.Raw(); strings.Contains(raw, sign) {
				p.t.Log(strings.ReplaceAll(raw[strings.Index(raw, sign):], "\r", ""))
				break
			}
		}
	}
	select {
	case <-p.exited:
	default:
		_ = p.cmd.Process.Kill()
		<-p.exited
	}
	p.Hangup()
	_ = p.screen.Close()
}

func (p *Term) PID() int { return p.cmd.Process.Pid }

// Screen is the text on the screen, without the spaces at the ends of lines.
func (p *Term) Screen() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.text()
}

func (p *Term) text() string {
	var out []string
	for y := range p.screen.Height() {
		var line strings.Builder
		for x := 0; x < p.screen.Width(); {
			cell := p.screen.CellAt(x, y)
			if cell == nil || cell.Content == "" {
				line.WriteByte(' ')
				x++
				continue
			}
			line.WriteString(cell.Content)
			x += max(1, cell.Width)
		}
		out = append(out, strings.TrimRight(line.String(), " "))
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n")
}

// Picture is the screen in a frame, for messages.
func (p *Term) Picture() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	bar := strings.Repeat("-", p.screen.Width())
	return "+" + bar + "\n|" + strings.ReplaceAll(p.text(), "\n", "\n|") + "\n+" + bar
}

// Raw is every byte the program wrote so far.
func (p *Term) Raw() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.raw.String()
}

// Until waits until ok says yes to the screen and returns when that was.
func (p *Term) Until(what string, wait time.Duration, ok func(screen string) bool) time.Time {
	p.t.Helper()
	limit := time.NewTimer(wait)
	defer limit.Stop()
	for {
		p.mu.Lock()
		text, changed := p.text(), p.changed
		p.mu.Unlock()
		if ok(text) {
			return time.Now()
		}
		select {
		case <-changed:
		case <-p.closed:
			if !ok(p.Screen()) {
				p.t.Fatalf("the program ended, and the screen never showed %s:\n%s", what, p.Picture())
			}
			return time.Now()
		case <-limit.C:
			p.t.Fatalf("after %s the screen does not show %s:\n%s", wait, what, p.Picture())
		}
	}
}

// See waits until all these words are on the screen, in any case and any order.
func (p *Term) See(words ...string) {
	p.t.Helper()
	p.Until(fmt.Sprintf("%q", words), patience, func(s string) bool { return missing(s, words) == "" })
}

func (p *Term) Gone(word string) {
	p.t.Helper()
	p.Until("no more "+strconv.Quote(word), patience, func(s string) bool { return missing(s, []string{word}) != "" })
}

func missing(text string, words []string) string {
	text = strings.ToLower(strings.Join(strings.Fields(text), " "))
	for _, w := range words {
		if !strings.Contains(text, strings.ToLower(w)) {
			return w
		}
	}
	return ""
}

// Still fails when the screen loses these words within the time.
func (p *Term) Still(d time.Duration, words ...string) {
	p.t.Helper()
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if w := missing(p.Screen(), words); w != "" {
			p.t.Fatalf("%q went away:\n%s", w, p.Picture())
		}
	}
}

// Quiet waits until nothing has been drawn for a while.
func (p *Term) Quiet() {
	p.t.Helper()
	for {
		p.mu.Lock()
		changed := p.changed
		p.mu.Unlock()
		select {
		case <-changed:
		case <-p.closed:
			return
		case <-time.After(300 * time.Millisecond):
			return
		}
	}
}

var keys = map[string]string{
	"enter": "\r", "esc": "\x1b", "tab": "\t", "shift+tab": "\x1b[Z", "space": " ", "backspace": "\x7f",
	"up": "\x1b[A", "down": "\x1b[B", "right": "\x1b[C", "left": "\x1b[D", "home": "\x1b[H", "end": "\x1b[F",
	"pgup": "\x1b[5~", "pgdown": "\x1b[6~", "delete": "\x1b[3~",
}

// Press sends keys by name ("enter", "ctrl+c") or a single character, a moment apart, as fingers do.
func (p *Term) Press(names ...string) {
	p.t.Helper()
	for _, name := range names {
		seq, ok := keys[name]
		if letter, ctrl := strings.CutPrefix(name, "ctrl+"); ctrl {
			seq, ok = string(letter[0]&0x1f), true
		}
		if !ok {
			if len([]rune(name)) != 1 {
				p.t.Fatalf("no such key: %q", name)
			}
			seq = name
		}
		p.Send(seq)
		pause := 60 * time.Millisecond
		if name == "esc" { // together with the next key it would be alt+key, on any terminal
			pause = 300 * time.Millisecond
		}
		time.Sleep(pause)
	}
}

// Type is fast typing.
func (p *Term) Type(text string) {
	p.t.Helper()
	for _, r := range text {
		p.Send(string(r))
		time.Sleep(2 * time.Millisecond)
	}
}

// Paste does what a terminal does: marks the text when the program asked for that, else just sends it.
func (p *Term) Paste(text string) {
	p.t.Helper()
	p.mu.Lock()
	marked := p.modes[2004]
	p.mu.Unlock()
	if marked {
		text = ansi.BracketedPasteStart + text + ansi.BracketedPasteEnd
	}
	p.Send(text)
}

func (p *Term) Send(bytes string) {
	p.t.Helper()
	if _, err := io.WriteString(p.master, bytes); err != nil {
		p.t.Fatalf("typing %.40q: %v", bytes, err)
	}
}

func (p *Term) Resize(width, height int) {
	p.t.Helper()
	p.mu.Lock()
	p.screen.Resize(width, height)
	p.mu.Unlock()
	if err := pty.Setsize(p.master, &pty.Winsize{Rows: uint16(height), Cols: uint16(width)}); err != nil {
		p.t.Fatal(err)
	}
}

func (p *Term) Signal(s syscall.Signal) {
	p.t.Helper()
	if err := p.cmd.Process.Signal(s); err != nil {
		p.t.Fatal(err)
	}
}

// Hangup closes the window: the kernel sends SIGHUP and every read and write fails from now on.
func (p *Term) Hangup() {
	_ = p.slave.Close()
	p.hung.Store(true)
	<-p.closed
	_ = p.master.Close() // not before: on a Mac reading ends with the program, and then the settings are still to be read
}

// Exit waits for the end of the program and returns its exit code; -1 after a signal.
func (p *Term) Exit(wait time.Duration) int {
	p.t.Helper()
	select {
	case <-p.exited:
	case <-time.After(wait):
		p.t.Fatalf("still running after %s:\n%s", wait, p.Picture())
	}
	time.Sleep(50 * time.Millisecond) // what it wrote last is still on its way through the terminal
	p.Quiet()
	return p.code
}

func (p *Term) Alive() bool {
	select {
	case <-p.exited:
		return false
	default:
		return true
	}
}

// Restored tells what the program left behind in the terminal: "" when the shell gets it back as it was.
func (p *Term) Restored() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	var bad []error
	if p.screen.IsAltScreen() {
		bad = append(bad, errors.New("the alternate screen is still on"))
	}
	if p.screen.CursorHidden() {
		bad = append(bad, errors.New("the cursor is hidden"))
	}
	for mode, what := range map[int]string{1000: "mouse", 1002: "mouse", 1003: "mouse", 1004: "focus reports", 2004: "bracketed paste", 2026: "synchronized output"} {
		if p.modes[mode] {
			bad = append(bad, fmt.Errorf("mode %d (%s) is still on", mode, what))
		}
	}
	now, err := state(p.master)
	if err != nil {
		bad = append(bad, err)
	} else if fmt.Sprint(*now) != fmt.Sprint(*p.before) {
		bad = append(bad, errors.New("the terminal settings are not as before (raw mode?)"))
	}
	return errors.Join(bad...)
}

// Released: no process, a queue runner for example, still holds the terminal.
func (p *Term) Released() error {
	_ = p.slave.Close()
	select {
	case <-p.closed:
		return nil
	case <-time.After(3 * time.Second):
		return errors.New("some process still holds the terminal")
	}
}

// state asks through the master: on a Mac the other side is cut off when the program ends. Not with Fd(), which makes reading block.
func state(master *os.File) (now *term.State, err error) {
	raw, err := master.SyscallConn()
	if err != nil {
		return nil, err
	}
	if failed := raw.Control(func(fd uintptr) { now, err = term.GetState(fd) }); failed != nil {
		return nil, failed
	}
	return now, err
}

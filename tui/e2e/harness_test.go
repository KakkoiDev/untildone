package e2e

import (
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

func tiny(t *testing.T, o Options) *Term {
	t.Helper()
	if o.Env == nil {
		o.Env = append(os.Environ(), "TERM=xterm-256color")
	}
	p := Start(t, o, binary(t, "./tiny"))
	p.See("tiny 80x24")
	return p
}

func TestHarnessKeysScreenResize(t *testing.T) {
	p := tiny(t, Options{})
	if !p.screen.IsAltScreen() || p.Restored() == nil {
		t.Fatal("the harness does not see that the program took the terminal")
	}
	p.Press("a", "up", "enter", "esc", "ctrl+a", "shift+tab")
	p.See("keys: a up enter esc ctrl+a shift+tab", "✓ 日本")
	p.Paste(strings.Repeat("x", 100_000))
	p.See("pasted: 100000")
	p.Resize(40, 12)
	p.See("tiny 40x12")
	p.Press("q")
	if code := p.Exit(patience); code != 0 {
		t.Fatal(code)
	}
	if err := p.Restored(); err != nil {
		t.Fatal(err)
	}
	p.See("bye from tiny")
	if err := p.Released(); err != nil {
		t.Fatal(err)
	}
}

func TestHarnessSeesACrashAndADirtyExit(t *testing.T) {
	p := tiny(t, Options{})
	p.Press("p")
	if code := p.Exit(patience); code == 0 {
		t.Fatal("a panic gave exit code 0")
	}
	if err := p.Restored(); err != nil {
		t.Error("Bubble Tea restores after a panic:", err)
	}
	p = tiny(t, Options{})
	p.Press("x")
	if code := p.Exit(patience); code != 7 {
		t.Fatal(code)
	}
	if err := p.Restored(); err == nil || !strings.Contains(err.Error(), "alternate screen") || !strings.Contains(err.Error(), "raw mode") {
		t.Fatal("os.Exit leaves the terminal dirty, and the harness did not notice:", err)
	}
}

func TestHarnessSignalAndHangup(t *testing.T) {
	p := tiny(t, Options{})
	p.Signal(syscall.SIGTERM)
	p.Exit(patience)
	if err := p.Restored(); err != nil {
		t.Error(err)
	}
	p = tiny(t, Options{})
	p.Hangup()
	p.Exit(patience)
}

func TestHarnessSuspend(t *testing.T) {
	p := Start(t, Options{Env: append(os.Environ(), "TERM=xterm-256color", "PS1=shell> ")}, "bash", "--norc", "--noprofile", "-i")
	p.See("shell>")
	p.Type(binary(t, "./tiny") + "\r")
	p.See("tiny 80x24")
	p.Press("ctrl+z")
	p.See("Stopped")
	p.Type("fg\r")
	p.See("tiny 80x24")
	p.Press("k", "q")
	p.See("bye from tiny")
}

func TestHarnessThrottle(t *testing.T) {
	p := tiny(t, Options{})
	stop := throttle(p.PID(), 0.1)
	start := time.Now()
	for range 20 {
		p.Press("a")
	}
	p.See(strings.Repeat("a ", 19) + "a")
	t.Log("20 keys at a tenth of a CPU:", time.Since(start))
	stop()
	p.Press("q")
	p.Exit(patience)
}

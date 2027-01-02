package cli

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/charmbracelet/x/ansi"
	"golang.org/x/sys/unix"

	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/worker"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// What is different when a person sits at a terminal: colours, a line that shows life, hints, questions, a pager.
// Without a terminal none of this happens, and the output is plain text.

// size of the terminal behind a file; no rows and no columns when it is something else.
func size(file *os.File) (rows, columns int, terminal bool) {
	window, err := unix.IoctlGetWinsize(int(file.Fd()), unix.TIOCGWINSZ)
	if err != nil {
		return 0, 0, false
	}
	rows, columns = int(window.Row), int(window.Col)
	if rows == 0 || columns == 0 {
		rows, columns = 24, 80
	}
	return rows, columns, true
}

func isTerminal(file *os.File) bool { _, _, yes := size(file); return yes }

func colourful(file *os.File) bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	if force := os.Getenv("FORCE_COLOR"); force != "" && force != "0" { // for a pipe into a program that shows colours, such as `less -R`
		return true
	}
	return isTerminal(file) && os.Getenv("TERM") != "dumb"
}

var paints = []struct {
	what *regexp.Regexp
	with string
}{
	{regexp.MustCompile(`(?m)^(  )(\[x\])`), "32"}, {regexp.MustCompile(`(?m)^(  )(\[~\])`), "33"}, {regexp.MustCompile(`(?m)^(  )(\[!\])`), "31"},
	{regexp.MustCompile(`(?m)^( +)(PROBLEM:|WARNING,? ?[a-z ]*:)`), "31"}, {regexp.MustCompile(`(?m)^()([A-Z][A-Z ,]+)$`), "1"},
}

// dressed is a text as it goes to file. On a terminal it gets its colours, and control characters are made visible: what a model wrote
// must not steer the terminal of the person who reads it.
func dressed(text string, file *os.File) string {
	if !isTerminal(file) && !colourful(file) {
		return text
	}
	text = strings.Map(func(c rune) rune {
		if c < ' ' && c != '\n' && c != '\t' || c >= 0x7f && c < 0xa0 {
			return '�'
		}
		return c
	}, text)
	if colourful(file) {
		for _, p := range paints {
			text = p.what.ReplaceAllString(text, "$1\x1b["+p.with+"m$2\x1b[0m")
		}
	}
	return text
}

// tell is for everything that is not the result: what goes on, what is wrong, what to do next. It goes to stderr.
func tell(text string) {
	printLine(&os.Stderr, text)
}

// hint is only for a person at a terminal.
func hint(format string, args ...any) {
	if isTerminal(os.Stderr) {
		tell(fmt.Sprintf(format, args...))
	}
}

var (
	drawing sync.Mutex
	drawn   bool // the last line of the terminal is the one of live
)

func erase() {
	if drawn {
		os.Stderr.WriteString("\r\x1b[K")
		drawn = false
	}
}

// live keeps one line at the bottom of the terminal up to date until end is called.
func live(line func() string) (end func()) {
	if !isTerminal(os.Stderr) || os.Getenv("TERM") == "dumb" {
		return func() {}
	}
	stop, gone, started := make(chan struct{}), make(chan struct{}), time.Now()
	go func() {
		defer close(gone)
		for {
			text := line()
			_, columns, _ := size(os.Stderr)
			spent := " " + time.Since(started).Round(time.Second).String()
			drawing.Lock()
			erase()
			// By the width: a Japanese or Chinese letter takes two columns. A line that wraps is not erased, and a new one stayed every second.
			os.Stderr.WriteString(ansi.Truncate(dressed(oneLine(text), os.Stderr), max(0, columns-3-len(spent)), "") + spent)
			drawn = true
			drawing.Unlock()
			select {
			case <-stop:
				drawing.Lock()
				erase()
				drawing.Unlock()
				return
			case <-time.After(time.Second):
			}
		}
	}()
	return sync.OnceFunc(func() { close(stop); <-gone })
}

// patient is live for what is over at once, mostly: then nothing flickers.
func patient(line func() string) (end func()) {
	var mu sync.Mutex
	over, stop := false, func() {}
	later := time.AfterFunc(400*time.Millisecond, func() {
		mu.Lock()
		defer mu.Unlock()
		if !over {
			stop = live(line)
		}
	})
	return func() {
		later.Stop()
		mu.Lock()
		defer mu.Unlock()
		over = true
		stop()
	}
}

// mayAsk says whether somebody is there to answer.
func mayAsk(a *Args) bool { return !a.NoInput && isTerminal(os.Stdin) && isTerminal(os.Stderr) }

// confirm asks a question that is answered with no by anything but yes, and by everything that is not a person at a terminal.
func confirm(a *Args, format string, args ...any) bool {
	if !mayAsk(a) {
		return false
	}
	os.Stderr.WriteString(dressed(fmt.Sprintf(format, args...), os.Stderr) + " [y/N] ")
	answer, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		tell("")
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}

// page prints a text. If it is longer than the terminal it goes through $PAGER, or less.
func page(a *Args, text string) {
	rows, _, terminal := size(os.Stdout)
	pager, chosen := os.LookupEnv("PAGER")
	if !chosen {
		pager = "less"
	}
	if !terminal || a.NoInput || !isTerminal(os.Stdin) || os.Getenv("TERM") == "dumb" || pager == "" || strings.Count(text, "\n") < rows-1 {
		say(text)
		return
	}
	cmd := exec.Command("sh", "-c", pager)
	cmd.Env = os.Environ()
	if _, set := os.LookupEnv("LESS"); !set {
		cmd.Env = append(cmd.Env, "LESS=FIRX")
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(dressed(text, os.Stdout)+"\n"), os.Stdout, os.Stderr
	signal.Notify(make(chan os.Signal, 1), syscall.SIGINT) // Ctrl-C is for the pager
	defer signal.Reset(syscall.SIGINT)
	var exit *exec.ExitError
	if err := cmd.Run(); err != nil && (!errors.As(err, &exit) || exit.ExitCode() == 126 || exit.ExitCode() == 127) { // there is none
		say(text)
	}
}

// stdin is all of it, for a word `-`. Nothing is read from a terminal, where it would look as if the program hung.
func stdin(what, instead string) ([]byte, error) {
	if isTerminal(os.Stdin) {
		return nil, fmt.Errorf("- reads %s from another program or a file, and nothing is connected: %s", what, instead)
	}
	data, err := io.ReadAll(os.Stdin)
	if err != nil {
		return nil, errors.New(proc.Error(err))
	}
	return data, nil
}

// tidy is what `draft` and `check` have to end when they are stopped: the command that runs, and a folder.
var tidy struct {
	child   atomic.Int64
	folder  atomic.Pointer[string]
	trial   atomic.Pointer[workspace.Trial]
	ending  atomic.Bool
	aside   string // where what the trials wrote is kept
	last    string // what is said at the end; "": stopped
	release func() // gives the terminal back
}

// trials prepares a workspace for trying checks: what they write is undone, also when the user stops us in the middle. The project may
// have no .untildone, and gets none here, so what they wrote is kept with the temporary files. What they write outside of the project cannot be
// undone: so they are kept from it as the commands of a run are, where the system can do it (the rule `confined`).
func trials(space *workspace.Space) (aside string) {
	if tidy.aside == "" {
		tidy.aside = filepath.Join(os.TempDir(), fmt.Sprintf("untildone-undone-%d", time.Now().UnixNano()))
	}
	if !worker.RuleOff("confined") {
		space.Confine, _ = workspace.Confinement()
	}
	space.OnChild, space.OnTrial = onChild, func(trial *workspace.Trial) { tidy.trial.Store(trial) }
	return tidy.aside
}

// sayUndone names the folder, if there was anything.
func sayUndone() {
	if isDir(tidy.aside) {
		tell("Trying the checks had changed files. That was undone; what they wrote is in " + tidy.aside)
	}
}

func onChild(pid int) error {
	if tidy.ending.Load() { // no more commands, and no verdict about the one that was ended
		select {}
	}
	tidy.child.Store(int64(pid))
	return nil
}

// endAtOnce makes Ctrl-C and `kill` end this process together with what it started, which is in process groups of its own.
func endAtOnce() {
	stop := signals()
	go func() {
		<-stop
		tidy.ending.Store(true)
		if tidy.release != nil {
			tidy.release()
		}
		if folder := tidy.folder.Load(); folder != nil {
			os.RemoveAll(*folder)
		}
		child := int(tidy.child.Load())
		for range 100 { // until it is gone: it must not write any more
			if proc.KillGroup(child) != nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if trial := tidy.trial.Load(); trial != nil {
			trial.PutBack(tidy.aside)
			trial.End()
			sayUndone()
		}
		tell(cmp.Or(tidy.last, "stopped"))
		os.Exit(130)
	}()
}

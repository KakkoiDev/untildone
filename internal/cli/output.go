package cli

import (
	"fmt"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/supervisor"
)

// say prints a line of the result. When the terminal is gone the work goes on, and what is still to be printed goes nowhere.
func say(text string) {
	printLine(&os.Stdout, text)
}

// printLine writes to a stream, and to nowhere from then on when that fails.
// A file name on Linux can have bytes that are no text. What reads our output as UTF-8 broke off at one.
func printLine(to **os.File, text string) {
	text = strings.ToValidUTF8(text, "\uFFFD")
	drawing.Lock()
	defer drawing.Unlock()
	erase()
	if _, err := (*to).WriteString(dressed(text, *to) + "\n"); err != nil {
		if nowhere, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0); err == nil {
			*to = nowhere
		}
	}
}

// signals gives the wish to stop: Ctrl-C and `kill`. Closing the terminal is no reason to stop, and nor is an output that nobody reads.
func signals() <-chan os.Signal {
	stop := make(chan os.Signal, 1)
	wanted := []os.Signal{syscall.SIGTERM, supervisor.Stop, supervisor.Doubt}
	if !signal.Ignored(syscall.SIGINT) { // started in the background by a script: Ctrl-C is meant for others
		wanted = append(wanted, syscall.SIGINT)
	}
	signal.Notify(stop, wanted...)
	if first := make(chan os.Signal, 1); isTerminal(os.Stderr) && !signal.Ignored(syscall.SIGINT) { // if the end takes longer, at least it is said that it comes
		signal.Notify(first, syscall.SIGINT)
		go func() {
			<-first
			time.Sleep(300 * time.Millisecond)
			tell("stopping ...")
		}()
	}
	signal.Ignore(syscall.SIGHUP)
	keepWriting()
	return stop
}

// keepWriting makes writing to a closed pipe an error, not the end. Notify and not Ignore, which programs that we start would inherit.
func keepWriting() { signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE) }

// defaultSignals: a command gets Ctrl-C and a closed terminal as when a person runs it. The run ignores the latter, and `nohup` or a script may
// have told it to ignore both; programs that we start inherit that, and a right program was not stopped by them. For the worker, which is in a
// session of its own: Notify and not Reset, so it goes on ignoring them itself.
func defaultSignals() {
	for _, one := range []os.Signal{syscall.SIGINT, syscall.SIGHUP} {
		if signal.Ignored(one) {
			signal.Notify(make(chan os.Signal, 1), one)
		}
	}
}

// resolve is Path(name).resolve(): absolute, without links, also when the end of it does not exist yet.
func resolve(name string) string {
	name, err := filepath.Abs(name)
	if err != nil {
		return name
	}
	rest := ""
	for at := name; ; at = filepath.Dir(at) {
		if real, err := filepath.EvalSymlinks(at); err == nil {
			return filepath.Join(real, rest)
		}
		if at == filepath.Dir(at) {
			return name
		}
		rest = filepath.Join(filepath.Base(at), rest)
	}
}

// tooMuch: the model runs commands in the folder, and these two hold everything.
func tooMuch(folder string) bool {
	home, _ := os.UserHomeDir()
	if me, err := user.Current(); home == "" && err == nil {
		home = me.HomeDir
	}
	return folder == "/" || home != "" && folder == resolve(home)
}

func isFile(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.Mode().IsRegular()
}

func isDir(name string) bool {
	info, err := os.Stat(name)
	return err == nil && info.IsDir()
}

func exists(name string) bool {
	_, err := os.Stat(name)
	return err == nil
}

func clock(t float64) string {
	return time.UnixMicro(int64(t * 1e6)).Local().Format("01-02 15:04:05")
}

func firstLine(text string) string {
	if lines := py.Splitlines(text); len(lines) > 0 {
		return lines[0]
	}
	return ""
}

var errno = regexp.MustCompile(`\[Errno \d+\] `)

// problem says why it could not run.
func problem(format string, args ...any) int {
	tell(errno.ReplaceAllString(fmt.Sprintf(format, args...), ""))
	return 3
}

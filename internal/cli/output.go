package cli

import (
	"fmt"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"syscall"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/supervisor"
)

// say prints a line. When the terminal is gone the work goes on, and what is still to be printed goes nowhere.
func say(text string) {
	if _, err := os.Stdout.WriteString(text + "\n"); err != nil {
		if nowhere, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0); err == nil {
			os.Stdout = nowhere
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
	signal.Ignore(syscall.SIGHUP)
	keepWriting()
	return stop
}

// keepWriting makes writing to a closed pipe an error, not the end. Notify and not Ignore, which programs that we start would inherit.
func keepWriting() { signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE) }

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

func problem(format string, args ...any) int {
	say(fmt.Sprintf(format, args...))
	return 3
}

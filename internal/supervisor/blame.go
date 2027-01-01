package supervisor

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// `pkill untildone` as a command of the model must not end the run, and the system does not say who sent a signal. So a SIGTERM while a
// command runs is blamed on that command if it could have sent it, and the command is ended. Everything else is from somebody else.

// Signals that only our own programs send, or a person who knows them.
const (
	Stop  = syscall.SIGUSR1 // a wish to stop that is certainly not from the model
	Doubt = syscall.SIGUSR2 // the queue got a SIGTERM: end the command that may have sent it, and go on
)

// late is how long the signal of a command can still be on its way when we have ended the command ourselves.
const late = 300 * time.Millisecond

// How sure it is that a command can send a signal.
const (
	no     = iota
	maybe  // some file of the project can, and the command may use it
	surely // the command can, or a file that it names
)

// When a command that only may have sent the last signal is there again, a signal between these is a person who repeats it.
const (
	burst  = time.Second // one command can send several at once
	repeat = 10 * time.Second
)

// sends is what a command needs that sends a signal, in itself or in a file it starts.
var sends = regexp.MustCompile(`(?i)\b[a-z]?kill(all|pg)?\b|sigterm|send_signal|terminate\(|untildone|\b(stop|shutdown|reboot)\b`)

// Blame remembers which command a signal was blamed on.
type Blame struct {
	command string
	at      time.Time
	again   bool // the same command as the last time
	old     any  // the promise in a heartbeat of an earlier run: a run that was ended during a command could not take the command out
}

// NewBlame is asked for before a run starts, with the heartbeat that is there.
func NewBlame(left *py.Object) Blame { return Blame{old: left.Get("due")} }

// On says whether a command that runs in this folder, or did a moment ago, may have sent a SIGTERM that came just now.
func (b *Blame) On(folder string, beat *py.Object) bool {
	if b.old != nil && beat.Get("due") == b.old {
		return false
	}
	for _, command := range running(beat) {
		how, since := canSend(folder, command), time.Since(b.at)
		if how == surely || how == maybe && (since < burst || since > repeat) {
			b.again, b.command, b.at = command == b.command, command, time.Now()
			return true
		}
	}
	return false
}

// running are the commands in heartbeat.json that have not ended, or only just.
func running(beat *py.Object) (commands []string) {
	rows, _ := beat.Get("commands").([]any)
	for _, one := range rows {
		if row, _ := one.([]any); len(row) == 2 && (row[1] == nil || math.Abs(task.Now()-decimal(row[1])) < proc.JustNow) {
			text, _ := row[0].(string)
			commands = append(commands, text)
		}
	}
	return commands
}

// Words tells the person at the terminal, who may have meant it.
func (b *Blame) Words() string {
	return fmt.Sprintf("a signal to stop came while a command of the model was running that may have sent it: the command is ended, the work goes on. To stop the run: Ctrl-C in its terminal, or from elsewhere: kill -USR1 %d", os.Getpid())
}

func canSend(folder, command string) int {
	if sends.MatchString(command) {
		return surely
	}
	how := no
	space := workspace.New(folder, nil, 0)
	files := space.Files()
	for _, word := range strings.FieldsFunc(command, func(c rune) bool { return strings.ContainsRune(" \t\n;|&()<>'\"`=", c) }) {
		if filepath.IsAbs(word) {
			files = append(files, word)
		}
	}
	until := time.Now().Add(time.Second)
	for _, file := range files {
		info, err := os.Stat(file)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 1_000_000 {
			continue
		}
		if time.Now().After(until) { // too much to look at: careful
			return max(how, maybe)
		}
		if text, err := os.ReadFile(file); err == nil && sends.Match(text) {
			if strings.Contains(command, filepath.Base(file)) {
				return surely
			}
			how = maybe
		}
	}
	return how
}

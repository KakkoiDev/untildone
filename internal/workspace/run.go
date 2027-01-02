package workspace

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/py"
)

// Exit codes of Run that no program gave.
const (
	TimedOut   = 124
	RanAway    = 125
	NotStarted = 126
)

// KeyName is the variable with the key of the model server. Commands do not get it: what they print goes into prompts and logs.
const KeyName = "UNTILDONE_API_KEY"

// secret are the names that programs give to variables with a key or a password in them.
var secret = regexp.MustCompile(`(?i)(?:^|_)(?:[A-Z0-9]*(?:KEY|TOKEN|SECRET|PASSWORD|PASSWD|PASSPHRASE|PASS|CREDENTIALS?)|PAT)(?:_ID|_VALUE|_BASE|_?\d+)?$|_PWD$`)

// gitSetting holds the name of a setting, as `user.name`, and no key. GIT_CONFIG_COUNT says how many there are, and without one of them git ends at once.
var gitSetting = regexp.MustCompile(`^GIT_CONFIG_KEY_\d+$`)

// hides: a command does not get the keys that happen to be set in the terminal of the person, because what it prints goes into prompts and
// transcripts, and the model may write any command. One that the task names is meant for it.
func (s *Space) hides(pair string) bool {
	name, _, _ := strings.Cut(pair, "=")
	return name == KeyName || secret.MatchString(name) && !gitSetting.MatchString(name) && !regexp.MustCompile(`\b`+py.Literal(name)+`\b`).MatchString(s.Named)
}

const mostOutput = 50_000_000 // bytes a command may print

func (s *Space) waitForRoom(seconds int, _ error) {
	for until := time.Now().Add(time.Duration(seconds) * time.Second); time.Now().Before(until) && (s.Left == nil || s.Left() > 0); time.Sleep(500 * time.Millisecond) {
		s.Beat(15, "tool")
	}
}

// Run gives (exit code, output). The whole process group dies with the command. timeout 0: the one of the workspace.
// explain makes a Python program that fails say more, and note how far it got.
// AfterTheLimit is how many seconds a command has when the time of the run is over.
const AfterTheLimit = 10

func (s *Space) Run(command string, timeout float64, explain bool) (int, string) {
	if timeout == 0 {
		timeout = s.Timeout
	}
	// No command outlasts the run. A 4B model wrote a program that never ends; the check that ran it had its own five minutes, and
	// a run with a limit of ten minutes ended after twelve and a half. After the limit the checks are looked at once more, to
	// report what is done: each has AfterTheLimit seconds for that.
	began := false // before the limit of the run
	if s.Left != nil {
		if left := s.Left(); left <= 0 {
			// P686: one that did not end in that time with these files is not waited for again. One hanging check was run five times more.
			if old, ok := s.hung[command]; ok && old[0] == s.Fingerprint() {
				return TimedOut, old[1]
			}
			timeout = min(timeout, AfterTheLimit)
		} else {
			timeout, began = min(timeout, max(left, 1)), true
		}
	}
	if strings.Contains(command, "\x00") {
		return NotStarted, "could not start: embedded null byte"
	}
	own := proc.FromNow(s.Root)
	env := slices.DeleteFunc(os.Environ(), s.hides)
	env = append(env, own.Env(), "CI=1", "PAGER=cat", "GIT_PAGER=cat", "GIT_TERMINAL_PROMPT=0", "TERM=dumb",
		"PYTHONDONTWRITEBYTECODE=1", "DEBIAN_FRONTEND=noninteractive")
	if locale := utf8Locale(runtime.GOOS); locale != "" {
		env = append(env, "LC_CTYPE="+locale)
	}
	env = append(env, s.inEnglish()...)
	if venv := s.venv(); venv != "" {
		env = append(env, "VIRTUAL_ENV="+venv, "PATH="+venv+"/bin:"+os.Getenv("PATH"))
	}
	if explain {
		if folder := s.probeFolder(); folder != "" {
			if old := os.Getenv("PYTHONPATH"); old != "" {
				folder += ":" + old
			}
			env = append(env, "PYTHONPATH="+folder)
		}
		env = append(env, "UNTILDONE_REACHED="+s.at(".untildone/reached"), "UNTILDONE_SAID="+s.at(".untildone/said"))
		if s.lines != "" {
			env = append(env, "UNTILDONE_LINES="+s.lines)
		}
		if os.Getenv("PYTEST_ADDOPTS") == "" { // the long form shows pages of the standard library, and the line that matters was cut out
			env = append(env, "PYTEST_ADDOPTS=--tb=short")
		}
	}
	// The command writes into a pipe, not into a file: on Linux whoever opens /dev/stderr opens a file again and empties it, and `echo no >/dev/stderr`
	// or `tee /dev/stderr` took away all that was printed before. And what it prints is kept in memory: in a full /tmp it was lost without a word.
	var read, write *os.File
	err := proc.WithRoom(8, s.waitForRoom, func() (err error) {
		read, write, err = os.Pipe()
		return err
	})
	if err != nil {
		return NotStarted, "could not start: " + proc.Error(err)
	}
	defer read.Close()
	defer write.Close()

	words := append(append([]string{}, s.Prefix...), "bash", "-o", "pipefail", "-c", command)
	program := words[0]
	if _, err := exec.LookPath("bash"); s.Confine != "" && err == nil { // without bash the error is the one of bash, as ever
		words = confining(s.Confine, Writable(s.Root, s.home), words)
	}
	s.Running(strings.TrimPrefix(command, linuxSed))
	cmd, err := proc.StartSmall(func() *exec.Cmd {
		cmd := proc.Command(s.Root, words...)
		cmd.Env, cmd.Stdout, cmd.Stderr = env, write, write
		return cmd
	}, 8, s.waitForRoom, s.OnChild)
	if unknown := (*proc.NotKnown)(nil); errors.As(err, &unknown) {
		s.OnChild(0)
		var code syscall.Errno
		if errors.As(err, &code) { // without the name of our own file
			err = code
		}
		return NotStarted, "could not start: " + proc.Error(err)
	}
	if err != nil {
		name := program
		if !isDir(s.Root) {
			name = s.Root
		}
		var code syscall.Errno
		if errors.Is(err, exec.ErrNotFound) {
			err = &fs.PathError{Path: name, Err: syscall.ENOENT}
		} else if errors.As(err, &code) {
			err = &fs.PathError{Path: name, Err: code}
		}
		return NotStarted, "could not start: " + proc.Error(err)
	}
	write.Close() // else the end of the output never comes
	said := collect(read)
	over := func() bool { return began && s.Left() <= 0 } // a machine that slept is there sooner than the clock of the command
	code, wrong, late := s.watch(cmd, own, said, &timeout, over)
	said.finish()
	text := strings.ReplaceAll(py.Strip(py.Decode(said.ends())), s.Root+"/", "") // long absolute paths cost tokens, and small models copy them (wrongly) into their next command
	if s.Confine != "" && !s.NoReason {
		text += s.refused(text)
	}
	if wrong != "" {
		text = fmt.Sprintf("%s\n[stopped: %s]", py.Tail(text, 1500), wrong)
	}
	if late { // `timeout 5 python3 x` ends with 124 too
		text += fmt.Sprintf("\n[stopped after %ss: use commands that end by themselves; no servers, watchers or prompts]", py.G(timeout))
		if timeout >= AfterTheLimit {
			s.hung[command] = [2]string{s.Fingerprint(), text}
		}
	}
	return code, text
}

// venv is the virtual environment of the project, which a person would switch on before running anything there: a .venv with the
// packages that the program needs. "" when there is none, when the person has another one switched on, or with NoVenv.
func (s *Space) venv() string {
	if s.NoVenv || os.Getenv("VIRTUAL_ENV") != "" {
		return ""
	}
	folder := filepath.Join(cmp.Or(s.home, s.Root), ".venv")
	if _, err := os.Stat(filepath.Join(folder, "pyvenv.cfg")); err != nil {
		return ""
	}
	if info, err := os.Stat(filepath.Join(folder, "bin", "python3")); err != nil || info.Mode()&0o111 == 0 { // copied from another machine
		return ""
	}
	return folder
}

// utf8Locale is what commands get when nobody chose a locale (cron, containers): without one, grep -i and wc -m count bytes.
func utf8Locale(platform string) string {
	chosen := os.Getenv("LC_CTYPE")
	if chosen == "" {
		chosen = os.Getenv("LANG")
	}
	if os.Getenv("LC_ALL") != "" || chosen != "" && chosen != "C" && chosen != "POSIX" {
		return ""
	}
	if platform == "darwin" {
		return "UTF-8"
	}
	return "C.UTF-8"
}

var ofLanguage = regexp.MustCompile(`\b(?:LANG|LANGUAGE|LC_[A-Z]+)\b`)

// inEnglish: on Linux cat and bash speak the language of the person, and "No such file or directory" is read here to tell a case that forgot its
// file from a program that is wrong. With LANG=de_DE.UTF-8 a right program was to be repaired for such a case. Only the messages change; letters and
// numbers stay those of the person. Not for a task that speaks of the language itself.
func (s *Space) inEnglish() []string {
	all := os.Getenv("LC_ALL")
	chosen := cmp.Or(all, os.Getenv("LC_MESSAGES"), os.Getenv("LANG"))
	if s.OwnWords || chosen == "" || chosen == "C" || strings.HasPrefix(chosen, "C.") || chosen == "POSIX" || strings.HasPrefix(chosen, "en") || ofLanguage.MatchString(s.Named) {
		return nil
	}
	env := []string{"LC_MESSAGES=C", "LANGUAGE="}
	if all != "" { // it stands above LC_MESSAGES
		env = append(env, "LC_ALL=", "LANG="+all, "LC_CTYPE="+all)
	}
	return env
}

// watch waits for the command and ends it when it takes too long, prints too much or multiplies.
func (s *Space) watch(cmd *exec.Cmd, own *proc.Marked, said *collected, timeout *float64, over func() bool) (code int, wrong string, late bool) {
	pid, ended, started := cmd.Process.Pid, make(chan struct{}), time.Now()
	go func() {
		cmd.Wait()
		close(ended)
	}()
	defer func() { // also ends anything the command left in the background
		if late || said.size.Load() > mostOutput { // not one that multiplies or eats the memory: that ends at once
			proc.EndGroup(pid)
		}
		for range 5 { // more than once: new ones may start meanwhile
			if proc.KillGroup(pid) != nil {
				break
			}
		}
		own.End() // and what left the group
		<-ended
		s.OnChild(0)
	}()
	for {
		s.Beat(15, "tool")
		pause := 500 * time.Millisecond
		if time.Since(started) < 2*time.Second {
			pause = 100 * time.Millisecond
		}
		select {
		case <-ended:
			return proc.Code(cmd.ProcessState), "", false
		case <-time.After(pause):
		}
		if wrong := proc.Runaway(pid, own); wrong != "" {
			return RanAway, wrong, false
		}
		if said.size.Load() > mostOutput {
			return RanAway, "it printed more than 50 MB. Print only what is needed, with head, tail or grep", false
		}
		if spent := time.Since(started).Seconds(); spent > *timeout {
			return TimedOut, "", true
		} else if spent >= 1 && over() {
			*timeout = math.Round(spent)
			return TimedOut, "", true
		}
	}
}

// collected is what a command prints, read from its pipe while the command runs: only the beginning and the end, a command may print a lot.
type collected struct {
	read        *os.File
	size        atomic.Int64 // bytes printed so far
	first, last []byte
	done        chan struct{}
}

const eachEnd = 20_000 // bytes that are kept at each end

// heldOpen is how long the output is still read when all that could be found of the command has ended. What cleared its environment and left
// the group cannot be found, and may hold the pipe for ever.
const heldOpen = 2 * time.Second

func collect(read *os.File) *collected {
	c := &collected{read: read, done: make(chan struct{})}
	go func() {
		defer close(c.done)
		piece := make([]byte, 64<<10)
		for {
			n, err := read.Read(piece)
			c.size.Add(int64(n))
			room := min(eachEnd-len(c.first), n)
			c.first = append(c.first, piece[:room]...)
			c.last = append(c.last, piece[room:n]...)
			c.last = append(c.last[:0], c.last[max(0, len(c.last)-eachEnd):]...)
			if err != nil {
				return
			}
		}
	}()
	return c
}

func (c *collected) finish() {
	c.read.SetReadDeadline(time.Now().Add(heldOpen))
	<-c.done
}

// ends gives the first and the last 20000 bytes. Only after finish.
func (c *collected) ends() []byte {
	if c.size.Load() <= 2*eachEnd {
		return append(c.first, c.last...)
	}
	return slices.Concat(c.first, []byte("\n...\n"), c.last)
}

// probeFolder holds sitecustomize.py, which explains a failed assert of a Python check. It is outside the project; "" when there is no place for it.
func (s *Space) probeFolder() string {
	if s.probe != "" {
		if data, err := os.ReadFile(filepath.Join(s.probe, "sitecustomize.py")); err == nil && string(data) == probeCode {
			return s.probe
		}
	}
	s.probe = ""
	if home, err := os.UserCacheDir(); err == nil {
		// One for each version: two that ran at the same time wrote over each other's file, and a check ran with the wrong one.
		folder := filepath.Join(home, "untildone", fmt.Sprintf("probe-%x", sha256.Sum256([]byte(probeCode)))[:len("probe-")+12])
		if writeProbe(folder) == nil {
			s.probe = folder
			return folder
		}
	}
	if folder, err := os.MkdirTemp("", "untildone-probe-"); err == nil && writeProbe(folder) == nil {
		s.probe = folder
	}
	return s.probe
}

func writeProbe(folder string) error {
	path := filepath.Join(folder, "sitecustomize.py")
	if data, err := os.ReadFile(path); err == nil && string(data) == probeCode {
		return nil
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(folder, "new-")
	if err != nil {
		return err
	}
	_, err = temp.WriteString(probeCode)
	if closing := temp.Close(); err == nil {
		err = closing
	}
	if err == nil {
		err = os.Rename(temp.Name(), path)
	}
	if err != nil {
		os.Remove(temp.Name())
	}
	return err
}

package bench

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/KakkoiDev/untildone/internal/proc"
)

type seconds = float64

// verdict is what the hidden check says about a folder.
type verdict struct {
	failed  []int  // numbers of the lines
	late    int    // the first line that did not end in time
	said    string // by the first line that failed
	log     string // every line that failed, with what it said
	problem string // the check itself is broken
	stopped bool
}

// A program that is not there has nothing to do with the model. A shell function that the model was to write is "not found" too: a solution that
// passes tells the two apart.
var notThere = regexp.MustCompile(`(?m)^hidden-check: (?:line \d+: )?([^/\s:]+): command not found$`)

// check runs the hidden check in folder, one line after the other. The folder should be a copy: a check may change files.
func (c *Case) check(folder string, limit seconds, stop <-chan struct{}) (v verdict) {
	for _, l := range c.Lines {
		out, code, late := shell(l.Text, folder, c.Dir, limit, stop)
		select {
		case <-stop:
			return verdict{stopped: true}
		default:
		}
		if code == 0 && !late {
			continue
		}
		if len(v.failed) == 0 {
			v.said = out
		}
		v.failed = append(v.failed, l.N)
		how := fmt.Sprintf("exit %d", code)
		if late {
			how = fmt.Sprintf("not finished after %g s", limit)
		}
		v.log += fmt.Sprintf("line %d: %s\n%s\n%s\n", l.N, l.Text, how, strings.TrimSuffix(out, "\n")+"\n")
		if late && v.late == 0 {
			v.late = l.N
		}
		if found := notThere.FindStringSubmatch(out); found != nil && v.problem == "" {
			v.problem = fmt.Sprintf("line %d of %s cannot run: %s: command not found", l.N, checkFile, found[1])
		}
	}
	return v
}

// `python3 main.py | grep -q 42` must not fail by chance because grep ends first and the program writes into a closed pipe. So the pipe of grep and
// head is read to its end, as in a run (SPEC.md P91). On the line of the command: bash names lines in its errors.
const whole = `rest() { if [ -p /dev/stdin ]; then command head -c 50000000 <&0 > /dev/null 2>&1 & fi; }; ` +
	`grep() { command grep "$@"; local code=$? n=0 word; for word; do case "$word" in -*) ;; *) n=$((n + 1)) ;; esac; done; [ $n -lt 2 ] && rest; return $code; }; ` +
	`head() { command head "$@"; local code=$?; [ -f "${!#}" ] || rest; return $code; }; `

// shell runs a command like untildone runs the checks of TASK.md (SPEC.md 8.9), with $CASE besides. Its name in messages is `hidden-check`.
func shell(command, folder, caseDir string, limit seconds, stop <-chan struct{}) (out string, code int, late bool) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(limit*float64(time.Second)))
	defer cancel()
	go func() {
		select {
		case <-stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	// No file larger than 5 GB, as in a run.
	cmd := exec.CommandContext(ctx, "bash", "-c", `ulimit -f 5242880 2>/dev/null; exec bash -o pipefail -c "$1" hidden-check`, "hidden-check", whole+command)
	cmd.Dir = folder
	cmd.Env = checkEnv(caseDir, folder)
	said := &lastBytes{}
	cmd.Stdout, cmd.Stderr = said, said
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second // for what a program in the background still holds
	own, away := proc.FromNow(folder), ""
	cmd.Env = append(cmd.Env, own.Env())
	err := cmd.Start()
	if err == nil {
		ended, watched := make(chan struct{}), make(chan struct{})
		go func() {
			defer close(watched)
			away = runaway(cmd.Process.Pid, own, ended)
		}()
		err = cmd.Wait()
		close(ended)
		<-watched
		proc.KillGroup(cmd.Process.Pid)
		own.End() // and what left the group
	}
	if away != "" {
		return strings.TrimSuffix(said.String(), "\n") + "\n[stopped: " + away + "]\n", ranAway, false
	}
	if err == nil || errors.Is(err, exec.ErrWaitDelay) {
		return said.String(), cmd.ProcessState.ExitCode(), false
	}
	if cmd.ProcessState == nil {
		return err.Error(), 126, false
	}
	return said.String(), cmd.ProcessState.ExitCode(), errors.Is(ctx.Err(), context.DeadlineExceeded)
}

const ranAway = 125 // as in a run (internal/workspace)

// runaway ends a hidden check that multiplies or eats the memory, as a run does with the commands of a model, and says why. A program that is
// right for all that its run has seen can do that with the first input of the hidden check, and five minutes of it take the machine down.
func runaway(group int, own *proc.Marked, ended <-chan struct{}) string {
	for pause := 100 * time.Millisecond; ; pause = min(2*pause, 500*time.Millisecond) {
		select {
		case <-ended:
			return ""
		case <-time.After(pause):
		}
		if why := proc.Runaway(group, own); why != "" {
			for range 5 { // more than once: new ones may start meanwhile
				if proc.KillGroup(group) != nil {
					break
				}
			}
			own.End()
			return why
		}
	}
}

// checkEnv: messages in English, because one of them is read; the letters stay those of the user.
func checkEnv(caseDir, folder string) []string {
	env := slices.DeleteFunc(cleanEnv(nil), func(pair string) bool { return strings.HasPrefix(pair, "UNTILDONE_") }) // there may be a key in it
	env = append(env, "CASE="+caseDir, "PWD="+folder, "CI=1", "PAGER=cat", "GIT_PAGER=cat", "GIT_TERMINAL_PROMPT=0", "TERM=dumb", "PYTHONDONTWRITEBYTECODE=1",
		"DEBIAN_FRONTEND=noninteractive", "LC_MESSAGES=C", "LANGUAGE=")
	if all := os.Getenv("LC_ALL"); all != "" {
		env = append(env, "LC_ALL=", "LANG="+all, "LC_CTYPE="+all)
	}
	return env
}

// cleanEnv is the environment without what says where the bench was started, or where the cases are.
func cleanEnv(cases []string) (env []string) {
next:
	for _, pair := range os.Environ() {
		name, value, _ := strings.Cut(pair, "=")
		if name == "PWD" || name == "OLDPWD" || name == "_" {
			continue
		}
		for _, dir := range cases {
			if name != "PATH" && strings.Contains(value, dir) {
				continue next
			}
		}
		env = append(env, pair)
	}
	return env
}

// lastBytes keeps the end of what a program says, however much that is.
type lastBytes struct{ bytes.Buffer }

func (b *lastBytes) Write(p []byte) (int, error) {
	const most = 1 << 16
	b.Buffer.Write(p)
	if b.Len() > 2*most {
		b.Next(b.Len() - most)
	}
	return len(p), nil
}

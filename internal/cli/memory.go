package cli

import (
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// What was said about the model server in the last run of a folder counts again when nobody says otherwise. Without that, `rework` after
// a run with another server went to the default one, with its first model, which can be a large one that nobody wants loaded.
//
// The order: the command line, then the environment and the settings files, then the last run, then the default. The key is never kept.
//
// The records lie in the project folder, which may come from somebody else (see onlyUser): so an address counts only when it is on this
// machine, as the key goes to it, and a command that starts a server never does. Both are named instead, and the person types them.

func (a *Args) gave(name string) {
	if a.said == nil {
		a.said = map[string]bool{}
	}
	a.said[name] = true
}

func (a *Args) marks(name string, set func(string) error) func(string) error {
	return func(value string) error {
		a.gave(name)
		return set(value)
	}
}

// recall fills in from the last run what nobody said, and returns what was taken from there, written as options, and what was not because the
// person has to say it. A model belongs to its server: with another address it does not count.
func recall(a *Args, last *task.State) (taken, left []string) {
	if last == nil {
		return nil, nil
	}
	then := last.Config
	number := func(name string, now *int, before int, written string) {
		if !a.said[name] && before != 0 {
			*now = before
			taken = append(taken, name+" "+written)
		}
	}
	take := func(name string, now *string, before string) {
		if !a.said[name] && before != "" && *now != before {
			*now = before
			taken = append(taken, name+" "+py.Quote(before))
		}
	}
	if then.ShellPrefix != "" && !a.said["--shell-prefix"] { // without a word the commands of the model would leave the sandbox
		defer func() { left = append(left, "--shell-prefix "+py.Quote(then.ShellPrefix)) }()
	}
	if !onThisMachine(then.URL) && !a.said["--url"] && then.URL != "" {
		return nil, []string{"--url " + py.Quote(then.URL)}
	}
	take("--url", &a.URL, then.URL)
	if then.URL == "" || strings.TrimRight(a.URL, "/") == strings.TrimRight(then.URL, "/") {
		take("--model", &a.Model, then.Model)
		if !a.said["--server-cmd"] && then.ServerCmd != "" && then.ServerCmd != a.ServerCmd {
			left = append(left, "--server-cmd "+py.Quote(then.ServerCmd))
		}
		thought := strconv.Itoa(then.Think)
		if then.Think == llm.ThinkOn {
			thought = "on"
		}
		number("--ctx", &a.Ctx, then.CtxGiven, strconv.Itoa(then.CtxGiven))
		number("--think", &a.Think, then.Think, thought)
	}
	return taken, left
}

func onThisMachine(address string) bool {
	if !strings.Contains(address, "://") {
		address = "http://" + address
	}
	parsed, err := url.Parse(address)
	return err == nil && (parsed.Hostname() == "localhost" || net.ParseIP(parsed.Hostname()).IsLoopback())
}

// notTaken says what the person has to type again, and whether the run cannot begin without it: the default server would get the work.
func notTaken(left []string) (note string, ends bool) {
	if len(left) == 0 {
		return "", false
	}
	return "the last run here had " + strings.Join(left, " ") + ". That is not taken from a project folder, which may come from somebody else: type it again, or put it into your own settings", strings.HasPrefix(left[0], "--url")
}

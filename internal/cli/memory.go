package cli

import (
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

// recall fills in from the last run what nobody said, and returns what was taken from there, written as options. A model and the command
// that starts a server belong to their server: with another address they do not count.
func recall(a *Args, last *task.State) (taken []string) {
	if last == nil {
		return nil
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
	take("--url", &a.URL, then.URL)
	if then.URL == "" || strings.TrimRight(a.URL, "/") == strings.TrimRight(then.URL, "/") {
		take("--model", &a.Model, then.Model)
		take("--server-cmd", &a.ServerCmd, then.ServerCmd)
		thought := strconv.Itoa(then.Think)
		if then.Think == llm.ThinkOn {
			thought = "on"
		}
		number("--ctx", &a.Ctx, then.CtxGiven, strconv.Itoa(then.CtxGiven))
		number("--think", &a.Think, then.Think, thought)
	}
	return taken
}

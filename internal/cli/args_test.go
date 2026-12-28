package cli

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/tables"
)

// named gives the values the names argparse uses.
func (a *Args) named() map[string]any {
	task := any(a.Task)
	if !a.HasTask && a.Cmd == "run" {
		task = nil
	}
	protect := []any{}
	for _, p := range a.Protect {
		protect = append(protect, p)
	}
	dir := a.Dir
	action := any(a.Action)
	if a.Cmd == "queue" {
		dir = a.Folder
	}
	if a.Action == "" {
		action = nil
	}
	f := func(n int) any { return float64(n) }
	return map[string]any{"cmd": a.Cmd, "action": action, "task": task, "dir": dir, "check": a.Check, "url": a.URL, "model": a.Model, "server_cmd": a.ServerCmd,
		"shell_prefix": a.ShellPrefix, "hours": a.Hours, "attempts": f(a.Attempts), "effort": f(a.Effort), "rework": f(a.Rework), "ctx": f(a.Ctx), "turns": f(a.Turns),
		"stall_turns": f(a.StallTurns), "think": f(a.Think), "strict": a.Strict, "no_constrain": a.NoConstrain, "quiet": a.Quiet, "protect": protect,
		"command_seconds": a.CommandSeconds, "check_seconds": a.CheckSeconds, "first_token_seconds": a.FirstToken, "idle_seconds": a.IdleSeconds,
		"turn_seconds": a.TurnSecond, "goal": a.Goal, "out": a.Out, "force": a.Force, "first": a.First, "watch": a.Watch, "slice": a.Slice,
		"id": f(a.ID), "full": a.Full, "last": f(a.Last)}
}

// Lines that mean something now and were a mistake for Python: help is given behind a mistake, and `status` knows --dir.
var newer = map[string]bool{"run a --hours x -h": true, "status --dir d": true}

// Every line of testdata/args.json.bz2 was read by the first version (in Python). The texts of help and mistakes are our own.
func TestCommandLineIsReadAsPythonDoes(t *testing.T) {
	t.Setenv("UNTILDONE_URL", "")
	t.Setenv("UNTILDONE_MODEL", "")
	os.Unsetenv("UNTILDONE_URL")
	os.Unsetenv("UNTILDONE_MODEL")
	var cases []struct {
		Line     []string
		Code     *int
		Out, Err string
		Args     map[string]any
		Rest     []string
	}
	if err := json.Unmarshal(tables.Read(t, "testdata/args.json.bz2"), &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		a, rest, err := parse(c.Line)
		if newer[strings.Join(c.Line, " ")] {
			continue
		}
		code := 2
		if errors.As(err, new(shown)) {
			code = 0
		}
		if c.Code != nil {
			if err == nil || code != *c.Code {
				t.Errorf("%q: got %d %v, want %d", c.Line, code, err, *c.Code)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q: got %d %s\nwant %v", c.Line, code, err, c.Args)
			continue
		}
		got := a.named()
		for name, want := range c.Args {
			if !reflect.DeepEqual(got[name], want) {
				t.Errorf("%q: %s is %#v, want %#v", c.Line, name, got[name], want)
			}
		}
		if len(rest)+len(c.Rest) > 0 && !reflect.DeepEqual(rest, c.Rest) {
			t.Errorf("%q: rest is %q, want %q", c.Line, rest, c.Rest)
		}
	}
}

// Every command has a help that begins with what it is for and an example, fits a narrow terminal and names every option.
func TestTheHelpNamesEveryOption(t *testing.T) {
	top := commands(&Args{})
	all := []*command{top}
	for _, c := range top.subs {
		if !c.outside { // the bench tries its own
			all = append(all, c)
		}
	}
	for _, c := range top.subs {
		all = append(all, c.subs...)
	}
	for _, c := range all {
		text := helpText(c.file)
		lines := strings.Split(text, "\n")
		if c.name != "_work" && !slices.ContainsFunc(lines[:4], func(line string) bool { return line == "EXAMPLES" }) {
			t.Errorf("%s: no example at the start", c.prog)
		}
		for _, line := range lines {
			if len([]rune(line)) > 80 {
				t.Errorf("%s: too long: %s", c.prog, line)
			}
		}
		for _, o := range append(c.options, option{name: "--help", also: "-h"}) {
			line := o.name
			if o.also != "" {
				line = o.also + ", " + o.name
			}
			if !strings.Contains(text, "\n  "+line) && c.name != "_work" {
				t.Errorf("%s: %s is not in the help", c.prog, line)
			}
		}
		for _, s := range c.subs {
			if s.name != "_work" && !strings.Contains(text, "\n  "+s.name+" ") {
				t.Errorf("%s: %s is not in the help", c.prog, s.name)
			}
		}
	}
}

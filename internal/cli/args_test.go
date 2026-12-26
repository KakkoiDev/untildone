package cli

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"testing"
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
		"shell_prefix": a.ShellPrefix, "hours": a.Hours, "attempts": f(a.Attempts), "effort": f(a.Effort), "ctx": f(a.Ctx), "turns": f(a.Turns),
		"stall_turns": f(a.StallTurns), "think": f(a.Think), "strict": a.Strict, "no_constrain": a.NoConstrain, "quiet": a.Quiet, "protect": protect,
		"command_seconds": a.CommandSeconds, "check_seconds": a.CheckSeconds, "first_token_seconds": a.FirstToken, "idle_seconds": a.IdleSeconds,
		"turn_seconds": a.TurnSecond, "goal": a.Goal, "out": a.Out, "force": a.Force, "first": a.First, "watch": a.Watch, "slice": a.Slice,
		"id": f(a.ID), "full": a.Full, "last": f(a.Last)}
}

// Every line of testdata/args.json was read by the Python version.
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
	data, err := os.ReadFile("testdata/args.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		a, rest, err := parse(c.Line)
		var wrong *usageError
		var text shown
		out, code, failed := "", 0, ""
		if errors.As(err, &wrong) {
			code, failed = 2, wrong.Error()
		} else if errors.As(err, &text) {
			out = string(text)
		} else if err != nil {
			t.Errorf("%q: %v", c.Line, err)
		}
		if c.Code != nil {
			if err == nil || code != *c.Code || out != c.Out || failed != c.Err {
				t.Errorf("%q: got %d %q %q\nwant %d %q %q", c.Line, code, out, failed, *c.Code, c.Out, c.Err)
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

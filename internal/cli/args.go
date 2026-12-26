package cli

import (
	"embed"
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The command line, read the way Python's argparse reads it: options and words in any order, `--opt value` and
// `--opt=value`, any beginning of an option that is clear, `--` before words that start with a dash. The help is in help/.

//go:embed help/*.txt
var helpFiles embed.FS

// Args is everything that can be said on the command line.
type Args struct {
	Cmd, Action string

	Task    string // run, check, queue add
	HasTask bool
	Dir     string
	Check   string
	URL     string
	Model   string

	ServerCmd, ShellPrefix              string
	Hours                               float64
	Attempts, Effort, Ctx               int
	Turns, StallTurns, Think            int
	Strict, NoConstrain, Quiet          bool
	Protect                             []string
	CommandSeconds, CheckSeconds        float64
	FirstToken, IdleSeconds, TurnSecond float64

	Goal, Out string // draft
	Force     bool

	Folder       string // queue
	First, Watch bool
	Slice        float64
	ID           int

	Full bool // log
	Last int
}

// usageError is a typing mistake: shown with the usage of the command, exit code 2.
type usageError struct{ file, prog, text string }

func (e *usageError) Error() string {
	text := helpText(e.file)
	usage, _, _ := strings.Cut(text, "\n\n")
	return strings.TrimRight(usage, "\n") + "\n" + e.prog + ": error: " + e.text + "\n"
}

// shown is --help or --version: print it and stop.
type shown string

func (s shown) Error() string { return string(s) }

func helpText(file string) string {
	text, err := helpFiles.ReadFile("help/" + file + ".txt")
	if err != nil {
		panic(err)
	}
	return string(text)
}

type option struct {
	name string
	flag *bool              // an option without a value
	set  func(string) error // an option with one, or a word
}

type command struct {
	file, prog string
	options    []option
	words      []option // in their order
	optional   bool     // the words may be missing
	subs       []*command
	name       string
	need       bool // one of subs has to follow
	chosen     *string
	subsName   string
}

func (c *command) fail(format string, args ...any) error {
	return &usageError{c.file, c.prog, fmt.Sprintf(format, args...)}
}

func text(to *string) func(string) error {
	return func(value string) error { *to = value; return nil }
}

func number(to *int) func(string) error {
	return func(value string) error {
		n, err := strconv.Atoi(digits(value))
		if err != nil {
			return fmt.Errorf("invalid int value: %s", py.Repr(value))
		}
		*to = n
		return nil
	}
}

func decimal(to *float64) func(string) error {
	return func(value string) error {
		n, err := strconv.ParseFloat(digits(value), 64)
		if err != nil && !math.IsInf(n, 0) || math.IsNaN(n) || strings.ContainsAny(value, "xXpP") {
			return fmt.Errorf("invalid float value: %s", py.Repr(value))
		}
		*to = min(max(n, -1e12), 1e12) // "inf" is a time, too, but not a number in a JSON file
		return nil
	}
}

// digits takes away what Python allows in a number and Go does not.
func digits(value string) string {
	return regexp.MustCompile(`(\d)_(\d)`).ReplaceAllString(strings.TrimSpace(value), "$1$2")
}

func env(name, otherwise string) string {
	if value, ok := os.LookupEnv(name); ok {
		return value
	}
	return otherwise
}

// commands describes the whole command line, with the defaults filled into a.
func commands(a *Args) *command {
	server := func() []option {
		a.URL, a.Model = env("UNTILDONE_URL", "http://127.0.0.1:11434/v1"), env("UNTILDONE_MODEL", "")
		return []option{{name: "--url", set: text(&a.URL)}, {name: "--model", set: text(&a.Model)}}
	}
	dir := option{name: "--dir", set: text(&a.Dir)}
	check := option{name: "--check", set: text(&a.Check)}
	task := []option{{name: "task", set: func(value string) error { a.Task, a.HasTask = value, true; return nil }}}
	a.Dir, a.Effort, a.Turns, a.StallTurns = ".", 30, 8, 4
	a.CommandSeconds, a.CheckSeconds, a.FirstToken, a.IdleSeconds, a.TurnSecond = 120, 300, 180, 45, 300
	a.Out, a.Slice = "TASK.md", 1

	run := &command{name: "run", words: task, optional: true, options: append([]option{check, dir}, append(server(),
		option{name: "--server-cmd", set: text(&a.ServerCmd)},
		option{name: "--hours", set: decimal(&a.Hours)},
		option{name: "--attempts", set: number(&a.Attempts)},
		option{name: "--effort", set: number(&a.Effort)},
		option{name: "--strict", flag: &a.Strict},
		option{name: "--protect", set: func(value string) error { a.Protect = append(a.Protect, value); return nil }},
		option{name: "--ctx", set: number(&a.Ctx)},
		option{name: "--shell-prefix", set: text(&a.ShellPrefix)},
		option{name: "--turns", set: number(&a.Turns)},
		option{name: "--stall-turns", set: number(&a.StallTurns)},
		option{name: "--command-seconds", set: decimal(&a.CommandSeconds)},
		option{name: "--check-seconds", set: decimal(&a.CheckSeconds)},
		option{name: "--first-token-seconds", set: decimal(&a.FirstToken)},
		option{name: "--idle-seconds", set: decimal(&a.IdleSeconds)},
		option{name: "--turn-seconds", set: decimal(&a.TurnSecond)},
		option{name: "--think", set: number(&a.Think)},
		option{name: "--no-constrain", flag: &a.NoConstrain},
		option{name: "--quiet", flag: &a.Quiet})...)}
	draft := &command{name: "draft", words: []option{{name: "goal", set: text(&a.Goal)}}, optional: true,
		options: append([]option{{name: "--out", set: text(&a.Out)}, {name: "--force", flag: &a.Force}, dir}, server()...)}
	queue := &command{name: "queue", chosen: &a.Action, subsName: "action", subs: []*command{
		{name: "add", words: task, options: []option{{name: "--dir", set: text(&a.Folder)}, check, {name: "--first", flag: &a.First}}},
		{name: "run", options: []option{{name: "--slice", set: decimal(&a.Slice)}, {name: "--watch", flag: &a.Watch}}},
		{name: "stop"},
		{name: "remove", words: []option{{name: "id", set: number(&a.ID)}}},
	}}
	top := &command{name: "untildone", file: "top", prog: "untildone", chosen: &a.Cmd, subsName: "cmd", need: true, subs: []*command{
		run, draft,
		{name: "check", words: task, optional: true, options: []option{dir}},
		queue,
		{name: "log", options: []option{dir, {name: "--full", flag: &a.Full}, {name: "--last", set: number(&a.Last)}}},
		{name: "status", words: []option{{name: "dir", set: text(&a.Dir)}}, optional: true},
		{name: "_work", words: []option{{name: "dir", set: text(&a.Dir)}}},
	}}
	for _, sub := range top.subs {
		sub.file, sub.prog = strings.TrimPrefix(sub.name, "_"), "untildone "+sub.name
	}
	for _, sub := range queue.subs {
		sub.file, sub.prog = "queue-"+sub.name, "untildone queue "+sub.name
	}
	return top
}

// parse reads the command line. rest are the options it does not know.
func parse(argv []string) (a *Args, rest []string, err error) {
	a = &Args{}
	rest, err = commands(a).read(argv)
	if a.Cmd == "check" && !a.HasTask {
		a.Task = "TASK.md"
	}
	return a, rest, err
}

var negative = regexp.MustCompile(`^-\d+$|^-\d*\.\d+$`)

// find returns the options that arg can mean, and the value when it is part of arg. isWord: it is no option at all.
func (c *command) find(arg string) (found []option, value string, hasValue, isWord bool) {
	if len(arg) < 2 || arg[0] != '-' {
		return nil, "", false, true
	}
	name, value, hasValue := strings.Cut(arg, "=")
	all := append([]option{{name: "--help"}}, c.options...)
	if c.file == "top" {
		all = append(all, option{name: "--version"})
	}
	for _, o := range all {
		if o.name == arg {
			return []option{o}, "", false, false
		}
		if o.name == name {
			return []option{o}, value, true, false
		}
	}
	if strings.HasPrefix(arg, "-h") {
		return all[:1], "", false, false
	}
	for _, o := range all {
		if strings.HasPrefix(arg, "--") && strings.HasPrefix(o.name, name) {
			found = append(found, o)
		}
	}
	return found, value, hasValue, len(found) == 0 && (negative.MatchString(arg) || strings.Contains(arg, " "))
}

func (c *command) read(argv []string) (rest []string, err error) {
	words, wordsOnly := c.words, false
	for i := 0; i < len(argv); i++ {
		arg := argv[i]
		if arg == "--" && !wordsOnly {
			wordsOnly = true
			continue
		}
		found, value, hasValue, isWord := c.find(arg)
		if wordsOnly || isWord {
			if c.subs != nil {
				return c.sub(rest, arg, argv[i+1:])
			}
			if len(words) == 0 {
				rest = append(rest, arg)
				continue
			}
			if err := words[0].set(arg); err != nil {
				return rest, c.fail("argument %s: %v", words[0].name, err)
			}
			words = words[1:]
			continue
		}
		if len(found) == 0 {
			rest = append(rest, arg)
			continue
		}
		if len(found) > 1 {
			names := []string{}
			for _, o := range found {
				names = append(names, o.name)
			}
			return rest, c.fail("ambiguous option: %s could match %s", arg, strings.Join(names, ", "))
		}
		o := found[0]
		if o.set == nil && hasValue {
			shownName := map[string]string{"--help": "-h/--help"}[o.name]
			if shownName == "" {
				shownName = o.name
			}
			return rest, c.fail("argument %s: ignored explicit argument %s", shownName, py.Repr(value))
		}
		switch {
		case o.name == "--help":
			return rest, shown(helpText(c.file))
		case o.name == "--version":
			return rest, shown("untildone " + Version + "\n")
		case o.flag != nil:
			*o.flag = true
			continue
		}
		if !hasValue {
			if i+1 < len(argv) && argv[i+1] != "--" {
				_, _, _, isWord = c.find(argv[i+1])
			}
			if i+1 >= len(argv) || argv[i+1] == "--" || !isWord {
				return rest, c.fail("argument %s: expected one argument", o.name)
			}
			i++
			value = argv[i]
		}
		if err := o.set(value); err != nil {
			return rest, c.fail("argument %s: %v", o.name, err)
		}
	}
	if len(words) > 0 && !c.optional {
		return rest, c.fail("the following arguments are required: %s", words[0].name)
	}
	if c.need {
		return rest, c.fail("the following arguments are required: %s", c.subsName)
	}
	return rest, nil
}

func (c *command) sub(rest []string, name string, argv []string) ([]string, error) {
	names := []string{}
	for _, s := range c.subs {
		if s.name == name {
			*c.chosen = name
			more, err := s.read(argv)
			return append(rest, more...), err
		}
		names = append(names, py.Repr(s.name))
	}
	return rest, c.fail("argument %s: invalid choice: %s (choose from %s)", c.subsName, py.Repr(name), strings.Join(names, ", "))
}

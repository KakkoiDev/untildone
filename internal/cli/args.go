package cli

import (
	"embed"
	"errors"
	"fmt"
	"math"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/meant"
	"github.com/KakkoiDev/untildone/internal/py"
)

// The command line, read the way Python's argparse reads it: options and words in any order, `--opt value` and
// `--opt=value`, any beginning of an option that is clear, `--` before words that start with a dash. The help is in help/.
// Besides, options may stand before the command, --help works behind every mistake, and a mistake names what was meant.

//go:embed help/*.txt
var helpFiles embed.FS

// Args is everything that can be said on the command line.
type Args struct {
	Cmd, Action string

	Task    string // run, check, queue add
	HasTask bool
	AGoal   bool // Task is the goal itself, whatever is called like that in this folder (isGoal)
	Dir     string
	Check   string
	URL     string
	Model   string

	ServerCmd, ShellPrefix              string
	Hours                               float64
	Attempts, Effort, Rework, Ctx       int
	Turns, StallTurns, Think            int
	Strict, NoConstrain, Quiet, Fresh   bool
	Protect                             []string
	CommandSeconds, CheckSeconds        float64
	Accept                              bool // queue rework: the checks that are there are right
	Drafted                             bool // the TASK.md is from `untildone draft`, and nobody said that its checks are right
	OwnCommand, OwnCheck                bool // the person set these limits
	FirstToken, IdleSeconds, TurnSecond float64

	Goal, Out string // draft
	Force     bool

	Search, SearchURL, Answers string // plan
	NoSearch                   bool

	Folder       string // queue
	First, Watch bool
	Slice        float64
	ID, Other    int
	Place        string

	said map[string]bool // the server options that were given, on the command line, by the environment or in a file (memory.go)

	Said string // rework
	Step int

	Full bool // log
	Last int

	JSON, DryRun, NoInput, NoColor bool
	KeyFile                        string // --api-key-file; APIKey is what is in it, or in the environment
	APIKey                         string
	Text                           []byte   // what came through stdin, when Task is "-"
	Outside                        []string // everything behind `bench` or `ui`

	empty string                // --check or --dir that was given with nothing in it
	at    *command              // the last command that was named
	again func() (*Args, error) // not nil: the file of the project was left out, because the last run was killed and the model may have changed it
}

// usageError is a typing mistake: said in plain words, with the way to the help; exit code 2.
type usageError struct {
	file, prog, text string
	brief            bool // something is missing: show how it is used
	command          bool // the command itself is wrong, so there is no help for it
}

func (e *usageError) Error() string {
	out := e.prog + ": " + e.text + "\n"
	if e.brief {
		use, _, _ := strings.Cut(helpText(e.file), "\nOPTIONS\n")
		out += "\n" + strings.TrimRight(use, "\n") + "\n\n"
	}
	return out + "More: " + e.prog + " --help\n"
}

// Usage is only what is wrong, for the bench.
func (e *usageError) Usage() string { return e.text }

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
	also string             // its one letter
	full bool               // only as a whole: newer than the others, whose beginnings must keep their meaning
	flag *bool              // an option without a value
	set  func(string) error // an option with one, or a word
	need func() bool        // a word that only some lines have; nil: all
}

type command struct {
	file, prog string
	options    []option
	words      []option // in their order
	optional   bool     // the words may be missing
	subs       []*command
	name       string
	need       bool // one of subs has to follow
	outside    bool // it reads its words itself
	args       *Args
	chosen     *string
}

func (c *command) fail(format string, args ...any) error {
	return &usageError{file: c.file, prog: c.prog, text: fmt.Sprintf(format, args...)}
}

func text(to *string) func(string) error {
	return func(value string) error { *to = value; return nil }
}

// These two take a number.
func number(to *int) func(string) error {
	return func(value string) error {
		n, err := strconv.Atoi(digits(value))
		if err != nil {
			return fmt.Errorf("takes a whole number, not %s", py.Repr(value))
		}
		*to = n
		return nil
	}
}

// stepNumber takes the number of a step. 0 is how no --step is written here: said, it was the same as no word at all, and the words and the
// check of the person went to every step.
func stepNumber(to *int) func(string) error {
	return func(value string) error {
		if err := number(to)(value); err != nil {
			return err
		}
		if *to < 1 {
			return fmt.Errorf("is the number of a step, from 1 on, not %s", py.Repr(value))
		}
		return nil
	}
}

// thinking takes on, off or a number of characters.
func thinking(to *int) func(string) error {
	return func(value string) error {
		switch strings.ToLower(strings.TrimSpace(value)) {
		case "on":
			*to = llm.ThinkOn
			return nil
		case "off":
			*to = 0
			return nil
		}
		n, err := strconv.Atoi(digits(value))
		if err != nil {
			return fmt.Errorf("takes on, off or a number of characters, not %s", py.Repr(value))
		}
		if n < 0 {
			return fmt.Errorf("cannot be less than 0, and it is %d", n)
		}
		*to = n
		return nil
	}
}

func decimal(to *float64) func(string) error {
	return func(value string) error {
		n, err := strconv.ParseFloat(digits(value), 64)
		if err != nil && !math.IsInf(n, 0) || math.IsNaN(n) || strings.ContainsAny(value, "xXpP") {
			return fmt.Errorf("takes a number, not %s", py.Repr(value))
		}
		*to = min(max(n, -1e12), 1e12) // "inf" is a time, too, but not a number in a JSON file
		return nil
	}
}

// beside: the place of `queue move` is next to another task.
func (a *Args) beside() bool { return a.Place == "before" || a.Place == "after" }

// place is where `queue move` puts a task.
func place(to *string) func(string) error {
	names := []string{"first", "last", "up", "down", "before", "after"}
	return func(value string) error {
		if !slices.Contains(names, value) {
			text := fmt.Sprintf("is one of %s, not %s", strings.Join(names, ", "), py.Repr(value))
			if near := meant.For(value, names); near != "" {
				text += ". Did you mean: " + near
			}
			return errors.New(text)
		}
		*to = value
		return nil
	}
}

// digits takes away what Python allows in a number and Go does not.
func digits(value string) string {
	return regexp.MustCompile(`(\d)_(\d)`).ReplaceAllString(strings.TrimSpace(value), "$1$2")
}

func env(name, otherwise string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return otherwise
}

// bare is the address of a server without a name, a password and what comes behind a question mark. No request has them (llm.New), and the address
// goes into the records, the report and what is printed.
func bare(address string) string {
	whole := address
	if !strings.Contains(address, "://") {
		whole = "http://" + address
	}
	u, err := url.Parse(whole)
	if err != nil || u.Host == "" || u.User == nil && u.RawQuery == "" && u.Fragment == "" {
		return address
	}
	u.User, u.RawQuery, u.Fragment = nil, "", ""
	return u.String()
}

// tooSmall names an option of `run` whose number makes no sense: with it the run would end, or give up, before it began.
// Of --hours, --attempts and --effort 0 means that there is no limit. Of the three below it would mean that nothing may take any time.
func tooSmall(a *Args) string {
	for _, o := range []struct {
		name  string
		value float64
	}{{"--hours", a.Hours}, {"--attempts", float64(a.Attempts)}, {"--effort", float64(a.Effort)}, {"--rework", float64(a.Rework)}, {"--ctx", float64(a.Ctx)}, {"--turns", float64(a.Turns)},
		{"--stall-turns", float64(a.StallTurns)}, {"--command-seconds", a.CommandSeconds}, {"--check-seconds", a.CheckSeconds},
		{"--first-token-seconds", a.FirstToken}, {"--idle-seconds", a.IdleSeconds}, {"--turn-seconds", a.TurnSecond}, {"--slice", a.Slice}} {
		if o.value == 0 && slices.Contains([]string{"--turns", "--command-seconds", "--check-seconds"}, o.name) {
			return o.name + " cannot be 0"
		}
		if o.value < 0 {
			return fmt.Sprintf("%s cannot be less than 0, and it is %v", o.name, o.value)
		}
	}
	return ""
}

// commands describes the whole command line, with the defaults filled into a.
func commands(a *Args) *command {
	server := func() []option {
		a.URL, a.Model = bare(env("UNTILDONE_URL", "http://127.0.0.1:11434/v1")), env("UNTILDONE_MODEL", "")
		for name, variable := range map[string]string{"--url": "UNTILDONE_URL", "--model": "UNTILDONE_MODEL"} {
			if os.Getenv(variable) != "" {
				a.gave(name)
			}
		}
		return []option{{name: "--url", set: a.marks("--url", func(value string) error { a.URL = bare(value); return nil })}, {name: "--model", set: a.marks("--model", text(&a.Model))}, {name: "--api-key-file", full: true, set: text(&a.KeyFile)}}
	}
	// filled notes a value with nothing in it: refused where the line is carried out, not where it is read (see args_test.go).
	filled := func(name string, set func(string) error) func(string) error {
		return func(value string) error {
			if strings.TrimSpace(value) == "" {
				a.empty = name
			}
			return set(value)
		}
	}
	dir := option{name: "--dir", set: filled("--dir", text(&a.Dir))}
	check := option{name: "--check", set: filled("--check", func(value string) error {
		if a.Check != "" && a.Check != value { // the first one would be dropped without a word
			return errors.New("is given twice, and one check is taken. To require both: --check 'ONE && TWO'")
		}
		a.Check = value
		return nil
	})}
	force := option{name: "--force", also: "-f", flag: &a.Force}
	dry := option{name: "--dry-run", also: "-n", full: true, flag: &a.DryRun}
	asJSON := option{name: "--json", full: true, flag: &a.JSON}
	task := []option{{name: "task", set: func(value string) error { a.Task, a.HasTask = value, true; return nil }}}
	a.Dir, a.Effort, a.Rework, a.Turns, a.StallTurns = ".", 30, 2, 8, 4
	a.CommandSeconds, a.CheckSeconds, a.FirstToken, a.IdleSeconds, a.TurnSecond = 120, 300, 180, 45, 300
	a.Out, a.Slice = "TASK.md", 1

	run := &command{name: "run", words: task, optional: true, options: append([]option{check, dir}, append(server(),
		option{name: "--server-cmd", set: a.marks("--server-cmd", text(&a.ServerCmd))},
		option{name: "--hours", set: decimal(&a.Hours)},
		option{name: "--attempts", set: number(&a.Attempts)},
		option{name: "--effort", set: number(&a.Effort)},
		option{name: "--rework", set: number(&a.Rework)},
		option{name: "--strict", flag: &a.Strict},
		option{name: "--protect", set: func(value string) error { a.Protect = append(a.Protect, value); return nil }},
		option{name: "--ctx", set: a.marks("--ctx", number(&a.Ctx))},
		option{name: "--shell-prefix", set: a.marks("--shell-prefix", text(&a.ShellPrefix))},
		option{name: "--turns", set: number(&a.Turns)},
		option{name: "--stall-turns", set: number(&a.StallTurns)},
		option{name: "--command-seconds", set: func(value string) error { a.OwnCommand = true; return decimal(&a.CommandSeconds)(value) }},
		option{name: "--check-seconds", set: func(value string) error { a.OwnCheck = true; return decimal(&a.CheckSeconds)(value) }},
		option{name: "--first-token-seconds", set: decimal(&a.FirstToken)},
		option{name: "--idle-seconds", set: decimal(&a.IdleSeconds)},
		option{name: "--turn-seconds", set: decimal(&a.TurnSecond)},
		option{name: "--think", set: a.marks("--think", thinking(&a.Think))},
		option{name: "--no-constrain", flag: &a.NoConstrain},
		option{name: "--quiet", also: "-q", flag: &a.Quiet}, option{name: "--fresh", full: true, flag: &a.Fresh}, dry)...)}
	again := &command{name: "rework", optional: true, words: []option{{name: "what is wrong", set: text(&a.Said)}},
		options: append(slices.DeleteFunc(slices.Clone(run.options), func(o option) bool {
			return o.name == "--fresh" || o.name == "--dry-run" || o.name == "--protect"
		}), option{name: "--step", full: true, set: stepNumber(&a.Step)})}
	draft := &command{name: "draft", words: []option{{name: "goal", set: func(value string) error {
		if strings.TrimSpace(value) == "" {
			return errors.New(`is empty. Say what you want, in quotes; for a sample TASK.md to fill in: untildone draft`)
		}
		a.Goal = value
		return nil
	}}}, optional: true,
		options: append([]option{{name: "--out", set: text(&a.Out)}, force, dir}, server()...)}
	a.Search, a.SearchURL = env("UNTILDONE_SEARCH", "auto"), env("UNTILDONE_SEARCH_URL", "")
	plan := &command{name: "plan", optional: true, words: []option{{name: "problem", set: text(&a.Said)}}, options: append([]option{dir, {name: "--answers", set: text(&a.Answers)}}, append(server(),
		option{name: "--search", set: func(value string) error { a.Search, a.NoSearch = value, false; return nil }}, // the last one counts
		option{name: "--search-url", set: text(&a.SearchURL)}, option{name: "--no-search", flag: &a.NoSearch})...)}
	queue := &command{name: "queue", options: []option{asJSON}, chosen: &a.Action, subs: []*command{
		{name: "add", words: task, options: []option{{name: "--dir", set: filled("--dir", text(&a.Folder))}, check, {name: "--first", flag: &a.First}}},
		{name: "run", options: []option{{name: "--slice", set: decimal(&a.Slice)}, {name: "--watch", flag: &a.Watch}}},
		{name: "stop"},
		{name: "remove", words: []option{{name: "id", set: number(&a.ID)}}, options: []option{force, dry}},
		{name: "rework", words: []option{{name: "id", set: number(&a.ID)}, {name: "what is wrong", set: text(&a.Said), need: func() bool { return false }}},
			options: []option{{name: "--step", full: true, set: stepNumber(&a.Step)}, check, {name: "--accept", full: true, flag: &a.Accept}}},
		{name: "move", words: []option{{name: "id", set: number(&a.ID)}, {name: "place", set: place(&a.Place)},
			{name: "other id", set: func(value string) error {
				if !a.beside() {
					return fmt.Errorf("goes only with before and after, not with %s", a.Place)
				}
				return number(&a.Other)(value)
			}, need: a.beside}}},
	}}
	top := &command{name: "untildone", file: "top", prog: "untildone", chosen: &a.Cmd, need: true, subs: []*command{
		run, again, draft, plan,
		{name: "check", words: task, optional: true, options: []option{dir}},
		queue,
		{name: "log", options: []option{dir, {name: "--full", flag: &a.Full}, {name: "--last", set: number(&a.Last)}, asJSON}},
		{name: "status", words: []option{{name: "dir", set: filled("FOLDER", text(&a.Dir))}}, optional: true, options: []option{dir, asJSON}},
		{name: "bench", outside: true},
		{name: "ui", outside: true},
		{name: "_work", words: []option{{name: "dir", set: text(&a.Dir)}}},
	}}
	for _, sub := range top.subs {
		sub.file, sub.prog = strings.TrimPrefix(sub.name, "_"), "untildone "+sub.name
	}
	for _, sub := range queue.subs {
		sub.file, sub.prog = "queue-"+sub.name, "untildone queue "+sub.name
	}
	for _, c := range append(append([]*command{top}, top.subs...), queue.subs...) {
		c.args = a
		c.options = append(c.options, option{name: "--no-color", full: true, flag: &a.NoColor}, option{name: "--no-input", full: true, flag: &a.NoInput})
	}
	return top
}

// parse reads the command line. rest are the options it does not know.
func parse(argv []string) (a *Args, rest []string, err error) { return parseWith(argv, nil) }

// parseWith lets defaults change what an option is when it is not given.
func parseWith(argv []string, defaults func(top *command) error) (a *Args, rest []string, err error) {
	a = &Args{}
	top := commands(a)
	if defaults != nil {
		if err := defaults(top); err != nil {
			return a, nil, err
		}
	}
	rest, err = top.read(argv)
	if a.Cmd == "check" && !a.HasTask {
		a.Task = "TASK.md"
	}
	var wrong *usageError
	if errors.As(err, &wrong) && !wrong.command { // --help added to a line that does not work yet
		for _, arg := range argv {
			if arg == "--" {
				break
			}
			if arg == "-h" || arg == "--help" {
				return a, rest, shown(helpText(wrong.file))
			}
		}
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
		if o.name == arg || o.also == arg && arg != "" {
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
		if !o.full && strings.HasPrefix(arg, "--") && strings.HasPrefix(o.name, name) {
			found = append(found, o)
		}
	}
	return found, value, hasValue, len(found) == 0 && (negative.MatchString(arg) || strings.Contains(arg, " "))
}

func (c *command) read(argv []string) (rest []string, err error) {
	c.args.at = c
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
				return c.sub(arg, argv[i+1:])
			}
			if len(words) == 0 {
				rest = append(rest, arg)
				continue
			}
			if err := words[0].set(arg); err != nil {
				return rest, c.fail("%s %v", strings.ToUpper(words[0].name), err)
			}
			words = words[1:]
			continue
		}
		if len(found) == 0 && c.subs != nil { // perhaps the command, which comes later, knows it
			for k := i; k < len(argv); k++ {
				if c.has(argv[k]) {
					return c.sub(argv[k], append(slices.Clone(argv[i:k]), argv[k+1:]...))
				}
			}
			if rest = append(rest, argv[i:]...); c.need {
				return rest, c.unknown(rest, nil)
			}
			return rest, nil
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
			return rest, c.fail("%s can mean %s: write it in full", arg, strings.Join(names, ", "))
		}
		o := found[0]
		if o.set == nil && hasValue {
			return rest, c.fail("%s takes no value, so not %s", o.name, py.Repr(value))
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
				return rest, c.fail("%s needs a value after it. If the value begins with a dash: %s=VALUE", o.name, o.name)
			}
			i++
			value = argv[i]
		}
		if err := o.set(value); err != nil {
			return rest, c.fail("%s %v", o.name, err)
		}
	}
	if len(words) > 0 && !c.optional && (words[0].need == nil || words[0].need()) {
		wrong := &usageError{file: c.file, prog: c.prog, text: strings.ToUpper(words[0].name) + " is missing", brief: true}
		return rest, wrong
	}
	if c.need && len(rest) == 0 {
		return rest, errNothing
	}
	return rest, nil
}

// errNothing: `untildone` alone.
var errNothing = errors.New("nothing was asked")

func (c *command) has(name string) bool {
	return slices.ContainsFunc(c.subs, func(s *command) bool { return s.name == name })
}

func (c *command) sub(name string, argv []string) ([]string, error) {
	for _, s := range c.subs {
		if s.name == name {
			*c.chosen = name
			if s.outside {
				c.args.at, c.args.Outside = s, argv
				return nil, nil
			}
			return s.read(argv)
		}
	}
	if name == "help" { // `help queue add` is `queue add --help`
		return c.read(append(slices.Clone(argv), "--help"))
	}
	return nil, &usageError{file: c.file, prog: c.prog, text: c.noCommand(name), command: true}
}

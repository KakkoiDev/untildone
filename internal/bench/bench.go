// Package bench is `untildone bench`: how reliable is a model, with a setup, at tasks like those of the user.
//
// It knows untildone only from the outside: it starts the program and reads the files and exit codes of SPEC.md. So it cannot flatter the engine, and it
// can run another version of it.
package bench

import (
	"cmp"
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/KakkoiDev/untildone/internal/workspace"
	"io"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/KakkoiDev/untildone/internal/meant"
	"github.com/KakkoiDev/untildone/internal/py"
)

//go:embed help/*.txt
var helpFiles embed.FS

type runOptions struct {
	cases, models []string
	runs, jobs    int
	out, work     string
	bin, url      string
	hours         float64
	hoursGiven    bool // on the command line
	checkSeconds  float64
	json, quiet   bool
	extra         []string // for `untildone run`
	keyFile       string
	fromFile      []string // what the file of the user has set
	known         []string // folders of the cases
	terminal      bool
}

// usageError is a typing mistake: exit code 2.
type usageError struct{ command, text string }

func (e *usageError) Error() string {
	return e.text + "\nMore: untildone bench " + strings.TrimSpace(e.command+" --help")
}

// Main runs `untildone bench ...` and returns the exit code: 0 done, 1 done but some case or run could not be used, 2 a typing mistake,
// 3 it could not run, 130 interrupted. settings gives what the user has in the settings file, as options of `untildone run`; page shows a
// long text to a person at a terminal, and prints it otherwise.
func Main(argv []string, settings func() ([]string, error), page func(text string, ask bool)) int {
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE, syscall.SIGHUP) // a closed terminal is no reason to stop, and is not passed on
	if len(argv) == 2 && argv[0] == "_go" {
		return goOn(argv[1], settings)
	}
	code, err := dispatch(argv, settings, page)
	if err != nil {
		fmt.Fprintln(os.Stderr, "untildone bench: "+plain(err.Error()))
	}
	return code
}

var commands = []string{"init", "check", "run", "show", "compare"}

// other words that people type for our commands
var synonyms = map[string]string{"start": "run", "go": "run", "continue": "run", "report": "show", "status": "show", "results": "show", "list": "show", "diff": "compare",
	"test": "check", "verify": "check", "new": "init", "create": "init"}

func dispatch(argv []string, settings func() ([]string, error), page func(string, bool)) (int, error) {
	if len(argv) > 0 && strings.HasPrefix(argv[0], "-") && argv[0] != "-h" && argv[0] != "--help" { // options may stand before the command
		if at := slices.IndexFunc(argv, func(word string) bool { return slices.Contains(commands, word) }); at > 0 {
			argv = append([]string{argv[at]}, slices.Delete(slices.Clone(argv), at, at+1)...)
		}
	}
	command, rest := "", argv
	if len(argv) > 0 {
		command, rest = argv[0], argv[1:]
	}
	if command == "help" && len(rest) > 0 {
		command, rest = rest[0], []string{"--help"}
	}
	switch command {
	case "", "-h", "--help", "help":
		os.Stdout.WriteString(help("bench"))
		return 0, nil
	case "init", "check", "run", "show", "compare":
	default:
		hint := "the commands are: " + strings.Join(commands, ", ")
		if near := cmp.Or(synonyms[command], meant.For(command, commands)); near != "" {
			hint = "did you mean: untildone bench " + near
		} else if isDir(command) {
			hint = "did you mean: untildone bench run " + py.Quote(command)
		}
		return 2, &usageError{"", fmt.Sprintf("unknown command %q; %s", command, hint)}
	}
	for _, word := range rest {
		if word == "--" {
			break
		}
		if word == "-h" || word == "--help" {
			os.Stdout.WriteString(help(command))
			return 0, nil
		}
	}
	switch command {
	case "init":
		return initCommand(rest)
	case "check":
		return checkCommand(rest)
	case "show":
		return showCommand(rest, page)
	case "compare":
		return compareCommand(rest)
	}
	return runCommand(rest, settings)
}

func help(name string) string {
	text, err := helpFiles.ReadFile("help/" + name + ".txt")
	if err != nil {
		panic(err)
	}
	return string(text)
}

type words []string

func (w *words) String() string     { return strings.Join(*w, " ") }
func (w *words) Set(s string) error { *w = append(*w, s); return nil }

// parse reads options and words in any order.
func parse(command string, argv []string, define func(*flag.FlagSet)) (found []string, err error) {
	set := flag.NewFlagSet(command, flag.ContinueOnError)
	set.SetOutput(io.Discard)
	define(set)
	set.Bool("no-color", false, "") // there are none, and no questions; every command knows these two
	if set.Lookup("no-input") == nil {
		set.Bool("no-input", false, "")
	}
	for {
		if err := set.Parse(argv); err != nil {
			if name, unknown := strings.CutPrefix(err.Error(), "flag provided but not defined: -"); unknown {
				names := []string{"--help"}
				set.VisitAll(func(f *flag.Flag) { names = append(names, "--"+f.Name) })
				hint := ""
				if near := meant.For("--"+name, names); near != "" {
					hint = "; did you mean: " + near
				}
				return nil, &usageError{command, "unknown option --" + name + hint}
			}
			said := strings.NewReplacer("flag needs an argument: -", "a value is missing after --", "for flag -", "for --", ": parse error", "")
			return nil, &usageError{command, said.Replace(err.Error())}
		}
		if set.NArg() == 0 {
			return found, nil
		}
		found, argv = append(found, set.Arg(0)), set.Args()[1:]
	}
}

// These are the bench's own, and must not be changed behind its back.
var reserved = map[string]string{"--dir": "", "--check": "", "--url": "put it before the `--`", "--model": "put it before the `--`", "--hours": "put it before the `--`", "--quiet": ""}

// These are not found by their beginning.
var reservedWhole = map[string]string{"--api-key-file": "put it before the `--`", "--dry-run": "", "-n": "", "-q": ""}

func runWords(argv []string, settings func() ([]string, error)) (o runOptions, err error) {
	for i, word := range argv {
		if word == "--" {
			argv, o.extra = argv[:i], argv[i+1:]
			break
		}
	}
	for _, word := range o.extra {
		name, _, _ := strings.Cut(word, "=")
		if hint, own := reservedWhole[name]; own {
			return o, &usageError{"run", strings.TrimSuffix(name+" cannot be given to the runs; "+hint, "; ")}
		}
		for own, hint := range reserved {
			if len(name) > 2 && strings.HasPrefix(own, name) { // beginnings of options count, too
				return o, &usageError{"run", strings.TrimSpace(strings.TrimSuffix(fmt.Sprintf("%s cannot be given to the runs; %s", own, hint), "; "))}
			}
		}
	}
	models := words{}
	o.cases, err = parse("run", argv, func(set *flag.FlagSet) {
		set.Var(&models, "model", "")
		set.IntVar(&o.runs, "runs", 3, "")
		set.IntVar(&o.jobs, "jobs", 1, "")
		set.StringVar(&o.out, "out", "bench-results.jsonl", "")
		set.StringVar(&o.work, "work", "", "")
		set.StringVar(&o.bin, "bin", "", "")
		set.StringVar(&o.url, "url", "", "")
		set.Func("hours", "", func(value string) (err error) {
			if o.hours, err = strconv.ParseFloat(value, 64); err != nil {
				return errors.New("parse error")
			}
			o.hoursGiven = true // also 0, which is no limit, whatever the settings file says
			return nil
		})
		set.Float64Var(&o.checkSeconds, "check-seconds", 300, "")
		set.BoolVar(&o.json, "json", false, "")
		set.BoolVar(&o.quiet, "quiet", false, "")
		set.BoolVar(&o.quiet, "q", false, "")
		set.StringVar(&o.keyFile, "api-key-file", "", "")
	})
	if err != nil {
		return o, err
	}
	if err := o.fill(models, settings); err != nil {
		return o, err
	}
	if len(o.cases) == 0 {
		o.cases = []string{"."}
	}
	for i, m := range models {
		if strings.TrimSpace(m) == "" {
			return o, &usageError{"run", "--model is empty"}
		}
		for _, other := range models[:i] {
			if m == other {
				return o, &usageError{"run", "--model " + m + " is given twice; use --runs for more runs"}
			}
			if name := (private{}).model(m); name == (private{}).model(other) {
				return o, &usageError{"run", fmt.Sprintf("--model %s and --model %s would both be %s in the results, and be counted as one; give each its own file with --out, then: untildone bench compare", other, m, name)}
			}
		}
	}
	if len(models) > 0 {
		o.models = models
	} else if given := os.Getenv("UNTILDONE_MODEL"); given != "" {
		o.models = []string{given}
	}
	if o.url == "" {
		o.url = "http://127.0.0.1:11434/v1"
		if given, ok := os.LookupEnv("UNTILDONE_URL"); ok {
			o.url = given
		}
	}
	switch {
	case o.runs < 1 || o.runs > 100000:
		return o, &usageError{"run", "--runs is a number from 1 on"}
	case o.jobs < 1 || o.jobs > 1000:
		return o, &usageError{"run", "--jobs is a number from 1 on"}
	case o.hours < 0 || math.IsInf(o.hours, 0) || math.IsNaN(o.hours):
		return o, &usageError{"run", "--hours is a number of hours; 0 is no limit"}
	case !(o.checkSeconds > 0) || o.checkSeconds > 1e6:
		return o, &usageError{"run", "--check-seconds is a number of seconds"}
	}
	return o, nil
}

// fill takes what is not on the command line, and not in the environment, from the settings file of the user. The runs get these as options and do not
// read the file: it may change while a bench goes on for days, and the results should name everything that was different from the defaults.
func (o *runOptions) fill(models []string, settings func() ([]string, error)) error {
	given, err := settings()
	var typing interface{ Usage() string }
	if errors.As(err, &typing) {
		return &usageError{"run", typing.Usage()}
	} else if err != nil {
		return err
	}
	slices.Sort(given) // another order in the file is no other setup
	extra := []string{}
	for _, option := range given {
		name, value, _ := strings.Cut(option, "=")
		switch name {
		case "--quiet":
			continue
		case "--model":
			if len(models) > 0 || os.Getenv("UNTILDONE_MODEL") != "" {
				continue
			}
			o.models = []string{value}
		case "--url":
			if o.url != "" || os.Getenv("UNTILDONE_URL") != "" {
				continue
			}
			o.url = value
		case "--hours":
			if o.hoursGiven {
				continue
			}
			if o.hours, err = strconv.ParseFloat(value, 64); err != nil {
				return &usageError{"run", "the setting hours is not a number: " + value}
			}
		case "--api-key-file":
			if o.keyFile != "" || os.Getenv("UNTILDONE_API_KEY") != "" {
				continue
			}
			o.keyFile = value
		default:
			extra = append(extra, option)
		}
		o.fromFile = append(o.fromFile, option)
	}
	o.extra = append(extra, o.extra...)
	return nil
}

// readKey puts the key where everything below looks for it: the runs get it in their environment.
func (o runOptions) readKey() error {
	if o.keyFile == "" {
		return nil
	}
	var data []byte
	var err error
	if o.keyFile != "-" {
		data, err = os.ReadFile(o.keyFile)
	} else if isTerminal(os.Stdin) {
		err = errors.New("- reads the key from another program or a file, and nothing is connected")
	} else {
		data, err = io.ReadAll(os.Stdin)
	}
	key := strings.TrimSpace(string(data))
	if err == nil && key == "" {
		err = errors.New("it is empty")
	}
	if err != nil {
		return fmt.Errorf("--api-key-file: %w", err)
	}
	return os.Setenv("UNTILDONE_API_KEY", key)
}

func runCommand(argv []string, settings func() ([]string, error)) (int, error) {
	o, err := runWords(argv, settings)
	if err != nil {
		return 2, err
	}
	dirs, _ := findCases(o.cases) // what is wrong with them is said later
	return 3, hide(argv, dirs)
}

// order is what the program tells itself when it starts anew.
type order struct {
	Dir  string
	Argv []string
}

// hide starts this program anew without the command line and the folder it was started in, which every `ps` of a model would show: they say where the
// cases are. They go through a file that has no name any more. It returns only when that fails.
func hide(argv, cases []string) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	f, err := os.CreateTemp("", "untildone-")
	if err != nil {
		return err
	}
	os.Remove(f.Name())
	data, _ := json.Marshal(order{dir, argv})
	if _, err := f.WriteAt(data, 0); err != nil {
		return err
	}
	if _, err := unix.FcntlInt(f.Fd(), unix.F_SETFD, 0); err != nil {
		return err
	}
	return syscall.Exec(self, []string{"untildone", "bench", "_go", strconv.Itoa(int(f.Fd()))}, cleanEnv(cases))
}

func goOn(number string, settings func() ([]string, error)) int {
	fd, err := strconv.Atoi(number)
	var said order
	if err == nil {
		f := os.NewFile(uintptr(fd), "order")
		var info os.FileInfo
		if info, err = f.Stat(); err == nil {
			data := make([]byte, info.Size())
			if _, err = f.ReadAt(data, 0); err == nil {
				err = json.Unmarshal(data, &said)
			}
		}
		f.Close()
	}
	if err == nil {
		err = os.Chdir(said.Dir)
	}
	var o runOptions
	if err == nil {
		o, err = runWords(said.Argv, settings)
	}
	if err == nil {
		err = o.readKey()
	}
	code := 3
	if err == nil {
		b := &bench{runOptions: o, outName: o.out}
		b.stop = signals(b.blamed)
		if err = b.places(); err == nil {
			code, err = b.run()
		}
	}
	if errors.Is(err, errStopped) {
		return 130
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "untildone bench: "+plain(err.Error()))
	}
	return code
}

// signals gives the wish to stop. A second Ctrl-C does not wait: the run was told to end, and is found again if it does not. blamed is asked at a SIGTERM.
func signals(blamed func() bool) <-chan struct{} {
	wanted, got, stop := []os.Signal{syscall.SIGTERM}, make(chan os.Signal, 2), make(chan struct{})
	if !signal.Ignored(syscall.SIGINT) { // started in the background by a script: Ctrl-C is meant for others
		wanted = append(wanted, syscall.SIGINT)
	}
	signal.Notify(got, wanted...)
	go func() {
		for <-got == syscall.SIGTERM && blamed() {
			fmt.Fprintln(os.Stderr, "\nA SIGTERM came while a command of the model runs. It may have sent it (pkill untildone), so the bench goes on. Another one stops it.")
		}
		fmt.Fprintln(os.Stderr, "\nStopping; what is done is kept. (Ctrl-C again: at once)")
		close(stop)
		<-got
		os.Exit(130)
	}()
	return stop
}

// places makes every path whole and goes to a folder that says nothing.
func (b *bench) places() (err error) {
	b.terminal = isTerminal(os.Stderr) && os.Getenv("TERM") != "dumb"
	if b.bin == "" {
		b.bin, err = os.Executable()
	} else if b.bin, err = exec.LookPath(b.bin); err == nil {
		b.bin, err = filepath.Abs(b.bin)
	}
	if err != nil {
		return fmt.Errorf("--bin: %w", err)
	}
	if b.out, err = filepath.Abs(b.out); err != nil {
		return err
	}
	if !isDir(filepath.Dir(b.out)) {
		return fmt.Errorf("--out: there is no folder %s", filepath.Dir(b.outName))
	}
	if dir, err := filepath.EvalSymlinks(filepath.Dir(b.out)); err == nil { // the same file by another way is the same bench
		b.out = filepath.Join(dir, filepath.Base(b.out))
	}
	if b.work == "" {
		if b.work, err = os.UserCacheDir(); err != nil {
			b.work = os.TempDir()
		}
		b.work = filepath.Join(b.work, "untildone")
	}
	if b.work, err = filepath.Abs(filepath.Join(b.work, id(b.out))); err != nil {
		return err
	}
	for i, name := range b.cases {
		if !exists(name) {
			return fmt.Errorf("%s does not exist. Make example cases with: untildone bench init", name)
		}
		if b.cases[i], err = filepath.Abs(name); err != nil {
			return err
		}
	}
	return nil
}

// ---- the other commands ----

func checkCommand(argv []string) (int, error) {
	limit, asJSON := 300.0, false
	names, err := parse("check", argv, func(set *flag.FlagSet) {
		set.Float64Var(&limit, "check-seconds", limit, "")
		set.BoolVar(&asJSON, "json", false, "")
	})
	if err != nil {
		return 2, err
	}
	if len(names) == 0 {
		names = []string{"."}
	}
	dirs, err := findCases(names)
	if err != nil {
		return 3, err
	}
	temp, err := os.MkdirTemp("", "untildone-")
	if err != nil {
		return 3, err
	}
	defer workspace.RemoveAll(temp)
	type result struct {
		Case     string `json:"case"`
		Broken   string `json:"broken"`
		Solution bool   `json:"has_solution"`
	}
	stop, results, broken := signals(func() bool { return false }), []result{}, 0
	for _, dir := range dirs {
		c, problem, err := readCase(dir)
		if err == nil && problem == "" {
			problem, err = c.tryOut(filepath.Join(temp, "case"), limit, stop)
		}
		if errors.Is(err, errStopped) {
			return 130, nil
		}
		if err != nil {
			return 3, err
		}
		r := result{c.Name, problem, isDir(filepath.Join(dir, solution))}
		results = append(results, r)
		if problem != "" {
			broken++
		}
		switch {
		case asJSON:
		case problem != "":
			fmt.Printf("BROKEN  %s: %s\n", c.Name, problem)
		case r.Solution:
			fmt.Printf("ok      %s\n", c.Name)
		default:
			fmt.Printf("ok      %s (no %s/, so nobody knows whether its hidden check can pass)\n", c.Name, solution)
		}
	}
	if asJSON {
		printJSON(results)
	}
	if broken > 0 {
		return 1, nil
	}
	return 0, nil
}

func showCommand(argv []string, page func(string, bool)) (int, error) {
	asJSON, noInput := false, false
	names, err := parse("show", argv, func(set *flag.FlagSet) {
		set.BoolVar(&asJSON, "json", false, "")
		set.BoolVar(&noInput, "no-input", false, "")
	})
	if err != nil {
		return 2, err
	}
	if len(names) > 1 {
		return 2, &usageError{"show", "one results file at a time; for two: untildone bench compare A B"}
	}
	if len(names) == 0 {
		names = []string{"bench-results.jsonl"}
	}
	report, err := load(names[0])
	if err != nil {
		return 3, err
	}
	if asJSON {
		printJSON(report)
	} else {
		page(strings.TrimRight(plain(report.String()), "\n"), !noInput)
	}
	return 0, nil
}

func compareCommand(argv []string) (int, error) {
	asJSON := false
	names, err := parse("compare", argv, func(set *flag.FlagSet) { set.BoolVar(&asJSON, "json", false, "") })
	if err != nil {
		return 2, err
	}
	if len(names) < 1 || len(names) > 2 {
		return 2, &usageError{"compare", "give two results files, or one with several models: untildone bench compare A.jsonl B.jsonl"}
	}
	a, err := load(names[0])
	if err != nil {
		return 3, err
	}
	var found []Comparison
	if len(names) == 1 {
		found, err = compareInside(a)
	} else {
		var b *Report
		if b, err = load(names[1]); err != nil {
			return 3, err
		}
		found, err = compare(a, b)
	}
	if err != nil {
		return 3, err
	}
	if asJSON {
		printJSON(found)
		return 0, nil
	}
	for i, c := range found {
		if i > 0 {
			fmt.Println()
		}
		fmt.Print(plain(c.String()))
	}
	fmt.Println("\nThe ranges are 95% and about these cases only.")
	return 0, nil
}

func load(name string) (*Report, error) {
	rows, cut, err := readRows(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("%s does not exist. Results come from: untildone bench run", name)
	}
	if err != nil {
		return nil, err
	}
	return reportOf(rows, cut), nil
}

func show(report *Report, asJSON bool) {
	if asJSON {
		printJSON(report)
		return
	}
	fmt.Print(plain(report.String()))
}

func isTerminal(f *os.File) bool {
	_, err := unix.IoctlGetWinsize(int(f.Fd()), unix.TIOCGWINSZ)
	return err == nil
}

// plain makes control characters visible: what a server or a check says must not steer the terminal of the person who reads it.
func plain(text string) string {
	return strings.Map(func(c rune) rune {
		if c < ' ' && c != '\n' && c != '\t' || c >= 0x7f && c < 0xa0 {
			return '\uFFFD'
		}
		return c
	}, text)
}

func printJSON(value any) {
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	out.SetEscapeHTML(false)
	out.Encode(value)
}

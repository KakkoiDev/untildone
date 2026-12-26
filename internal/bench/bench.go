// Package bench is `untildone bench`: how reliable is a model, with a setup, at tasks like those of the user.
//
// It knows untildone only from the outside: it starts the program and reads the files and exit codes of SPEC.md. So it cannot flatter the engine, and it
// can run another version of it.
package bench

import (
	"embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

//go:embed help/*.txt
var helpFiles embed.FS

type runOptions struct {
	cases, models []string
	runs, jobs    int
	out, work     string
	bin, url      string
	hours         float64
	checkSeconds  float64
	json, quiet   bool
	extra         []string // for `untildone run`
	known         []string // folders of the cases
	terminal      bool
}

// usageError is a typing mistake: exit code 2.
type usageError struct{ command, text string }

func (e *usageError) Error() string {
	return e.text + "\nSee: untildone bench " + strings.TrimSpace(e.command+" --help")
}

// Main runs `untildone bench ...` and returns the exit code: 0 done, 1 done but some case or run could not be used, 2 a typing mistake,
// 3 it could not run, 130 interrupted.
func Main(argv []string) int {
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE, syscall.SIGHUP) // a closed terminal is no reason to stop, and is not passed on
	if len(argv) == 2 && argv[0] == "_go" {
		return goOn(argv[1])
	}
	code, err := dispatch(argv)
	if err != nil {
		fmt.Fprintln(os.Stderr, "untildone bench: "+err.Error())
	}
	return code
}

func dispatch(argv []string) (int, error) {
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
		hint := "the commands are: init, check, run, show, compare"
		if isDir(command) {
			hint = "did you mean: untildone bench run " + command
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
	return map[string]func([]string) (int, error){"init": initCommand, "check": checkCommand, "run": runCommand, "show": showCommand, "compare": compareCommand}[command](rest)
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
	for {
		if err := set.Parse(argv); err != nil {
			said := strings.NewReplacer("flag provided but not defined: -", "unknown option --", "flag needs an argument: -", "a value is missing after --", "for flag -", "for --", ": parse error", "")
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

func runWords(argv []string) (o runOptions, err error) {
	for i, word := range argv {
		if word == "--" {
			argv, o.extra = argv[:i], argv[i+1:]
			break
		}
	}
	for _, word := range o.extra {
		name, _, _ := strings.Cut(word, "=")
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
		set.Float64Var(&o.hours, "hours", 0, "")
		set.Float64Var(&o.checkSeconds, "check-seconds", 300, "")
		set.BoolVar(&o.json, "json", false, "")
		set.BoolVar(&o.quiet, "quiet", false, "")
	})
	if err != nil {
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
		}
	}
	if o.models = models; len(models) == 0 && os.Getenv("UNTILDONE_MODEL") != "" {
		o.models = []string{os.Getenv("UNTILDONE_MODEL")}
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

func runCommand(argv []string) (int, error) {
	o, err := runWords(argv)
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

func goOn(number string) int {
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
		o, err = runWords(said.Argv)
	}
	code := 3
	if err == nil {
		b := &bench{runOptions: o, outName: o.out}
		b.stop = signals()
		if err = b.places(); err == nil {
			code, err = b.run()
		}
	}
	if errors.Is(err, errStopped) {
		return 130
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "untildone bench: "+err.Error())
	}
	return code
}

// signals gives the wish to stop. A second Ctrl-C does not wait: the run was told to end, and is found again if it does not.
func signals() <-chan struct{} {
	wanted, got, stop := []os.Signal{syscall.SIGTERM}, make(chan os.Signal, 2), make(chan struct{})
	if !signal.Ignored(syscall.SIGINT) { // started in the background by a script: Ctrl-C is meant for others
		wanted = append(wanted, syscall.SIGINT)
	}
	signal.Notify(got, wanted...)
	go func() {
		<-got
		fmt.Fprintln(os.Stderr, "\nStopping; what is done is kept. (Ctrl-C again: at once)")
		close(stop)
		<-got
		os.Exit(130)
	}()
	return stop
}

// places makes every path whole and goes to a folder that says nothing.
func (b *bench) places() (err error) {
	if info, err := os.Stderr.Stat(); err == nil {
		b.terminal = info.Mode()&os.ModeCharDevice != 0
	}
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
	defer removeAll(temp)
	type result struct {
		Case     string `json:"case"`
		Broken   string `json:"broken"`
		Solution bool   `json:"has_solution"`
	}
	stop, results, broken := signals(), []result{}, 0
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

func showCommand(argv []string) (int, error) {
	asJSON := false
	names, err := parse("show", argv, func(set *flag.FlagSet) { set.BoolVar(&asJSON, "json", false, "") })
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
	show(report, asJSON)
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
		fmt.Print(c.String())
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
	fmt.Print(report.String())
}

func printJSON(value any) {
	out := json.NewEncoder(os.Stdout)
	out.SetIndent("", "  ")
	out.SetEscapeHTML(false)
	out.Encode(value)
}

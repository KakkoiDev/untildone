package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/KakkoiDev/untildone/internal/meant"
	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// Options that are always the same can stand in two files, one `name = value` per line, with the names of the options of `run`.
// What counts: the option, else the environment, else the file of the project, else the file of the user.

const projectFile = "untildone.conf"

// A project folder may come from somebody else, and the model can write in it. So its file cannot choose where the prompts and the key
// are sent, nor which programs are started, nor whether and where the web is searched with words from the plan.
var onlyUser = []string{"url", "api-key-file", "server-cmd", "shell-prefix", "search", "search-url", "no-search"}

// These belong to one command line.
var onlyOption = []string{"check", "dir", "dry-run", "fresh", "no-color", "no-input", "answers"}

// userFile is where XDG wants it, or where UNTILDONE_CONFIG says; when that is empty there is none.
func userFile() string {
	if given, ok := os.LookupEnv("UNTILDONE_CONFIG"); ok {
		return given
	}
	folder := os.Getenv("XDG_CONFIG_HOME")
	if !filepath.IsAbs(folder) {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		folder = filepath.Join(home, ".config")
	}
	return filepath.Join(folder, "untildone", "config")
}

// withSettings reads the command line of `run`, `draft` and `plan` again, on top of the two files. When the last run was killed, the file of the project may be
// as the model left it: then `run` and `rework` first give back what the user had, and read it after that.
func withSettings(argv []string, first *Args) (*Args, error) {
	files := settingsFiles(first.Dir)
	if first.Cmd != "run" && first.Cmd != "rework" || first.DryRun || !exists(filepath.Join(resolve(first.Dir), ".untildone", "protected", "list.json")) {
		return withFiles(argv, first, files)
	}
	a, err := withFiles(argv, first, files[:1])
	if err == nil {
		a.again = func() (*Args, error) { return withFiles(argv, first, files) }
	}
	return a, err
}

func settingsFiles(dir string) []string {
	return []string{userFile(), filepath.Join(resolve(dir), projectFile)}
}

func withFiles(argv []string, first *Args, files []string) (*Args, error) {
	a, _, err := parseWith(argv, func(top *command) error {
		a := top.args
		url, model := a.URL, a.Model
		search, searchURL := a.Search, a.SearchURL
		var wanted []option
		known := knownSettings(top)
		for _, c := range top.subs {
			if c.name == first.Cmd {
				wanted = c.options
			}
		}
		if first.Cmd == "rework" { // it has no --protect of its own, but what a file protects holds for the work of every command
			wanted = append(slices.Clone(wanted), known[slices.IndexFunc(known, func(o option) bool { return o.name == "--protect" })])
		}
		for _, file := range files {
			if _, err := settings(file, known, wanted); err != nil {
				return err
			}
		}
		if os.Getenv("UNTILDONE_URL") != "" {
			a.URL = url
		}
		if os.Getenv("UNTILDONE_MODEL") != "" {
			a.Model = model
		}
		if os.Getenv("UNTILDONE_SEARCH") != "" {
			a.Search, a.NoSearch = search, false
		}
		if os.Getenv("UNTILDONE_SEARCH_URL") != "" {
			a.SearchURL = searchURL
		}
		if os.Getenv("UNTILDONE_API_KEY") != "" { // so there is no key file, unless the command line names one
			a.KeyFile = ""
		}
		return nil
	})
	var wrong *usageError
	if errors.As(err, &wrong) && wrong.file == "run" { // a mistake in a file: the person typed this command, not `run`
		wrong.file, wrong.prog = first.Cmd, "untildone "+first.Cmd
	}
	return a, err
}

// UserOptions is the file of the user, written as options of `run`, for the bench and the screen.
func UserOptions() ([]string, error) {
	return settings(userFile(), knownSettings(commands(&Args{})), runOptions())
}

// ScreenOptions are those of UserOptions and what the file says about the web search, which only `plan` has.
func ScreenOptions() ([]string, error) {
	known := knownSettings(commands(&Args{}))
	wanted := runOptions()
	for _, o := range known {
		if o.name == "--search" || o.name == "--no-search" {
			wanted = append(wanted, o)
		}
	}
	return settings(userFile(), known, wanted)
}

func runOptions() []option { return commands(&Args{}).subs[0].options }

// knownSettings are the options that a file may name: those of `run`, and those that only `plan` has.
func knownSettings(top *command) (known []option) {
	for _, c := range top.subs {
		for _, o := range c.options {
			if (c.name == "run" || c.name == "plan") && !slices.ContainsFunc(known, func(k option) bool { return k.name == o.name }) {
				known = append(known, o)
			}
		}
	}
	return known
}

// settings sets the options that a file names, and says which.
func settings(file string, known, wanted []option) (given []string, err error) {
	text, err := task.ReadText(file)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) || file == "" {
		return nil, nil
	} else if err != nil {
		return nil, &usageError{file: "run", prog: "untildone run", text: proc.Error(err)}
	}
	for n, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		name, value, assigned := strings.Cut(line, "=")
		name, value = strings.TrimLeft(strings.TrimSpace(name), "-"), strings.TrimSpace(value)
		if len(value) > 1 && strings.Contains(`"'`, value[:1]) && value[0] == value[len(value)-1] {
			value = value[1 : len(value)-1]
		}
		wrong := func(format string, args ...any) error {
			return &usageError{file: "run", prog: "untildone run", text: fmt.Sprintf("%s, line %d: ", file, n+1) + fmt.Sprintf(format, args...)}
		}
		byName := func(o option) bool { return o.name == "--"+name }
		at := slices.IndexFunc(known, byName)
		switch {
		case !assigned:
			return nil, wrong("write it as: name = value")
		case slices.Contains(onlyOption, name):
			return nil, wrong("%s cannot be set in a file, only as the option --%s", name, name)
		case at < 0:
			names := []string{}
			for _, o := range known {
				names = append(names, o.name[2:])
			}
			if near := meant.For(name, names); near != "" {
				return nil, wrong("there is no setting %s. Did you mean: %s", name, near)
			}
			return nil, wrong("there is no setting %s", name)
		case filepath.Base(file) == projectFile && slices.Contains(onlyUser, name):
			return nil, wrong("%s is not taken from a project folder, which may come from somebody else. Give --%s, or put it into %s", name, name, userFile())
		}
		if name == "api-key-file" && value != "-" && !filepath.IsAbs(value) {
			if inHome, yes := strings.CutPrefix(value, "~/"); yes {
				home, _ := os.UserHomeDir()
				value = filepath.Join(home, inHome)
			} else {
				value = filepath.Join(filepath.Dir(file), value)
			}
		}
		if !slices.ContainsFunc(wanted, byName) {
			continue
		}
		o := known[at]
		if o.flag != nil {
			yes, no := slices.Contains([]string{"yes", "true", "on", "1"}, value), slices.Contains([]string{"no", "false", "off", "0"}, value)
			if !yes && !no {
				return nil, wrong("%s is yes or no, not %s", name, py.Repr(value))
			}
			if *o.flag = yes; yes {
				given = append(given, o.name)
			}
		} else if err := o.set(value); err != nil {
			return nil, wrong("%s %v", name, err)
		} else {
			given = append(given, o.name+"="+value)
		}
	}
	return given, nil
}

// key is the one for the model server. In a file it shows neither in `ps` nor in the environment of every program.
func key(a *Args) (string, error) {
	switch a.KeyFile {
	case "":
		return sendable(strings.TrimSpace(os.Getenv("UNTILDONE_API_KEY")), "UNTILDONE_API_KEY")
	case "-":
		text, err := stdin("the key", "untildone "+a.Cmd+" ... --api-key-file - < key.txt")
		if err != nil {
			return "", err
		}
		return sendable(strings.TrimSpace(task.Decode(text)), "--api-key-file: what came through stdin")
	}
	text, err := task.ReadText(a.KeyFile)
	if err != nil {
		return "", fmt.Errorf("--api-key-file: %s", proc.Error(err))
	}
	if text = strings.TrimSpace(text); text == "" {
		return "", fmt.Errorf("--api-key-file: %s is empty", a.KeyFile)
	}
	return sendable(text, "--api-key-file: "+a.KeyFile)
}

// sendable: a key with a line break in it goes into no request. None left the program then, which looked as if no server was there, and the run
// waited for it without an end.
func sendable(key, where string) (string, error) {
	if strings.ContainsFunc(key, func(c rune) bool { return c < ' ' && c != '\t' || c == 0x7f }) {
		return "", fmt.Errorf("%s has more than one line, or a control character, so it cannot be sent as a key. Only the key may stand there", where)
	}
	return key, nil
}

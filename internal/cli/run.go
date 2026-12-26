package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/supervisor"
	"github.com/KakkoiDev/untildone/internal/task"
)

// forTests is set by the linker in the program that the tests build (tests/binary.py): UNTILDONE_TEST_SETTINGS then changes
// waiting times that have no option.
var forTests string

func configuration(a *Args) task.Config {
	cfg := task.Config{URL: a.URL, Model: a.Model, APIKey: a.APIKey, ServerCmd: a.ServerCmd, Deadline: 1e12,
		MaxAttempts: a.Attempts, Effort: a.Effort, Ctx: a.Ctx, ShellPrefix: a.ShellPrefix, AttemptTurns: a.Turns, StallTurns: a.StallTurns,
		CommandS: a.CommandSeconds, CheckTimeout: a.CheckSeconds, FirstTokenS: a.FirstToken, IdleS: a.IdleSeconds, TurnS: a.TurnSecond,
		Think: a.Think, Constrain: !a.NoConstrain, Temperature: 0.2, RoundTurns: 30, Versions: 3, CleanTurns: 16, Poll: 1, Grace: 20,
		MaxCrashes: 8, MaxWait: 300, ServerWait: 300}
	if a.Hours != 0 {
		cfg.Deadline = task.Now() + a.Hours*3600
	}
	if a.Strict {
		cfg.Effort = 0
	}
	if forTests != "" {
		json.Unmarshal([]byte(os.Getenv("UNTILDONE_TEST_SETTINGS")), &cfg)
	}
	return cfg
}

// window is how much of the context window is used, and how much of that one reply may take.
func window(client *llm.Client) (ctx, reply int) {
	if ctx = client.ContextSize(); ctx <= 0 {
		ctx = 8192
	}
	ctx = min(ctx, 16384)
	return ctx, min(2048, ctx/4)
}

// goalOf tells whether what the user gave is a file, or the goal itself.
func goalOf(words string) (file bool, problem string) {
	file = py.Len(words) < 250 && !strings.Contains(words, "\n") && isFile(words)
	if !file && strings.HasSuffix(words, ".md") && !strings.Contains(py.Strip(words), " ") {
		return false, words + " does not exist" // else the name itself would become the goal
	}
	return file, ""
}

// unusable is what a first run stumbles over: no server, or a model it does not have. "" is fine.
func unusable(client *llm.Client, a *Args) (problem string, wait bool) {
	if !client.Healthy() {
		return fmt.Sprintf("No model server answers at %s. Waiting for it; start it (with Ollama: ollama serve), or stop with Ctrl-C and give another --url.", a.URL), true
	}
	names := client.Models()
	if a.Model != "" && len(names) > 0 && !slices.Contains(names, a.Model) && !slices.Contains(names, a.Model+":latest") && client.Refuses(a.Model) {
		return fmt.Sprintf("model %s is not on this server. It has: %s", py.Repr(a.Model), strings.Join(names[:min(12, len(names))], ", ")), false
	}
	return "", true
}

// assignment is what the user wants: the goal, the steps, and the files the model may not change.
func assignment(a *Args, root string) (goal string, steps []task.Item, protect []string, problem string) {
	isFile, problem := goalOf(a.Task)
	if problem != "" {
		return "", nil, nil, problem
	}
	goal, protect = a.Task, append([]string{}, a.Protect...)
	if a.Task == "-" && !isFile {
		goal, steps = task.ParseMarkdown(a.Text)
		isFile = true
	} else if isFile {
		text, err := py.ReadText(a.Task)
		if err != nil {
			return "", nil, nil, proc.Error(err)
		}
		goal, steps = task.ParseMarkdown(text)
		if inside, err := filepath.Rel(root, resolve(a.Task)); err == nil && filepath.IsLocal(inside) {
			protect = append(protect, inside)
		}
	}
	if exists(filepath.Join(root, projectFile)) { // what the user set there is not for the model to change
		protect = append(protect, projectFile)
	}
	if a.Check != "" {
		if len(steps) == 0 {
			steps = []task.Item{{Text: goal}}
		}
		if last := &steps[len(steps)-1]; last.Check == "" {
			last.Check = a.Check
		}
	} else if isFile && len(steps) == 0 && goal == "" {
		return "", nil, nil, a.Task + " is empty"
	}
	return goal, steps, protect, ""
}

// same says whether this is the assignment the folder is working on already.
func same(old *task.State, goal string, steps []task.Item) bool {
	if old == nil || old.Goal != goal {
		return false
	}
	var before []task.Item
	for _, s := range old.Steps {
		check := s.Check
		if s.CheckFrom != "user" {
			check = ""
		}
		before = append(before, task.Item{Text: s.Text, Check: check})
	}
	return len(steps) == 0 || slices.Equal(steps, before)
}

// setAside keeps the record of another assignment.
func setAside(store *task.Store) error {
	now := int(task.Now())
	aside := filepath.Join(store.Dir, fmt.Sprintf("previous-%d", now))
	for exists(aside) {
		now++
		aside = filepath.Join(store.Dir, fmt.Sprintf("previous-%d", now))
	}
	if err := os.Mkdir(aside, 0o777); err != nil {
		return err
	}
	os.Remove(filepath.Join(store.Dir, "skip")) // meant for a step of the old one
	for _, name := range []string{"state.json", "journal.jsonl", "original"} {
		if err := os.Rename(filepath.Join(store.Dir, name), filepath.Join(aside, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// run works on a task until it is done, or continues with it.
func run(a *Args, root string) int {
	say, tell, hint, live := say, tell, hint, live
	if a.Quiet {
		say, tell, hint = func(string) {}, func(string) {}, func(string, ...any) {}
		live = func(func() string) func() { return func() {} }
	}
	if a.DryRun {
		return rehearse(a, root)
	}
	if tooMuch(root) {
		return problem("refusing to work in your home folder or /: the model runs commands there. Use a project folder.")
	}
	if err := os.MkdirAll(root, 0o777); err != nil {
		return problem("%s", proc.Error(err))
	}
	store, err := task.Open(root)
	if err != nil {
		return problem("%s", proc.Error(err))
	}
	lock, err := supervisor.Lock(store) // before anything changes: another run may be at work here
	if errors.Is(err, task.ErrLocked) {
		return problem("already running in this folder. See how far it is: untildone status %s", py.Quote(root))
	}
	if err != nil {
		return problem("%s", proc.Error(err))
	}
	defer lock.Close()
	store, err = task.Open(root) // as the last one left it
	if err != nil {
		return problem("%s", proc.Error(err))
	}
	cfg := configuration(a)
	if a.Task != "" {
		goal, steps, protect, wrong := assignment(a, root)
		if wrong != "" {
			return problem("%s", wrong)
		}
		if !same(store.State, goal, steps) {
			if store.State != nil {
				tell("a new task begins here; the records of the one before are kept in .untildone/previous-*")
				err = setAside(store)
			}
			if err == nil {
				err = store.Create(goal, steps, protect, cfg)
			}
		}
	} else if store.State == nil {
		return problem("nothing to continue here; give a task, for example: untildone run \"make hello.txt\". Or write one with: untildone draft")
	}
	if err == nil {
		store.State.Config, store.State.Status = cfg, "running"
		err = store.Save()
	}
	if err != nil {
		return problem("%s", proc.Error(err))
	}
	stop := signals()
	hint("Working in %s. Ctrl-C stops it, and `untildone run` goes on later.", root)
	if a.ServerCmd == "" {
		var wrong string
		var wait bool
		answered, end := make(chan struct{}), live(func() string { return "asking the model server at " + a.URL })
		go func() {
			wrong, wait = unusable(llm.New(a.URL, a.Model, cfg.APIKey, 0), a)
			close(answered)
		}()
		select {
		case <-answered:
			end()
		case <-stop:
			end()
			store.Log("interrupted")
			tell("stopped; run the same command again to continue")
			return 130
		}
		if !wait {
			store.State.Status = "not started"
			store.Save()
			return problem("%s", wrong)
		}
		if wrong != "" {
			tell(wrong)
		}
	}
	// The workers of this run keep the protected files as they are now, with what the user changed since the last run.
	os.RemoveAll(filepath.Join(store.Dir, "protected"))
	program, err := os.Executable()
	if err != nil {
		return problem("%s", proc.Error(err))
	}
	keeper := &supervisor.Supervisor{Store: store, Config: cfg, Say: tell, Worker: []string{program, "_work"}}
	began := time.Now()
	end := live(func() string { return now(store.Dir, began) })
	code := keeper.Run(stop)
	end()
	last := store.State
	if store, err = task.Open(root); err != nil {
		return code
	}
	if store.State == nil {
		store.State = last
	}
	for _, s := range store.State.Steps {
		if code == 0 && (s.CheckFrom == "none" || s.CheckFrom == "file") {
			code = 4
		}
	}
	text := report(store)
	os.WriteFile(filepath.Join(store.Dir, "report.txt"), []byte(text+"\n"), 0o666)
	say(text)
	if !a.Quiet {
		next(store.State, root, false)
	}
	return code
}

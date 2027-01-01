package cli

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/plan"
	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/worker"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// The terminal of `plan`: it prints what internal/plan asks and hands it what is typed, line by line.

// providers are what --search takes.
var providers = []string{"auto", "duckduckgo", "github", "searxng", "none"}

// planWrong is a mistake in the command line of `plan`, found before anything is asked or written.
func planWrong(a *Args) error {
	if a.NoSearch {
		a.Search = "none"
	}
	switch {
	case a.Answers == "" && (a.NoInput || !isTerminal(os.Stdin)):
		return a.at.fail("it is a talk, and needs a person at a terminal. A script can give the answers: --answers FILE")
	case a.Answers == "-" && a.KeyFile == "-":
		return a.at.fail("--answers - and --api-key-file - both read stdin; give a file to one of them")
	case !slices.Contains(providers, a.Search) && (a.Search != "test" || forTests == ""):
		return a.at.fail("--search is one of %s, not %s", strings.Join(providers, ", "), py.Repr(a.Search))
	case a.Search == "searxng" && a.SearchURL == "":
		return a.at.fail("--search searxng needs the address of your SearXNG: --search-url http://127.0.0.1:8888")
	}
	return nil
}

// typed reads the answers of the person.
type typed struct {
	in   *bufio.Reader
	echo bool // they come from a file, so nobody sees them otherwise
	keys keys // a terminal that can do more than lines
}

func (t *typed) line() (string, error) {
	line, err := t.in.ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	line = strings.TrimPrefix(strings.TrimRight(py.Decode([]byte(line)), "\r\n"), "\ufeff") // Notepad begins a file with this mark
	if t.echo {
		say(strings.TrimRight("> "+line, " "))
	}
	return line, nil
}

// answer is one line, or for a long one all lines until an empty one. The words that always work need no empty line after them.
func (t *typed) answer(long bool) (string, error) {
	if t.keys.before != nil {
		return t.keys.answer(long)
	}
	if !t.echo {
		drawing.Lock()
		erase()
		os.Stdout.WriteString("> ")
		drawing.Unlock()
	}
	first, err := t.line()
	if err != nil || !long || first == "" || plan.Command(first) {
		return first, err
	}
	rows := []string{first}
	for {
		line, err := t.line()
		if err == io.EOF || err == nil && line == "" {
			return strings.Join(rows, "\n"), nil
		} else if err != nil {
			return "", err
		}
		rows = append(rows, line)
	}
}

// talk is `untildone plan`.
func talk(a *Args, root string) int {
	in := &typed{in: bufio.NewReader(os.Stdin), echo: a.Answers != ""}
	if a.Answers != "" && a.Answers != "-" {
		file, err := os.Open(a.Answers)
		if err != nil {
			return problem("--answers: %s", proc.Error(err))
		}
		defer file.Close()
		in.in = bufio.NewReader(file)
	}
	if wrong := unfit(root); wrong != "" {
		return problem("%s", wrong)
	}
	if !free(root) {
		return problem("a run works in this folder now. See how far it is: untildone status %s", py.Quote(root))
	}
	again := "untildone plan"
	if root != resolve(".") {
		again += " --dir " + py.Quote(a.Dir)
	}
	again += saidHere(a) + searchSaidHere(a)
	tidy.last = "\nstopped. Your answers are kept; go on with:\n  " + again
	tidy.release = in.keys.release
	endAtOnce()
	if !in.echo {
		defer in.keys.release()
		in.keys.hold()
	}
	client, code := connected(a, "")
	if client == nil {
		return code
	}
	if err := os.MkdirAll(root, 0o777); err != nil {
		return noRoom(err)
	}
	store, err := open(root) // only for the folder of the records
	if err != nil {
		return noRoom(err)
	}
	lock, err := task.Lock(filepath.Join(store.Dir, "plan.lock"), false)
	if errors.Is(err, task.ErrLocked) {
		return problem("somebody is planning in this folder already, in another window")
	} else if err != nil {
		return noRoom(err)
	}
	defer lock.Close()
	defer sayUndone()
	engine, err := plan.Open(root, planTools(a, root, client))
	if err != nil {
		return problem("%s", proc.Error(err))
	}
	if engine.Began {
		say("We make a plan for " + root + ": the problem, a way to solve it, a checklist, tests. Nothing is worked on before you approve it.\n" +
			"Always: back (one stage back), quit (stop; everything is kept), ? (what a stage is for).")
	} else {
		say("Going on with the plan of " + root + ", where you stopped.")
	}
	stage, ctx := "", context.Background()
	switch said := strings.TrimSpace(a.Said); { // it was said in the command, or in the screen
	case said == "":
	case engine.State.Stage == plan.Problem && engine.State.Problem == "": // also a plan that was left before anything was said
		if _, err := engine.Next(ctx); err == nil {
			err = engine.Answer(ctx, said)
		}
		if err != nil {
			return problem("%s", proc.Error(err))
		}
	case said != engine.State.Problem:
		say("\n* What you said in the command is not taken: there is a plan with a problem already. Where `back` leads to its first question, it can be said anew.")
	}
	for {
		q, err := engine.Next(ctx)
		if err != nil {
			problem("%s", proc.Error(err))
			tell("Your answers are kept; go on with:\n  " + again)
			return 3
		}
		if q.Done {
			break
		}
		if q.Stage != stage {
			stage = q.Stage
			say(fmt.Sprintf("\n%s\nstage %d of %d", stage, q.Number, len(plan.Stages)))
		}
		for _, note := range q.Notes {
			say("\n* " + note)
		}
		if q.Show != "" {
			say("\n" + strings.TrimRight(q.Show, "\n"))
		}
		say("\n" + q.Ask)
		text, err := in.answer(q.Long)
		if err != nil { // the end of the answers, or Ctrl-D
			text = "quit"
		}
		if err := engine.Answer(ctx, text); errors.Is(err, plan.ErrQuit) {
			say("\nYour answers are kept. Go on with:\n  " + again)
			return 130
		} else if err != nil {
			problem("%s", proc.Error(err))
			tell("Your answers are kept; go on with:\n  " + again)
			return 3
		}
	}
	name, dir := "TASK.md", ""
	if root != resolve(".") {
		name, dir = filepath.Join(a.Dir, name), " --dir "+py.Quote(a.Dir)
	}
	if engine.State.Queued {
		say("\nNothing is built yet: your project waits in line. To start the work, type:\n  untildone queue run" + saidHere(a) + "\nTo see the projects that wait in line:\n  untildone queue")
	} else {
		say(fmt.Sprintf("\nNothing is built yet. To start the work now, type:\n  untildone run %s%s%s\nOr put it in line (the list of projects that wait), to start it later:\n  untildone queue add %[1]s%[2]s", py.Quote(name), dir, saidHere(a)))
	}
	return 0
}

// planTools is what the engine of the plan needs from this machine.
func planTools(a *Args, root string, client *llm.Client) plan.Tools {
	ctx, reply := window(client)
	client.Window, client.AsShown = ctx, worker.RuleOff("marks-back")
	web, err := openWeb(a.Search, a.SearchURL)
	why := ""
	if err != nil {
		why = proc.Error(err)
	}
	return plan.Tools{
		Ask: func(_ context.Context, prompt string, shape *py.Object, try int) (string, error) {
			end := live(func() string { return "the model thinks" })
			defer end()
			messages := []llm.Message{{Role: "system", Content: "You help a person to plan a piece of work. Reply with JSON only."}, {Role: "user", Content: prompt}}
			for n := 1; ; n++ {
				said, err := client.Chat(messages, shape, reply, 0.2+0.2*float64(try), int64(try+1), nil, "", nil)
				if err == nil && said.Cut == "first-token" {
					if n < 3 { // a slow machine, or a hang: again, with twice the time, as a run does (P21)
						client.FirstTokenS = min(1800, client.FirstTokenS*2)
						continue
					}
					err = fmt.Errorf("not a word came back within %v seconds", client.FirstTokenS)
				}
				var down llm.ServerDown
				if errors.As(err, &down) && n < 3 { // it may be loading the model
					time.Sleep(time.Second)
					continue
				}
				if err != nil && !errors.As(err, new(llm.ContextOverflow)) {
					err = fmt.Errorf("the model server at %s does not answer as it should: %w", a.URL, err)
				}
				return said.Text, err
			}
		},
		Web: web, NoWeb: why,
		Room: max(0, min(9000, (ctx-reply-2000)*3)), // a token is about 3 letters or more; 2000 for the rest of a question
		Find: plan.Look,
		Try: func(check string) string {
			space := workspace.New(root, nil, 120)
			aside := trials(space)
			end := patient(func() string { return "trying the test, at most 60 s" })
			defer end()
			return worker.Judge(space, check, 60, aside).Useless
		},
		Files: func() string { return workspace.New(root, nil, 120).Listing(40) },
		Queue: func() error {
			line, err := task.OpenQueue("")
			if err != nil {
				return err
			}
			line.Say = tell
			number, err := putInLine(line, filepath.Join(root, "TASK.md"), root, "", false)
			if err == nil {
				say(fmt.Sprintf("task %d is in line, in %s", number, root))
			}
			return err
		},
		Alone: func() (func(), bool) {
			lock, err := task.LockSoon(filepath.Join(root, ".untildone", "lock"))
			if err != nil {
				return func() {}, !errors.Is(err, task.ErrLocked)
			}
			return func() { lock.Close() }, true
		},
		Say: say,
		Now: task.Clock,
	}
}

// connected asks the server whether it can be used. nil: it cannot, and why was said; then code is the exit code.
func connected(a *Args, otherwise string) (client *llm.Client, code int) {
	client = llm.New(a.URL, a.Model, a.APIKey, 0)
	end := live(func() string { return "asking the model at " + a.URL })
	defer end()
	if wrong := llm.BadAddress(a.URL); wrong != "" {
		return nil, problem("%s", wrong)
	}
	if !client.Healthy() {
		return nil, problem("no model server at %s. Start one (with Ollama: ollama serve), or give another --url%s", a.URL, otherwise)
	}
	if wrong, _ := unusable(client, a); wrong != "" {
		return nil, problem("%s", wrong)
	}
	client.Model = cmp.Or(client.Model, client.FirstModel())
	return client, 0
}

// searchSaidHere is the choice of the search, when it was made on this command line: whoever said --no-search and copies the command to go on
// must not have their words sent to somebody then.
func searchSaidHere(a *Args) string {
	given := func(option string) bool {
		return slices.ContainsFunc(os.Args[1:], func(arg string) bool { return strings.HasPrefix(arg, option) })
	}
	switch {
	case !given("--se") && !given("--no-s"):
		return ""
	case a.Search == "none":
		return " --no-search"
	case a.SearchURL != "" && given("--search-"):
		return " --search " + py.Quote(a.Search) + " --search-url " + py.Quote(a.SearchURL)
	}
	return " --search " + py.Quote(a.Search)
}

// saidHere are the options about the server that were only given on this command line, so they have to be given again.
func saidHere(a *Args) (options string) {
	for _, o := range []struct{ name, value string }{{"--model", a.Model}, {"--url", a.URL}} {
		if slices.ContainsFunc(os.Args[1:], func(arg string) bool { return strings.HasPrefix(arg, o.name[:4]) }) {
			options += " " + o.name + " " + py.Quote(o.value)
		}
	}
	return options
}

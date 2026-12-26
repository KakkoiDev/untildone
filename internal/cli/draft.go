package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/worker"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

const blank = "# Say here what you want, in one or two sentences\n" + `
Anything the model should know goes here: names, formats, what to leave alone.

## Steps
- [ ] Write hello.py that prints Hello
  check: ` + "`python3 hello.py | grep -q Hello`" + `
- [ ] Write README.md that explains how to run it
  check: ` + "`grep -q hello.py README.md`\n"

var onlyExists = py.Compile(`^\s*(test|\[)\s+-[efs]\s+\S+\s*\]?\s*$`)

// markdown is the TASK.md of a goal and its steps.
func markdown(goal string, steps []*task.Step) string {
	title, rest, _ := strings.Cut(py.Strip(goal), "\n")
	rows := []string{"# " + title}
	if rest = py.Strip(rest); rest != "" {
		rows = append(rows, "", rest)
	}
	rows = append(rows, "", "## Steps")
	for _, step := range steps {
		rows = append(rows, "- [ ] "+oneLine(step.Text))
		if step.Check != "" {
			rows = append(rows, "  check: `"+step.Check+"`")
		}
	}
	return strings.Join(rows, "\n") + "\n"
}

// draftSteps lets the model split the goal into steps and propose a check for each. Nothing of the task itself is done.
func draftSteps(root, goal string, client *llm.Client, cfg task.Config) (text string, err error) {
	temp, err := os.MkdirTemp("", "untildone-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(temp)
	store, err := task.Open(temp)
	if err != nil {
		return "", err
	}
	if err := store.Create(goal, nil, []string{}, cfg); err != nil {
		return "", err
	}
	broken := errors.New("the server fails")
	client.Beat = func(_ float64, note string) {
		if note == "failing" { // a run waits for the server; here somebody sits and waits for us
			panic(broken)
		}
	}
	defer func() {
		if why := recover(); why == broken {
			err = errors.New(store.State.Trouble)
		} else if why != nil {
			panic(why)
		}
	}()
	w := worker.New(store, workspace.New(root, nil, 120), client, &cfg)
	w.Plan(true)
	for _, step := range store.State.Steps {
		if step.Check == "" {
			w.MakeCheck(step)
		}
		check := step.Check
		if check == "" {
			check = "(no usable proposal; add one, or leave it to the run)"
		}
		say(fmt.Sprintf("  %d. %s\n     check: %s", step.ID, step.Text, check))
	}
	return markdown(goal, store.State.Steps), nil
}

// tryChecks tries every check as the files are now. Returns the number of problems.
func tryChecks(root, text string, seconds float64) int {
	goal, steps := task.ParseMarkdown(text)
	space, problems := workspace.New(root, nil, 120), 0
	if len(steps) == 0 {
		say("No steps found: the whole text is one goal, and the model will plan the steps itself.\n" +
			"Steps are list items under a line `## Steps`, or items that start with `- [ ]`.")
		if goal == "" {
			return 1
		}
		return 0
	}
	if goal == "" {
		say("note: there is no goal above the steps; one sentence of context helps the model")
	}
	for n, step := range steps {
		say(fmt.Sprintf("%d. %s", n+1, firstLine(step.Text)))
		if step.Check == "" {
			if step.Ticked {
				say("   ticked, no check: it counts as done")
			} else {
				say("   no check: the model will propose one")
			}
			continue
		}
		say("   check: " + step.Check)
		if reason := worker.Judge(space, step.Check, seconds); reason != "" {
			problems++
			say("   PROBLEM: " + reason)
		} else if onlyExists.Match(step.Check) != nil {
			say("   ok, but weak: it only proves that the file is there")
		} else {
			say("   ok: it runs, and fails now as it should")
		}
	}
	end := "ready to run"
	if problems > 0 {
		end = fmt.Sprintf("%d with a problem", problems)
	}
	say(fmt.Sprintf("%d steps, %s", len(steps), end))
	return problems
}

// prepare is `draft` and `check`: the way to a TASK.md that the harness can use.
func prepare(a *Args, root string) int {
	path := a.Task
	if a.Cmd == "draft" {
		path = a.Out
	}
	// draft writes: with --dir only there, also when this folder has a file of that name
	if elsewhere := a.Cmd == "draft" && a.Dir != "."; !filepath.IsAbs(path) && (elsewhere || !exists(path)) {
		path = filepath.Join(root, path)
	}
	if a.Cmd == "check" {
		if !isFile(path) {
			return problem("%s does not exist; make one with: untildone draft \"what you want\"", path)
		}
		text, err := task.ReadText(path)
		if err != nil {
			return problem("%s", proc.Error(err))
		}
		if tryChecks(root, text, 60) > 0 {
			return 1
		}
		return 0
	}
	if exists(path) && !a.Force {
		return problem("%s exists; use --force to replace it, or --out for another name", path)
	}
	text := blank
	if a.Goal != "" {
		client := llm.New(a.URL, a.Model, os.Getenv("UNTILDONE_API_KEY"), 0)
		if !client.Healthy() {
			return problem("no model server at %s", a.URL)
		}
		if wrong, _ := unusable(client, a); wrong != "" {
			return problem("%s", wrong)
		}
		if client.Model == "" {
			client.Model = client.FirstModel()
		}
		cfg := configuration(a)
		cfg.Deadline = 1e12
		cfg.Ctx, cfg.ReplyTokens = window(client)
		var err error
		if text, err = draftSteps(root, a.Goal, client, cfg); err != nil {
			return problem("%s", proc.Error(err))
		}
	}
	if err := os.WriteFile(path, []byte(text), 0o666); err != nil {
		return problem("%s", proc.Error(err))
	}
	say(fmt.Sprintf("\nwrote %s. Read it, change what is wrong, then:\n  untildone check %s\n  untildone run %s", path, path, path))
	return 0
}

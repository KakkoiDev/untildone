package cli

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
func markdown(goal string, steps []*task.Step, notes ...string) string {
	title, rest, _ := strings.Cut(py.Strip(goal), "\n")
	rows := []string{"# " + title}
	if rest = py.Strip(rest); rest != "" {
		rows = append(rows, "", rest)
	}
	for _, note := range notes {
		rows = append(rows, "", note)
	}
	rows = append(rows, "", "## Steps")
	for _, step := range steps {
		rows = append(rows, "- [ ] "+oneLine(step.Text))
		if strings.Contains(step.Check, "\n") {
			rows = append(rows, "  check:", block(step.Check))
		} else if step.Check != "" {
			rows = append(rows, "  check: `"+step.Check+"`")
		}
	}
	return strings.Join(rows, "\n") + "\n"
}

// block is a check of several lines as a code block. Between backquotes on the line `check:` only its first line was read back, and the
// other conditions were gone without a word.
func block(check string) string {
	lines := strings.Split(check, "\n")
	fence := "```"
	for slices.ContainsFunc(lines, func(line string) bool { return py.Strip(line) == fence }) {
		fence += "`"
	}
	return "  " + fence + "\n  " + strings.Join(lines, "\n  ") + "\n  " + fence
}

// draftSteps lets the model split the goal into steps and propose a check for each. Nothing of the task itself is done.
func draftSteps(root, goal string, client *llm.Client, cfg task.Config) (text string, err error) {
	temp, err := os.MkdirTemp("", "untildone-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(temp)
	tidy.folder.Store(&temp)
	store, err := task.Open(temp)
	if err != nil {
		return "", err
	}
	store.Key = cfg.APIKey
	if err := store.Create(goal, nil, []string{}, cfg); err != nil {
		return "", err
	}
	broken := errors.New("the server fails")
	client.Beat = func(_ float64, note string) {
		if note == "failing" || note == "sick" { // a run waits for the server; here somebody sits and waits for us
			panic(broken)
		}
	}
	defer func() {
		if why := recover(); why == broken {
			err = fmt.Errorf("the model server keeps failing: %s. Its own output may say why",
				cmp.Or(lastError(filepath.Join(store.Dir, "journal.jsonl")), "not a word came back"))
		} else if why != nil {
			panic(why)
		}
	}()
	space := workspace.New(root, nil, 120)
	aside := trials(space)
	defer sayUndone()
	w := worker.New(store, space, client, &cfg)
	w.Aside = aside
	w.Plan(true)
	var steps []*task.Step
	for _, step := range store.State.Steps {
		if _, why := w.NoWork(step); why != "" { // in TASK.md it would be a wish of the user, and be worked on
			tell(fmt.Sprintf("  left out: %s\n     nothing to do: %s", step.Text, why))
			continue
		}
		steps = append(steps, step)
		if step.Check == "" {
			w.MakeCheck(step)
		}
		check := step.Check
		if check == "" {
			check = "(no usable proposal; add one, or leave it to the run)"
		}
		tell(fmt.Sprintf("  %d. %s\n     check: %s", step.ID, step.Text, check))
	}
	if slices.ContainsFunc(steps, func(s *task.Step) bool { return s.Check != "" }) {
		return markdown(goal, steps, task.DraftNote), nil
	}
	return markdown(goal, steps), nil
}

// tryChecks tries every check as the files are now. Returns the number of problems.
func tryChecks(root, text string, seconds float64) int {
	goal, steps := task.ParseMarkdown(text)
	space, problems := workspace.New(root, nil, 120), 0
	aside := trials(space)
	defer sayUndone()
	if len(steps) == 0 {
		say("No steps found: the whole text is one goal, and the model will plan the steps itself.\n" +
			"Steps are list items under a line `## Steps`, or items that start with `- [ ]`.\n" +
			"So there is no check to try here.")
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
		if step.NoCommand {
			problems++
			say("   PROBLEM: its line `check:` names no command: write one behind it, or take the line out")
			continue
		}
		if step.Check == "" {
			if step.Ticked {
				say("   ticked, no check: it counts as done")
			} else {
				say("   no check: the model will propose one")
			}
			continue
		}
		say("   check: " + step.Check)
		end := patient(func() string { return fmt.Sprintf("trying it, at most %v s", seconds) })
		judged := worker.Judge(space, step.Check, seconds, aside)
		reason := judged.Useless
		end()
		if len(judged.Lost) > 0 {
			say("   note: it changed or removed what could not be put back: " + strings.Join(judged.Lost, ", "))
		}
		if reason != "" {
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
	what := "steps"
	if len(steps) == 1 {
		what = "step"
	}
	say(fmt.Sprintf("%d %s, %s", len(steps), what, end))
	return problems
}

// givenToRun says that a run works by this file now. It would put the file back as it was.
func givenToRun(root, path string) string {
	inside, err := filepath.Rel(root, resolve(path))
	if err != nil || !exists(path) || free(root) {
		return ""
	}
	state := task.ReadState(filepath.Join(root, ".untildone", "state.json"))
	if state == nil || !slices.Contains(state.Protect, inside) {
		return ""
	}
	return fmt.Sprintf("a run works by %s now and keeps it as it was when it began, so nothing was written. Wait for its end: untildone status %s. Or give another name: --out", path, py.Quote(root))
}

// prepare is `draft` and `check`: the way to a TASK.md that the harness can use.
func prepare(a *Args, root string) int {
	endAtOnce()
	// What a check changes is undone by putting the folder back as it was, and what it started is ended: what a run wrote there meanwhile would be
	// gone, and its command too.
	if (a.Cmd == "check" || a.Goal != "") && !free(root) {
		return problem("a run works in this folder now, and trying checks here would take back what it writes meanwhile. See how far it is: untildone status %s", py.Quote(root))
	}
	path := a.Task
	if a.Cmd == "draft" {
		path = a.Out
	}
	// draft writes: with --dir only there, also when this folder has a file of that name
	if elsewhere := a.Cmd == "draft" && a.Dir != "."; !filepath.IsAbs(path) && (elsewhere || !exists(path)) {
		path = filepath.Join(root, path)
	}
	if a.Cmd == "check" && a.Task == "-" && !exists(path) {
		text := task.Decode(a.Text)
		_, steps := task.ParseMarkdown(text)
		if wrong := garbledStep(task.GarbledIn(a.Text, steps), "the text from stdin"); wrong != "" {
			return problem("%s", wrong)
		}
		if tryChecks(root, text, 60) > 0 {
			return 1
		}
		return 0
	}
	if a.Cmd == "check" {
		if !isDir(root) {
			return problem("there is no folder %s. --dir takes the project folder", root)
		}
		if isDir(path) {
			if !taskName(path) { // else --dir would lead to this message again
				return problem("%s is a folder. For the TASK.md in it: untildone check --dir %s", path, py.Quote(a.Task))
			}
			return problem("%s is a folder, not a file. Give it another name, or name the file: untildone check FILE", path)
		}
		if !isFile(path) {
			return problem("%s does not exist; make one with: untildone draft \"what you want\"%s", path, outAs(a.Task))
		}
		text, err := task.ReadText(path)
		if err != nil {
			return problem("%s", proc.Error(err))
		}
		if goal, steps := task.ParseMarkdown(text); goal == "" && len(steps) == 0 {
			return problem("%s", emptyFile(a.Task))
		} else if wrong := garbledFile(path, steps); wrong != "" {
			return problem("%s", wrong)
		}
		if tryChecks(root, text, 60) > 0 {
			return 1
		}
		return 0
	}
	print := a.Out == "-"
	if folder := filepath.Dir(path); !print && !isDir(folder) {
		return problem("there is no folder %s. Make it first: mkdir -p %s", folder, py.Quote(folder))
	}
	if isDir(path) {
		return problem("%s is a folder; --out takes the name of a file", path)
	}
	if wrong := givenToRun(root, path); wrong != "" && !print {
		return problem("%s", wrong)
	}
	if exists(path) && !a.Force && !print && !confirm(a, "%s exists. Replace it?", path) {
		return problem("%s exists; use --force to replace it, or --out for another name", path)
	}
	text := blank
	if a.Goal != "" {
		client, code := connected(a, ". For a sample TASK.md to fill in, without a model: untildone draft")
		if client == nil {
			return code
		}
		end := live(func() string { return "asking the model at " + a.URL })
		defer end()
		cfg := configuration(a)
		cfg.Deadline = 1e12
		cfg.Ctx, cfg.ReplyTokens = window(client)
		sayTaken(client, a, tell)
		var err error
		if text, err = draftSteps(root, a.Goal, client, cfg); err != nil {
			problem("%s", proc.Error(err))
			hint("Without a model you can fill in a template: untildone draft")
			return 3
		}
	}
	if print {
		os.Stdout.WriteString(text)
		return 0
	}
	if wrong := givenToRun(root, path); wrong != "" { // it began while the model thought
		return problem("%s", wrong)
	}
	if err := workspace.Overwrite(path, text); err != nil {
		return problem("%s", proc.Error(err))
	}
	name := path
	if inside, err := filepath.Rel(resolve("."), resolve(path)); err == nil && filepath.IsLocal(inside) {
		name = inside
	}
	shown, check, run := name, " "+py.Quote(name), " "+py.Quote(name)
	if name == "TASK.md" {
		check = ""
	}
	if a.Goal != "" {
		run += saidHere(a)
	}
	switch {
	case tooMuch(root):
		run += " --dir my-project\nThe work needs a folder of its own: in your home folder the model could change everything"
	case root != resolve("."): // `run` works in the current folder otherwise
		check, run = check+" --dir "+py.Quote(a.Dir), run+" --dir "+py.Quote(a.Dir)
	}
	tell(fmt.Sprintf("\nwrote %s. Read it, change what is wrong, then:\n  untildone check%s\n  untildone run%s", shown, check, run))
	return 0
}

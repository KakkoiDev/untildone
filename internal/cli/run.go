package cli

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/supervisor"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/worker"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// forTests is set by the linker in the program that the tests build (tests/program.py): UNTILDONE_TEST_SETTINGS then changes
// waiting times that have no option.
var forTests string

// settingsForTests are those that are no part of the configuration: how much memory there is, a file with the seconds by which the
// clock on the wall is wrong, and how long a second of waiting for the server is.
func settingsForTests() {
	if forTests == "" {
		return
	}
	var set struct {
		Memory uint64  `json:"memory"`
		Clock  string  `json:"clock"`
		Second float64 `json:"second"`
	}
	json.Unmarshal([]byte(os.Getenv("UNTILDONE_TEST_SETTINGS")), &set)
	if set.Memory > 0 {
		proc.Memory = func() uint64 { return set.Memory }
	}
	if set.Clock != "" {
		task.Clock = func() time.Time {
			text, _ := os.ReadFile(set.Clock)
			off, _ := strconv.Atoi(strings.TrimSpace(string(text)))
			return time.Now().Add(time.Duration(off) * time.Second)
		}
	}
	if set.Second > 0 {
		worker.Second = time.Duration(set.Second * float64(time.Second))
	}
}

func configuration(a *Args) task.Config {
	cfg := task.Config{Share: os.Getenv(inLine) != "", URL: a.URL, Model: a.Model, APIKey: a.APIKey, ServerCmd: a.ServerCmd, Deadline: 1e12,
		MaxAttempts: a.Attempts, Effort: a.Effort, Rework: a.Rework, Ctx: a.Ctx, CtxGiven: a.Ctx, ShellPrefix: a.ShellPrefix, AttemptTurns: a.Turns, StallTurns: a.StallTurns,
		CommandS: a.CommandSeconds, CheckTimeout: a.CheckSeconds, FirstTokenS: a.FirstToken, IdleS: a.IdleSeconds, TurnS: a.TurnSecond,
		Think: a.Think, Constrain: !a.NoConstrain, Temperature: 0.2, RoundTurns: 30, Versions: 3, CleanTurns: 16, Poll: 1, Grace: 20,
		MaxCrashes: 8, MaxWait: 300, ServerWait: 300}
	if a.Hours != 0 {
		cfg.EndIn(a.Hours * 3600)
		if !a.OwnCommand {
			cfg.CommandS = worker.ShareOf(a.Hours*3600, cfg.CommandS)
		}
		if !a.OwnCheck {
			cfg.CheckTimeout = worker.ShareOf(a.Hours*3600, cfg.CheckTimeout)
		}
	}
	if a.Strict {
		cfg.Effort = 0
	}
	if forTests != "" {
		json.Unmarshal([]byte(os.Getenv("UNTILDONE_TEST_SETTINGS")), &cfg)
	}
	return cfg
}

// confinement is how the commands of this run are kept from writing outside of the project folder, or why they are not (the rule `confined`).
// With the rule switched off it is neither, and nothing is said of it.
func confinement(cfg task.Config) (how, why string) {
	switch {
	case worker.RuleOff("confined"):
		return "", ""
	case cfg.Unconfined != "": // only a test can have said so
		return "", cfg.Unconfined
	case cfg.ShellPrefix != "": // a person who names a box of their own has it run in there; ours around theirs would break it, or confine the wrong thing
		return "", "they run through --shell-prefix, and untildone does not look into that"
	}
	return workspace.Confinement()
}

// unlikely: nobody has a window of 7 tokens; whoever says so does not know.
const unlikely = 255

// window is how much of the context window is used, and how much of that one reply may take.
func window(client *llm.Client) (ctx, reply int) {
	if ctx = client.ContextSize(); ctx <= unlikely {
		ctx = 8192
	}
	ctx = min(ctx, 16384)
	return ctx, worker.ReplyRoom(ctx)
}

// goalOf tells whether what the user gave is a file, or the goal itself.
func goalOf(words, dir string) (file bool, problem string) {
	file = !strings.Contains(words, "\n") && isFile(words)
	if !strings.Contains(words, " ") && taskName(words) && isDir(words) {
		return false, fmt.Sprintf("%s is a folder, not a file. Give it another name, or name the file: untildone run FILE", words)
	}
	if file || strings.Contains(py.Strip(words), "\n") || strings.Contains(py.Strip(words), " ") && !namesAPlace(words) {
		return file, ""
	}
	switch strings.ToLower(filepath.Ext(words)) { // else the name itself would become the goal
	case ".md", ".markdown", ".txt":
		// A file is looked for from here, not from --dir: somebody who wrote it into the project is told its name from here.
		if there := filepath.Join(dir, words); !filepath.IsAbs(words) && isFile(there) {
			return false, fmt.Sprintf("%s is not in this folder, but there is one in %s. Name it with its folder: %s", words, dir, py.Quote(there))
		}
		if home, err := os.UserHomeDir(); err == nil && strings.HasPrefix(words, "~/") && isFile(filepath.Join(home, words[2:])) {
			return false, fmt.Sprintf("%s: between quotes the shell does not replace the ~. Write the whole path: %s", words, py.Quote(filepath.Join(home, words[2:])))
		}
		return false, fmt.Sprintf("%s does not exist. Write one with: untildone draft \"what you want\"%s", words, outAs(words))
	}
	if isDir(words) {
		return false, fmt.Sprintf("%s is a folder, not a task. To go on there: untildone run --dir %s", words, py.Quote(words))
	}
	if !strings.ContainsAny(words, " \n") && isFile(words+".md") {
		return false, fmt.Sprintf("there is no file %s. Did you mean: %s.md", words, words)
	}
	return false, ""
}

// taskName says whether it is called like a task file.
func taskName(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown", ".txt":
		return true
	}
	return false
}

// emptyFile says what to do about a task file with nothing in it.
func emptyFile(name string) string {
	return name + ` is empty. Write into it what you want, or: untildone draft "what you want"` + outAs(name) + " --force"
}

// namesAPlace: "/home/me/my shop/TASK.md" is the name of a file although there are spaces in it, and "write notes/a.md" is a goal. In the
// line a file has its full path; when it was gone, its name was taken for the goal, and the model worked on that for hours.
func namesAPlace(words string) bool {
	folder := filepath.Dir(words)
	return filepath.IsAbs(words) || strings.HasPrefix(words, "~/") || folder != "." && isDir(folder)
}

// outAs is the option of `draft` for a file that is not called TASK.md.
func outAs(name string) string {
	if name == "TASK.md" {
		return ""
	}
	return " --out " + py.Quote(name)
}

// unfit says why no work can be done in a folder. "" is fine.
func unfit(root string) string {
	if tooMuch(root) {
		return "refusing to work in your home folder or /: the model runs commands there. Use a project folder: mkdir my-project && cd my-project"
	}
	if exists(root) && !isDir(root) {
		return root + " is a file. --dir takes the project folder"
	}
	if to, err := os.Readlink(root); err == nil && !exists(root) { // else: "File exists"
		return fmt.Sprintf("%s is a link to %s, which is not there. If that is on another disk, connect it", root, to)
	}
	return ""
}

// noPrefix: the --shell-prefix cannot be split into words, or its program is not there. The first only the worker found out: it was started 17
// times, and the run ended with "it crashes at once". With the second every command and every check "could not start": the model used all its
// tries on steps that nothing could pass, and the report said that it had made nothing. root "": the folder is not known yet.
func noPrefix(a *Args, root string) string {
	words, err := py.ShlexSplit(a.ShellPrefix)
	if err != nil {
		return fmt.Sprintf("--shell-prefix cannot be read as the words of a command: %v", err)
	}
	if len(words) == 0 {
		return ""
	}
	if name := words[0]; !strings.Contains(name, "/") {
		if _, err := exec.LookPath(name); err == nil {
			return ""
		}
	} else if root == "" || exists(name) && filepath.IsAbs(name) || exists(filepath.Join(root, name)) { // as it is started: from the project folder
		return ""
	}
	return fmt.Sprintf("--shell-prefix: %s is not installed on this computer, or not in PATH, so no command and no check could run", words[0])
}

// open is task.Open for a person who begins. task.Open takes for itself the right to write, against a command of the model that took it.
// Before the first run there was none: a folder that the person made read-only was made writable, and the model worked in it.
func open(root string) (*task.Store, error) {
	if err := os.Mkdir(filepath.Join(root, ".untildone"), 0o777); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	return task.Open(root)
}

// noRoom explains why there are no records.
func noRoom(err error) int {
	if errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS) {
		return problem("%s\nuntildone keeps its records in the project folder, so it has to be allowed to write there. Another folder: --dir my-project", proc.Error(err))
	}
	return problem("%s", proc.Error(err))
}

const example = "qwen3:1.7b" // the model that the help and the README name

// unusable is what a first run stumbles over. A server that is not there yet is waited for (wait); everything else only a person can
// repair: the address, the key, the model. "" is fine.
func unusable(client *llm.Client, a *Args) (problem string, wait bool) {
	if !client.Healthy() {
		return fmt.Sprintf("No model server answers at %s. Waiting for it; start it (with Ollama: ollama serve), or stop with Ctrl-C and give another --url.", a.URL), true
	}
	if client.WantsKey() {
		return fmt.Sprintf("the server at %s wants a key: give a file that holds it with --api-key-file, or set UNTILDONE_API_KEY.", a.URL), false
	}
	names := client.Models()
	if len(names) > 0 && (a.Model == "" || slices.Contains(names, a.Model) || slices.Contains(names, a.Model+":latest")) {
		return "", true
	}
	status, said := client.Trial(a.Model)
	if status == http.StatusNotFound && a.Model != "" && len(names) > 0 {
		return fmt.Sprintf("model %s is not on this server. It has: %s\nTake one of these with --model. Or fetch it, with Ollama: ollama pull %s",
			py.Repr(a.Model), strings.Join(names[:min(12, len(names))], ", "), py.Quote(a.Model)), false
	}
	if status >= 300 && status < 500 && status != http.StatusRequestTimeout && status != http.StatusTooManyRequests || status == http.StatusNotImplemented {
		if len(names) == 0 && client.Lists() {
			return fmt.Sprintf("the server at %s has no model yet. With Ollama: ollama pull %s", a.URL, py.Quote(cmp.Or(a.Model, example))), false
		}
		if near := client.Meant(); near != "" {
			return fmt.Sprintf("%s does not work as a model server, but %s does. Give it with --url, or set UNTILDONE_URL.", a.URL, near), false
		}
		without := ""
		if a.Model == "" && len(names) == 0 && status != http.StatusNotImplemented {
			without = " without --model: it lists no model"
		}
		said = oneLine(py.Decode([]byte(said)))
		if strings.HasPrefix(said, "<") {
			said = "a web page"
		}
		return fmt.Sprintf("%s does not work as a model server%s. It answers HTTP %d: %s", a.URL, without, status, py.Head(said, 200)), false
	}
	return "", true
}

// sayTaken names the model that nobody chose: the first of a server may be its biggest.
func sayTaken(client *llm.Client, a *Args, tell func(string)) {
	if has := client.Models(); a.Model == "" && len(has) > 1 {
		tell(fmt.Sprintf("No --model given: taking %s, the first of the server (it has: %s). Another one: --model NAME",
			llm.FirstOf(has), strings.Join(has[:min(12, len(has))], ", ")))
	}
}

// damaged says that there are records, and that nobody can read them.
func damaged(root string) string {
	path := filepath.Join(root, ".untildone", "state.json")
	if !isFile(path) || task.ReadState(path) != nil {
		return ""
	}
	return path + " cannot be read: it is damaged. Your files are as they are. To begin again: untildone run TASK.md"
}

// emptyChecks names the steps whose line `check:` has nothing behind it.
func emptyChecks(steps []task.Item) string {
	var at []string
	for n, s := range steps {
		if s.NoCommand {
			at = append(at, strconv.Itoa(n+1))
		}
	}
	if len(at) == 0 {
		return ""
	}
	return "note: the line `check:` of step " + strings.Join(at, ", ") + " names no command, so the model proposes a check, which proves less. See: untildone check"
}

// garbledOption says why a --check cannot be taken: what is kept of it is text, and a byte that is not UTF-8 would be another one
// when the check runs. `! grep -q caf<e9> FILE` then passed with the word still in the file.
func garbledOption(check string) string {
	if utf8.ValidString(check) {
		return ""
	}
	return "--check has a byte that is not UTF-8 (shown here as \uFFFD), so it would not run as you wrote it: " + strings.ToValidUTF8(check, "\uFFFD") +
		"\nWrite it as UTF-8, or name the byte in a way the shell reads, such as $'caf\\xe9'"
}

// garbledFile is the same for a check in a task file.
func garbledFile(name string, steps []task.Item) string {
	return garbledStep(task.GarbledCheck(name, steps), name)
}

func garbledStep(n int, name string) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("the check of step %d in %s has a byte that is not UTF-8 (shown as \uFFFD), so it would not run as you wrote it. Save the file as UTF-8", n, name)
}

// assignment is what the user wants: the goal, the steps, and the files the model may not change.
func assignment(a *Args, root string) (goal string, steps []task.Item, protect []string, problem string) {
	isFile, problem := false, ""
	if !a.AGoal {
		isFile, problem = goalOf(a.Task, a.Dir)
	}
	if problem == "" {
		problem = garbledOption(a.Check)
	}
	if problem != "" {
		return "", nil, nil, problem
	}
	goal, protect = a.Task, inProject(a.Protect, root)
	if a.Task == "-" && !isFile {
		goal, steps = task.ParseMarkdown(task.Decode(a.Text))
		if problem := garbledStep(task.GarbledIn(a.Text, steps), "the text from stdin"); problem != "" {
			return "", nil, nil, problem
		}
		isFile = true
	} else if isFile {
		text, err := task.ReadText(a.Task)
		if err != nil {
			return "", nil, nil, proc.Error(err)
		}
		goal, steps = task.ParseMarkdown(text)
		if problem := garbledFile(a.Task, steps); problem != "" {
			return "", nil, nil, problem
		}
		a.Drafted = task.IsDraft(text) && a.Check == ""
		if inside, err := filepath.Rel(root, resolve(a.Task)); err == nil && filepath.IsLocal(inside) {
			protect = append(protect, inside)
		}
		protect = append(protect, worker.Examples(steps)...)
	}
	if a.Check != "" {
		if len(steps) == 0 {
			steps = []task.Item{{Text: goal}}
		}
		if last := &steps[len(steps)-1]; last.Check == "" {
			last.Check = a.Check
		} else if last.Check != a.Check { // left out without a word, it was the check that the person missed in the report
			return "", nil, nil, fmt.Sprintf("the last step of %s has a check already, so --check would not be used. Write it into the file, or leave --check out", a.Task)
		}
	} else if isFile && len(steps) == 0 && goal == "" {
		if a.Task == "-" {
			return "", nil, nil, "nothing came through stdin: untildone run - < TASK.md"
		}
		return "", nil, nil, emptyFile(a.Task)
	}
	goal = withoutKey(a, goal, steps)
	return goal, steps, protect, ""
}

// withoutKey takes the API key out of a task, as it is in the records (P114): a task that names it was taken for another one at each run,
// and began anew.
func withoutKey(a *Args, goal string, steps []task.Item) string {
	store := task.Store{Key: cmp.Or(a.APIKey, os.Getenv("UNTILDONE_API_KEY"))}
	for n := range steps {
		steps[n].Text, steps[n].Check = store.Hide(steps[n].Text), store.Hide(steps[n].Check)
	}
	return store.Hide(goal)
}

// inProject writes patterns of --protect as the names that they are compared with, which begin at the project folder. The shell completes a
// name to "./keep.py" or to its whole path, and that matched nothing: the file was not protected, and nothing said so.
func inProject(patterns []string, root string) []string {
	out := []string{}
	for _, pattern := range patterns {
		if filepath.IsAbs(pattern) {
			if inside, err := filepath.Rel(root, resolve(pattern)); err == nil && filepath.IsLocal(inside) {
				pattern = inside
			}
		}
		if pattern != "" {
			pattern = filepath.Clean(pattern)
		}
		if !filepath.IsAbs(pattern) && !exists(filepath.Join(root, pattern)) && exists(pattern) { // a name from here, and the project is elsewhere (--dir)
			if inside, err := filepath.Rel(root, resolve(pattern)); err == nil && filepath.IsLocal(inside) {
				pattern = inside
			}
		}
		out = append(out, pattern)
		if pattern != "" && isDir(filepath.Join(root, pattern)) { // a folder means all that is in it
			out = append(out, strings.TrimPrefix(strings.NewReplacer("[", "[[]", "*", "[*]", "?", "[?]").Replace(pattern)+"/*", "./"))
		}
	}
	return out
}

// same says whether this is the assignment the folder is working on already.
func same(old *task.State, goal string, steps []task.Item) bool {
	if old == nil || old.Goal != goal {
		return false
	}
	var before []task.Item
	for _, s := range old.Steps {
		if s.Added {
			continue
		}
		before = append(before, task.Item{Text: s.Text, Check: checkInFile(s)})
	}
	return len(steps) == 0 || slices.EqualFunc(steps, before, func(a, b task.Item) bool { return a.Text == b.Text && a.Check == b.Check })
}

// checkInFile is the check that the TASK.md had for a step: not the one of the model, nor the one that came later with rework --check.
func checkInFile(s *task.Step) string {
	switch {
	case s.OwnCheck:
		return s.Replaced
	case s.CheckFrom == "user":
		return s.Check
	}
	return ""
}

// finished are the steps of the task before that are done and stand in the changed one word for word, with the same check. Nil when the goal
// is another one: then nothing says that they are still right.
//
// A person looks at the result and adds a step to TASK.md. All the others began anew: those with a check passed at once, but one without was
// worked on again, before anything watched over what came after it, and a finished program was written over by its first version.
func finished(old *task.State, goal string, steps []task.Item) (kept []*task.Step) {
	if old.Goal != goal {
		return nil
	}
	used := map[*task.Step]bool{}
	for n, item := range steps {
		for _, s := range old.Steps {
			if used[s] || s.Added || s.Status != "done" || s.Ticked && !item.Ticked || s.Text != item.Text || item.Check != checkInFile(s) || s.Replaced != "" && worker.RuleOff("words-stay") {
				continue
			}
			used[s] = true
			if kept == nil {
				kept = make([]*task.Step, len(steps))
			}
			kept[n] = s
			break
		}
	}
	return kept
}

// carryOver puts what was finished before the steps were changed into the new record: with its check, which is looked at again at the end,
// and with what is known of its files. What a person had asked for with rework is not in TASK.md, and stays behind the others (asked), also
// when nobody had worked on it yet: it got lost there, and the run ended as SUCCESS.
func carryOver(state, old *task.State, kept, asked []*task.Step) {
	stay := make([]*task.Step, len(state.Steps))
	copy(stay, kept)
	for n, s := range append(stay, asked...) {
		if s == nil {
			if !worker.RuleOff("words-stay") {
				saidOf(state.Steps[n], old)
			}
			continue
		}
		if s.Status != "done" {
			state.Steps = append(state.Steps, &task.Step{ID: n + 1, Text: s.Text, Check: s.Check, CheckFrom: s.CheckFrom, Status: "todo", RejectedChecks: s.RejectedChecks,
				Creates: s.Creates, Touched: s.Touched, Prints: s.Prints, Given: s.Given, Said: s.Said, Prove: s.Prove, Added: true, OwnCheck: s.OwnCheck, Replaced: s.Replaced})
			continue
		}
		now := &task.Step{ID: n + 1, Text: s.Text, Check: s.Check, CheckFrom: s.CheckFrom, Status: "done", Attempts: s.Attempts, Turns: s.Turns, Draws: s.Draws,
			Creates: s.Creates, Touched: s.Touched, Prints: s.Prints, Weak: s.Weak, Given: s.Given, Ticked: s.Ticked, NoWork: s.NoWork, PartOf: s.PartOf, Spared: s.Spared, Wrote: s.Wrote,
			Added: s.Added, OwnCheck: s.OwnCheck, Replaced: s.Replaced, Said: s.Said, Earlier: s.Attempts, Before: max(float64(s.Turns)+s.Draws, float64(s.Attempts))}
		if n < len(state.Steps) {
			state.Steps[n] = now
		} else {
			state.Steps = append(state.Steps, now)
		}
		state.Turns += s.Turns
	}
	if len(kept) > 0 {
		state.Guarded = old.Guarded
	}
}

// saidOf gives a step that was not done, and begins anew, what the person had said about it with rework: their words, and their check while the
// one of TASK.md, in whose place it came, is the same.
func saidOf(step *task.Step, old *task.State) {
	for _, s := range old.Steps {
		if s.Added || s.Status == "done" || s.Text != step.Text {
			continue
		}
		if step.Said = s.Said; s.Attempts != s.Earlier {
			step.Earlier = -1 // it was worked on with these words: they become no step of their own when its check passes now (Worker.work)
		}
		if s.OwnCheck && s.Replaced == step.Check {
			step.Check, step.CheckFrom, step.OwnCheck, step.Replaced = s.Check, "user", true, s.Replaced
		}
		return
	}
}

// askedFor are the steps that came with rework and stay when the person changes TASK.md. A step of before has to be in the new one: else it
// is other work. What the person has written into TASK.md since then is there already.
func askedFor(old *task.State, goal string, steps []task.Item) (asked []*task.Step) {
	all := !worker.RuleOff("words-stay")
	inFile := func(s *task.Step) bool {
		return slices.ContainsFunc(steps, func(item task.Item) bool { return item.Text == s.Text })
	}
	if old.Goal != goal || !slices.ContainsFunc(old.Steps, func(s *task.Step) bool { return !s.Added && inFile(s) }) || !all && finished(old, goal, steps) == nil {
		return nil
	}
	for _, s := range old.Steps {
		if s.Added && !s.Suspected && !s.Waits && (s.Status == "done" || all && !inFile(s)) {
			asked = append(asked, s)
		}
	}
	return asked
}

// stillProtected is what --protect named before the person changed the steps. They had no reason to say it again, and it was forgotten: a
// command of the model wrote over the file, and the run ended as SUCCESS. What untildone protects by itself goes with the steps.
func stillProtected(old *task.State, now []string) []string {
	var items []task.Item
	for _, s := range old.Steps {
		if !s.Added {
			items = append(items, task.Item{Text: s.Text, Check: checkInFile(s)})
		}
	}
	own := append(worker.Examples(items), now...)
	return slices.DeleteFunc(slices.Clone(old.Protect), func(name string) bool { return slices.Contains(own, name) })
}

// lateTicks: a tick counts when the task begins. Later nobody knows whether the user or a command of the model wrote it.
func lateTicks(old *task.State, steps []task.Item) string {
	var changed []string
	for n, s := range steps {
		if s.Check == "" && s.Ticked != old.Steps[n].Ticked && !(s.Ticked && old.Steps[n].Status == "done") {
			changed = append(changed, strconv.Itoa(n+1))
		}
	}
	if len(changed) == 0 {
		return ""
	}
	return fmt.Sprintf("The tick of step %s was changed after this task began, so it does not count: a model can write one too. To begin anew: add --fresh.", strings.Join(changed, ", "))
}

// accepted: the line of `untildone draft` was taken out of the task file, and nothing else in it was changed. The report says to do that and
// then to type `untildone run`, which reads no task file otherwise. It is a protected file, so the model did not do it.
func accepted(root string, state *task.State) bool {
	return slices.ContainsFunc(state.Protect, func(name string) bool {
		if !taskName(name) || !isFile(filepath.Join(root, name)) {
			return false
		}
		text, err := task.ReadText(filepath.Join(root, name))
		if err != nil || task.IsDraft(text) {
			return false
		}
		goal, steps := task.ParseMarkdown(text)
		return len(steps) > 0 && same(state, goal, steps)
	})
}

// setAside keeps the record of another assignment. back undoes that: when the new record cannot be written, the folder must not be left
// without one (a full disk: the records were moved away, and the next run began anew and wrote over the finished work). state.json also stays in
// its place until the new one takes it: a run that was killed in between left nothing to go on from.
func setAside(store *task.Store) (back func(), err error) {
	now := int(task.Now())
	aside := filepath.Join(store.Dir, fmt.Sprintf("previous-%d", now))
	for exists(aside) {
		now++
		aside = filepath.Join(store.Dir, fmt.Sprintf("previous-%d", now))
	}
	if err := os.Mkdir(aside, 0o777); err != nil {
		return func() {}, err
	}
	os.Remove(filepath.Join(store.Dir, "skip"))         // meant for a step of the old one
	os.Remove(filepath.Join(store.Dir, "replies.json")) // the first question is the same with --fresh: the old reply, of another model perhaps, was taken for it
	var moved []string
	back = func() { // renaming needs no room
		for _, name := range moved {
			os.Rename(filepath.Join(aside, name), filepath.Join(store.Dir, name))
		}
		os.Remove(filepath.Join(aside, "state.json"))
		os.Remove(aside) // only when it is empty
	}
	if data, err := os.ReadFile(store.Path); err == nil {
		err = task.WriteText(filepath.Join(aside, "state.json"), string(data))
		if err != nil {
			back()
			return func() {}, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		back()
		return func() {}, err
	}
	for _, name := range []string{"journal.jsonl", "original"} {
		if err := os.Rename(filepath.Join(store.Dir, name), filepath.Join(aside, name)); err == nil {
			moved = append(moved, name)
		} else if !errors.Is(err, os.ErrNotExist) {
			back()
			return func() {}, err
		}
	}
	return back, nil
}

const nothingToRepair = "nothing was made in this folder, so there is nothing to repair. Go into the folder of the project, or name it: " +
	`untildone rework "what should be different" --dir FOLDER`

const nothingToGoOn = `nothing to continue here; give a task, for example: untildone run "make hello.txt". Or write one with: untildone draft`

// hasFiles: is there anything of the person in the folder, besides the task?
func hasFiles(root, taskFile string) bool {
	return slices.ContainsFunc(workspace.New(root, nil, 120).Files(), func(path string) bool {
		return taskFile == "" || resolve(path) != resolve(taskFile)
	})
}

// anew is the command that begins the same task again.
func anew(words string) string {
	if isFile(words) {
		return "untildone run " + py.Quote(words) + " --fresh"
	}
	return "the same command with the task and --fresh"
}

// inFolder looks at the files as the worker does.
func inFolder(root string, state *task.State) *workspace.Space {
	space, texts := workspace.New(root, nil, 0), []string{}
	for _, step := range state.Steps {
		texts = append(texts, step.Text, step.Check)
	}
	space.LookAt(texts)
	return space
}

// union has each name once.
func union(a, b []string) []string {
	all := slices.Concat(a, b)
	slices.Sort(all)
	return slices.Compact(all)
}

// run works on a task until it is done, or continues with it.
func run(a *Args, root string) int {
	if a.DryRun {
		return rehearse(a, root)
	}
	a.AGoal = a.AGoal || os.Getenv(inLine) != "" && isGoal(a.Task)
	wrong := unfit(root)
	if !exists(filepath.Join(root, ".untildone")) && wrong == "" { // a mistake here leaves no folder behind
		if wrong = nothingToGoOn; a.Task != "" {
			_, _, _, wrong = assignment(a, root)
		} else if a.Cmd == "rework" { // typed in another folder: told to give a task, a person would have begun anew there
			wrong = nothingToRepair
		}
	}
	if wrong = cmp.Or(wrong, llm.BadAddress(a.URL), noPrefix(a, root)); wrong != "" {
		return problem("%s", wrong)
	}
	made := !exists(root)
	if err := os.MkdirAll(root, 0o777); err != nil {
		return noRoom(err)
	}
	if made {
		tell("made the folder " + root)
	}
	var folder *proc.Folder
	if !worker.RuleOff("same-folder") {
		folder = proc.HoldFolder(root)
	}
	store, err := open(root)
	if err != nil {
		return noRoom(err)
	}
	lock, err := supervisor.Lock(store) // before anything changes: another run may be at work here
	if errors.Is(err, task.ErrLocked) {
		lost := ""
		if a.Cmd == "rework" {
			lost = ". Nothing of this command was noted: type it again when that run has ended"
		}
		return problem("already running in this folder. See how far it is: untildone status %s%s", py.Quote(root), lost)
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
	left := (&supervisor.Supervisor{Store: store, Config: cfg}).Clear()
	workspace.Sweep(root) // of a run that was killed
	if store.State != nil {
		store.State.Yours = union(store.State.Yours, inFolder(root, store.State).Between(!left))
		store.State.Theirs = union(store.State.Theirs, workspace.Tests(store.State.Yours))
	}
	undone, users, kept := workspace.GiveBack(root, !left) // before TASK.md is read. A command that was left could change files until now
	if len(undone) > 0 {
		problem("changed while the last run was killed, now as before: %s%s", strings.Join(undone, ", "), keptAs(kept))
	}
	if len(users) > 0 {
		problem("changed after the last run was killed, taken as yours: %s", strings.Join(users, ", "))
	}
	if a.again != nil {
		again, err := a.again()
		if err != nil {
			tell(strings.TrimRight(err.Error(), "\n"))
			return 2
		}
		again.APIKey, again.Text = a.APIKey, a.Text
		a, cfg = again, configuration(again)
	}
	recalled, unsaid := recall(a, store.State)
	if note, ends := notTaken(unsaid); ends && os.Getenv(inLine) == "" {
		return problem("%s", note)
	} else if note != "" {
		problem("%s", note)
	}
	if len(recalled) > 0 {
		cfg = configuration(a)
	}
	say, tell, hint, live := say, tell, hint, live
	queued := os.Getenv(inLine) != ""
	os.Unsetenv(inLine) // the commands of the model may run untildone, too
	if queued {
		hint = func(string, ...any) {}
		all := tell
		tell = func(text string) {
			if text != supervisor.Stopped {
				all(text)
			}
		}
	}
	if a.Fresh || a.Cmd == "rework" { // the same command would begin anew, or say the words of the person once more
		all := tell
		tell = func(text string) {
			if text == supervisor.Stopped {
				text = "stopped; to continue: untildone run" + at(root) + server(store.State, root) + noLimit(store.State, root)
			}
			all(text)
		}
	}
	if a.Quiet {
		all := tell
		tell = func(text string) { // only why it could not run
			if strings.HasPrefix(text, supervisor.GivingUp) {
				all(text)
			}
		}
		say, hint = func(string) {}, func(string, ...any) {}
		live = func(func() string) func() { return func() {} }
	}
	if len(recalled) > 0 && !a.Quiet {
		tell("as in the last run here: " + strings.Join(recalled, " "))
	}
	store.Key = cfg.APIKey
	if a.Task != "" {
		goal, steps, protect, wrong := assignment(a, root)
		if wrong != "" {
			return problem("%s", wrong)
		}
		if note := emptyChecks(steps); note != "" {
			tell(note)
		}
		if wrong := damaged(root); wrong != "" {
			kept := fmt.Sprintf("%s.damaged-%d", store.Path, int(task.Now()))
			if err := os.Rename(store.Path, kept); err != nil {
				return problem("%s", proc.Error(err))
			}
			tell("the records here were damaged; they are kept as " + kept)
			if _, err := setAside(store); err != nil { // the journal and the copies of the files belong to them
				return problem("%s", proc.Error(err))
			}
		}
		if a.Fresh || !same(store.State, goal, steps) {
			before, kept, asked, back := store.State, []*task.Step(nil), []*task.Step(nil), func() {}
			if before != nil {
				if !a.Fresh {
					kept, asked = finished(before, goal, steps), askedFor(before, goal, steps)
				}
				if len(kept) == 0 && len(asked) > 0 {
					tell("the steps were changed since the last run, and begin anew. The records before that are kept in .untildone/previous-*")
				} else if len(kept) == 0 {
					tell("a new task begins here; the records of the one before are kept in .untildone/previous-*")
				} else {
					tell("the steps were changed since the last run; what was finished stays finished. The records before that are kept in .untildone/previous-*")
				}
				for _, s := range asked {
					if s.Status != "done" { // it is not in TASK.md, and somebody who has written it there in other words wants to know
						tell("what you asked for with rework is still to be done: " + py.Head(firstLine(s.Text), 160))
					}
				}
				if !a.Fresh && before.Goal == goal {
					if still := stillProtected(before, protect); len(still) > 0 {
						protect = append(protect, still...)
						tell("still protected, as before: " + some(still) + ". With --fresh only what this command names is")
					}
				}
				if store.State.Config.APIKey != "" { // from an older version, which kept it there
					store.Save()
				}
				back, err = setAside(store)
			}
			if err == nil { // in one save: killed between two, the run had lost what the person had asked for, and ended as SUCCESS
				store.Begin(goal, steps, protect, cfg)
				if before != nil && !a.Fresh && before.Goal == goal {
					carryOver(store.State, before, kept, asked)
				}
				for _, s := range store.State.Steps { // what the person looks for with --check is their decision; a task file may be the work of `plan` (P1171)
					s.Typed = a.Check != "" && !s.Added && s.CheckFrom == "user" && s.Check == a.Check
				}
				err = store.Save()
			}
			if err != nil {
				back()
			}
		} else if note := lateTicks(store.State, steps); note != "" {
			tell(note)
		}
	} else if store.State == nil {
		return problem("%s", cmp.Or(damaged(root), nothingToGoOn))
	} else if a.Cmd == "rework" {
		if wrong := rework(store, a); wrong != "" {
			return problem("%s", wrong)
		}
		if a.Check != "" { // whoever wrote it: this is what the person wants to see pass
			store.State.Theirs = union(store.State.Theirs, inFolder(root, store.State).NamedTests(a.Check))
		}
	}
	if err == nil { // --protect counts also when the task goes on, and not only where it began
		for _, pattern := range inProject(a.Protect, root) {
			if !slices.Contains(store.State.Protect, pattern) {
				store.State.Protect = append(store.State.Protect, pattern)
			}
		}
	}
	if err == nil && a.Task != "" && a.Cmd != "rework" && store.State.Drafted != a.Drafted {
		store.State.Drafted = a.Drafted
		err = store.Save()
	}
	if err == nil && a.Task == "" && store.State.Drafted && accepted(root, store.State) {
		store.State.Drafted = false
		err = store.Save()
	}
	if err == nil {
		switch store.State.Status {
		case "not started": // what was wrong then is asked again
			store.State.Why = ""
		case "done":
			if a.Cmd != "rework" {
				hint("This task was done before, so its checks run again. To begin it anew: %s", anew(a.Task))
			}
		case "finished":
			if a.Cmd != "rework" {
				hint("What was given up stays given up. To have it repaired: untildone rework. To begin this task anew: %s", anew(a.Task))
			}
		}
		store.BeginRun()
		cfg.Confine, cfg.Unconfined = confinement(cfg)
		store.State.Config, store.State.Status, store.State.Trouble = cfg, "running", ""
		err = store.Save()
	}
	if err != nil {
		return problem("%s", proc.Error(err))
	}
	if cfg.Confine != "" {
		store.Log("confined", "how", cfg.Confine, "places", workspace.Writable(root))
	} else if cfg.Unconfined != "" {
		store.Log("confined", "how", "", "why", cfg.Unconfined)
	}
	stop := signals()
	hint("Working in %s. Ctrl-C stops it, and `untildone run` goes on later.", root)
	if !exists(filepath.Join(store.Dir, "original", "list.json")) && hasFiles(root, a.Task) {
		hint("Your files are copied to .untildone/original/files before anything changes them (very large ones are not).")
	}
	if a.ServerCmd == "" {
		var wrong string
		var wait bool
		client := llm.New(a.URL, a.Model, cfg.APIKey, 0)
		client.Left = cfg.Left
		answered, end := make(chan struct{}), live(func() string { return "asking the model server at " + a.URL })
		go func() {
			wrong, wait = unusable(client, a)
			close(answered)
		}()
		for waiting := true; waiting; {
			select {
			case <-answered:
				waiting = false
			case sign := <-stop:
				if sign == supervisor.Doubt { // about a command of the model, and none runs yet
					continue
				}
				end()
				store.Log("interrupted")
				tell(supervisor.Stopped)
				return 130
			}
		}
		end()
		if wrong == "" {
			sayTaken(client, a, tell)
		}
		if !wait {
			store.State.Status, store.State.Why = "not started", oneLine(wrong)
			store.Save()
			return problem("%s", wrong)
		}
		if wrong != "" {
			tell(wrong)
		}
	}
	program, err := os.Executable()
	if err != nil {
		return problem("%s", proc.Error(err))
	}
	keeper := &supervisor.Supervisor{Store: store, Config: cfg, Ordered: worker.MayChange(store.State), Say: tell, Worker: []string{program, "_work"}, Folder: folder, Aside: !worker.RuleOff("aside-stays"), Patient: !worker.RuleOff("server-loads"), KeepGiven: !worker.RuleOff("checks-stay")}
	began := time.Now()
	end := live(func() string { return now(store.Dir, began) })
	inFolder(root, store.State).Work()
	code := keeper.Run(stop)
	end()
	if keeper.Folder.Gone() { // a report or a record here would make the folder again
		return supervisor.CannotRun
	}
	last := store.State
	if store, err = task.Open(root); err != nil {
		return code
	}
	if store.State == nil || store.State.Status == "running" && last.Status != "running" { // the end could not be saved: the disk is full
		store.State = last
	}
	if code == supervisor.CannotRun {
		store.State.Trouble = last.Trouble
	}
	inFolder(root, store.State).Leave() // before the report: from here on a person may change files
	// The word is what decides: with a list of the reasons of its own, this said 0 for a run whose report said UNPROVEN.
	if word, _ := verdict(store.State); word == "UNPROVEN" && (code == 0 || code == supervisor.Finished) {
		code = 4
	}
	if end = func() {}; !a.Quiet {
		end = patient(comparing)
	}
	text, file := report(store, false), filepath.Join(store.Dir, "report.txt")
	end()
	task.WriteText(file, text+"\n")
	say(text)
	if !a.Quiet && !queued {
		next(store.State, root, false)
	}
	return code
}

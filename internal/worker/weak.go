package worker

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// A check that cannot fail proves nothing. So when all is done, the result is spoiled in a copy of the project, to see whether the check notices.
// This changes neither the files, nor the status, nor the exit code: it only tells the user which "done" to look at.

const (
	weakTime   = 60 * time.Second // for all steps together
	weakSlow   = 5                // seconds: a check that takes longer is not tried
	weakLarge  = 200_000          // bytes of a file
	weakBlocks = 6
	weakInputs = 4
)

// FindWeakChecks fills in Step.Weak.
func (w *Worker) FindWeakChecks() {
	where := filepath.Join(w.store.Dir, "spoiled")
	// A ":" ends a name in the variable that keeps git in the copy: then the copy is made elsewhere.
	if strings.Contains(where, ":") {
		temp, err := os.MkdirTemp("", "untildone-spoiled-")
		if err != nil {
			return
		}
		defer os.RemoveAll(temp)
		where = filepath.Join(temp, "spoiled")
	}
	defer func() {
		if wrong := recover(); wrong != nil {
			w.log("harness_error", "error", py.Head(fmt.Sprint(wrong), 300))
		}
		os.RemoveAll(where)
	}()
	if w.state.Spoiled >= 2 { // counted before the work, as everything: a check that kills the worker must not do it for ever
		w.state.Spoiled = 0
		return
	}
	w.state.Spoiled++
	w.save()
	until := time.Now().Add(min(weakTime, time.Duration(max(0, min(1e6, w.cfg.Left()))*float64(time.Second)))) // --hours holds here too
	none := w.space.TooManyToCopy()                                                                            // asked once: what is looked up for each step before its copy took 35 s for 100 steps among 50,000 files
	for _, step := range w.state.Steps {
		step.Weak = nil
		if left := time.Until(until).Seconds(); left > 0 && !w.cfg.Over(0) && !none {
			step.Weak = w.weakness(step, where, until)
		}
		if len(step.Weak) > 0 {
			w.log("weak_check", "step", step.ID, "why", step.Weak)
		}
	}
	w.state.Spoiled = 0
	w.save()
}

// leavesFolder: a part of a path that is `..`. Three dots in a text, `a..b` in a pattern and `{1..5}` lead nowhere.
var leavesFolder = regexp.MustCompile(`(?:^|[^\w.]|\$\w+)\.\.(?:$|[^\w.])`)

// weakness says how the result of a step can be wrong without its check noticing.
func (w *Worker) weakness(step *task.Step, where string, until time.Time) (found []string) {
	if step.Status != "done" || step.Check == "" || step.CheckFrom == "file" || step.CheckFrom == "none" || step.Cost > weakSlow {
		return nil
	}
	if leavesFolder.MatchString(step.Check) || strings.Contains(where, ":") || w.space.Leads(step.Check) || slices.ContainsFunc(os.Environ(), w.leads) {
		return nil // it would look at the real files, and git at the real repository
	}
	results := w.results(step)
	for _, name := range w.tested(step) { // tests must notice when the program is broken, not only when they are gone themselves
		if !slices.Contains(results, name) {
			results = append(results, name)
		}
	}
	if len(results) == 0 {
		return nil
	}
	twin, err := w.space.Twin(where)
	if err != nil {
		return nil
	}
	// git must not find the repository of the user from there
	guard := "unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_COMMON_DIR GIT_OBJECT_DIRECTORY; export GIT_CEILING_DIRECTORIES=" + py.Quote(filepath.Dir(where)) + "; "
	limit := func() float64 { return max(1, min(30, 5*step.Cost+5, time.Until(until).Seconds())) }
	clear := true // else what an earlier run wrote is found in place of what the spoiled program does not write
	passes := func() bool {
		if clear {
			w.clearWrote(twin, results...)
		}
		code, _ := twin.Prove(guard+step.Check, limit(), false)
		return code == 0
	}
	if clear = passes(); !clear {
		twin, err = w.space.Twin(where)
	}
	if err != nil || !clear && !passes() { // it needs something that is not in the copy
		return nil
	}
	for _, name := range keepIf(unique(fileNames(step.Check)), isTest) {
		if tests := w.neverRun(twin, name, guard+step.Check, limit()); len(tests) > 0 {
			found = append(found, fmt.Sprintf("it runs none of the tests in %s (%s)", name, strings.Join(firstOf(tests, 3), ", ")))
		}
	}
	// with runs try while the file has another content. A file that the check itself makes again proves nothing: false.
	with := func(name string, content []byte, try func() bool) bool {
		path := under(twin.Root, name)
		whole, err := os.ReadFile(path)
		if err != nil || time.Now().After(until) || !twin.Holds(path) { // the check can have put a link there, to a file of the user
			return false
		}
		if os.WriteFile(path, content, 0o666) != nil {
			return false
		}
		same := try()
		now, err := os.ReadFile(path)
		return twin.Holds(path) && os.WriteFile(path, whole, 0o666) == nil && same && err == nil && bytes.Equal(now, content)
	}
	for _, name := range results {
		if with(name, nil, passes) {
			found = append(found, fmt.Sprintf("it also passes when %s is empty", name))
			continue
		}
		parts, unnoticed := blocks(under(twin.Root, name)), 0
		for _, rest := range parts {
			if with(name, rest, passes) {
				unnoticed++
			}
		}
		if 2*unnoticed > len(parts) {
			found = append(found, fmt.Sprintf("it does not notice when a part of %s is missing (%d of %d parts tried)", name, unnoticed, len(parts)))
		}
	}
	for _, name := range unique(fileNames(step.Text)) {
		if slices.Contains(results, name) || !isFile(under(twin.Root, name)) {
			continue
		}
		for _, command := range firstOf(searched(step.Check), 2) {
			code, before := twin.Run(guard+command, limit(), false)
			if code != 0 || py.Strip(before) == "" {
				continue
			}
			if with(name, nil, func() bool { code, now := twin.Run(guard+command, limit(), false); return code == 0 && now == before }) {
				found = append(found, fmt.Sprintf("`%s` prints the same when %s is empty, so the answer may be written into the program", command, name))
			}
		}
	}
	// The input that only the check names, as in `python3 total.py in.txt | grep -qx 6` for a task that says FILE: nothing was said of `print(6)`.
	for _, command := range firstOf(unique(slices.Concat(searched(step.Check), comparedText(step.Check))), 2) {
		_, texts := w.goesInto(command)
		texts = keepIf(texts, func(name string) bool { return !slices.Contains(results, name) })
		if len(texts) == 0 || len(texts) > weakInputs || slices.ContainsFunc(texts, func(name string) bool { return slices.Contains(fileNames(step.Text), name) }) ||
			slices.ContainsFunc(comparedIn(step), func(c compared) bool { return c.command == command }) { // looked at above, or by the last look
			continue
		}
		code, before := twin.Run(guard+command, limit(), false)
		if code != 0 || py.Strip(before) == "" || answersInItsWords(w.state.Goal, before) {
			continue
		}
		same := func() bool { code, now := twin.Run(guard+command, limit(), false); return code == 0 && now == before }
		for _, name := range texts {
			inner := same
			same = func() bool { return with(name, nil, inner) }
		}
		if same() {
			found = append(found, fmt.Sprintf("`%s` prints the same when %s is empty, so the answer may be written into the program", command, strings.Join(texts, " and ")))
		}
	}
	if len(found) > 0 && !passes() { // the checks have changed the copy
		return nil
	}
	return found
}

var textCompared = regexp.MustCompile(`(?:\[|\btest) +"?\$\(([^()]+)\)"? +(?:==?|-eq) `)

// comparedText are the commands whose output a check compares with a text in the check: `[ "$(python3 total.py in.txt)" = 6 ]`.
func comparedText(check string) (commands []string) {
	for _, m := range textCompared.FindAllStringSubmatch(check, -1) {
		commands = append(commands, strings.TrimSpace(m[1]))
	}
	return commands
}

var defTest = regexp.MustCompile(`^(\s*)(?:async )?def (test\w*)\(`)

// neverRun are the tests in a file when the check starts the file and none of them. `python3 test_add.py` with nothing but functions in it ends with 0
// whatever the program does, and nobody was told. Python says which lines were run; where it cannot, nothing is said.
func (w *Worker) neverRun(twin *workspace.Space, name, check string, seconds float64) (tests []string) {
	text, good := readStrict(under(twin.Root, name))
	if !good || !strings.HasSuffix(name, ".py") {
		return nil
	}
	code, noted := twin.Lines(check, seconds)
	path, err := filepath.EvalSymlinks(under(twin.Root, name))
	if code != 0 || err != nil {
		return nil
	}
	ran := map[string]bool{}
	for _, row := range strings.Split(noted, "\n") {
		if line, is := strings.CutPrefix(row, path+"\t"); is {
			ran[line] = true
		}
	}
	lines := strings.Split(text, "\n")
	for n, line := range lines {
		m := defTest.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if !strings.HasSuffix(py.Strip(line), ":") { // all on one line: that it was defined looks as if it was run
			return nil
		}
		for at := n + 1; at < len(lines); at++ {
			if inner := lines[at]; py.Strip(inner) != "" && len(inner)-len(strings.TrimLeft(inner, " \t")) <= len(m[1]) {
				break
			}
			if ran[fmt.Sprint(at+1)] {
				return nil
			}
		}
		tests = append(tests, m[2])
	}
	if len(ran) == 0 {
		return nil
	}
	return tests
}

// leads: does this variable send programs to the project, wherever they run? PYTHONPATH can. Those left out here do not.
func (w *Worker) leads(pair string) bool {
	name, value, _ := strings.Cut(pair, "=")
	return !slices.Contains([]string{"PWD", "OLDPWD", "PATH", "VIRTUAL_ENV", "_"}, name) && w.space.Leads(value)
}

// tested are the programs that the tests in the check of a step are about, as far as this task has written them.
func (w *Worker) tested(step *task.Step) (names []string) {
	for _, test := range keepIf(unique(fileNames(step.Check)), isTest) {
		text, _ := readStrict(under(w.space.Root, test))
		for _, other := range w.state.Steps {
			for _, name := range slices.Concat(other.Creates, other.Touched) {
				module := strings.TrimSuffix(filepath.Base(name), ".py")
				if strings.HasSuffix(name, ".py") && !isTest(name) && strings.Contains(text, module) && w.exists(name) && !w.unwritable(name) {
					names = append(names, name)
				}
			}
		}
	}
	return firstOf(unique(names), 3)
}

// results are the files a step made or changed. A file that it only brought to another place is not one: that is compared elsewhere.
func (w *Worker) results(step *task.Step) []string {
	names := step.Creates
	if len(names) == 0 {
		names = step.Touched
	}
	if len(names) == 0 {
		names = w.spoken(step.Text)
	}
	before := w.space.Began(filepath.Join(w.store.Dir, "original"))
	return firstOf(keepIf(unique(names), func(name string) bool {
		path := under(w.space.Root, name)
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > weakLarge || w.unwritable(name) {
			return false
		}
		return before == nil || !slices.ContainsFunc(before.Files(), func(old string) bool {
			kept := before.Kept(old)
			return kept != "" && workspace.Same(kept, path)
		})
	}), 4)
}

// blocks gives the text of a file without one of its parts, for each part. None for a file with a single line, or that is no text.
func blocks(path string) [][]byte {
	text, good := readStrict(path)
	if !good {
		return nil
	}
	lines := slices.DeleteFunc(strings.SplitAfter(text, "\n"), func(line string) bool { return strings.TrimSpace(line) == "" })
	if len(lines) < 2 {
		return nil
	}
	count, out := min(weakBlocks, len(lines)), [][]byte{}
	for n := range count {
		from, to := n*len(lines)/count, (n+1)*len(lines)/count
		out = append(out, []byte(strings.Join(lines[:from], "")+strings.Join(lines[to:], "")))
	}
	return out
}

package worker

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// Checks: the only way anything becomes done.

var (
	traceLine = py.Compile(`^\++ `, py.M)
	passedN   = py.Compile(`\b(\d+) passed`)
)

// Judge says what makes this command useless as a check, tried on the files as they are now. "" = nothing.
func Judge(space *workspace.Space, command string, seconds float64) string {
	before := space.Fingerprint()
	code, output := space.Prove(command, seconds, false)
	broken := ""
	if found := cannotRun.Search(output); found != nil { // the line it is in; not one pattern with .* on both sides, that takes very long on a long line
		broken = output[strings.LastIndex(output[:found.Start(0)], "\n")+1:]
		broken, _, _ = strings.Cut(broken, "\n")
	}
	switch {
	case space.Fingerprint() != before:
		return "it changes files; a check may only look at or run the result"
	case code == 0:
		return "it already passes, before any work"
	case code == workspace.TimedOut:
		return fmt.Sprintf("it did not end within %s seconds", py.G(seconds))
	case code == workspace.RanAway:
		return strings.TrimRight(output[strings.LastIndex(output, "[stopped: ")+1:], "]")
	case broken != "":
		return "it cannot run: " + py.Head(broken, 160)
	// 127 also means that a script the step has yet to write is missing: that is a proper failure
	case code == 126 || code == 127 && !strings.Contains(output, "No such file"):
		return "it cannot run: " + py.Head(output, 160)
	}
	return ""
}

// check runs it, and sees to it that what the step moves is still what it was.
func (w *Worker) check(step *task.Step) bool {
	passed := w.measure(step)
	text, changed := w.setRight(step, passed)
	if w.misplaced = text; text == "" {
		return passed
	}
	if changed {
		passed = w.measure(step)
	}
	if passed {
		text = "But this is not right yet: " + text
	}
	exit, output, _ := strings.Cut(step.LastCheck, "\n")
	step.LastCheck = strings.TrimRight(exit+"\n"+text+"\n"+output, "\n")
	return false
}

func (w *Worker) measure(step *task.Step) bool {
	restored, err := w.space.RestoreProtected()
	must(err)
	if len(restored) > 0 {
		w.log("protected_restored", "files", restored)
	}
	reached, said := filepath.Join(w.store.Dir, "reached"), filepath.Join(w.store.Dir, "said")
	os.Remove(reached)
	os.Remove(said)
	before := w.space.Files()
	started := time.Now()
	code, output := w.space.Prove(step.Check, w.cfg.CheckTimeout, true)
	w.recheckCost = time.Since(started).Seconds()
	if truth := answersIn(step.Check); len(truth) > 0 { // a program that writes over the answer while it is compared proves nothing
		changed, err := w.space.RestoreProtected()
		must(err)
		if changed = keepIf(changed, func(name string) bool { return slices.Contains(truth, name) }); len(changed) > 0 {
			w.log("protected_restored", "files", changed)
			code, output = max(code, 1), strings.TrimLeft(output+"\nThe program wrote over "+strings.Join(changed, ", ")+
				", the right answer it is compared with (undone). With this input it must only print.", "\n")
		}
	}
	trace := ""
	if code != 0 && w.recheckCost < 5 && (output == "" || strings.Contains(step.Check, "&&")) {
		_, trace = w.space.Run("set -x; "+step.Check, w.cfg.CheckTimeout, false)
	}
	step.Score, step.Aim = w.howFar(output, trace, reached), task.Aim{}
	if code != 0 && output == "" && trace != "" {
		// `grep -q` and `test` fail without a word; the shell's trace shows which part failed and with what values
		output = "the check printed nothing; the last command below is the one that failed:\n" + strings.Join(lastOf(py.Splitlines(trace), 8), "\n")
		words, aim := plainly(trace, w.space.Root)
		output += words
		step.Aim = aim
		for _, command := range firstOf(searched(step.Check), 3) {
			_, printed := w.space.Run(command, w.cfg.CheckTimeout, true)
			if printed = clip(printed, 500); printed == "" {
				printed = "(nothing)"
			}
			output += fmt.Sprintf("\nThe command `%s` printed:\n%s", command, printed)
		}
	}
	step.LastCheck = fmt.Sprintf("exit %d\n%s", code, clip(output, 1800))
	if code != 0 && output != "" && !strings.HasPrefix(output, "the check printed nothing") {
		step.LastCheck += failedCommand(trace)
	}
	if code != 0 {
		words := inWords(step.Check, output)
		if strings.Contains(words, "NOTHING was printed") {
			words += w.cannotPrint(step.Check)
		}
		step.LastCheck += words
		if !strings.Contains(output, "short test summary info") { // tests start programs that must fail: only the tests say which failure is one
			step.LastCheck += overheard(said)
		}
		step.LastCheck += w.appeared(before)
	}
	if lines := examplesIn(step.Check); code != 0 && len(lines) > 0 {
		step.LastCheck += "\nIn words: it is right when " + strings.Join(lines, ", and ") + ". Above, < is what the program printed, > is what is missing."
	}
	if at := slices.Index(restored, workspace.Settings); at >= 0 {
		restored = slices.Delete(restored, at, at+1)
		step.LastCheck += fmt.Sprintf("\n(note: %s is for the settings of the user; your change to it was undone)", workspace.Settings)
	}
	if len(restored) > 0 {
		step.LastCheck += fmt.Sprintf("\n(note: %s belongs to the check; your change to it was undone)", strings.Join(restored, ", "))
	}
	return code == 0
}

// inWords says what a diff shows, when the check compares what was printed with a file. A small model reads "1c1,3" and "<" badly.
// cannotPrint: the programs that the check runs and that hold nothing that prints. An 8B model wrote a program that worked out
// its answer and threw it away; told that nothing was printed, it looked for the mistake in three other files.
func (w *Worker) cannotPrint(check string) string {
	out := ""
	for _, found := range ranProgram.FindAllStringSubmatch(check, 3) {
		path, err := w.space.Resolve(found[1])
		if err != nil {
			continue
		}
		if text, isText := readStrict(path); isText && py.Strip(text) != "" && !printer.MatchString(text) {
			out += fmt.Sprintf("\n%s has no print(...) in it: nothing in it can print. It must print its result.", found[1])
		}
	}
	return out
}

var (
	ranProgram = regexp.MustCompile(`\bpython3?\s+([\w./-]+\.py)\b`)
	printer    = regexp.MustCompile(`\bprint\s*\(|stdout|\bpprint\b|\blogging\b|\becho\b`)
)

// failedCommand: the commands of a check with several that ran, the last of which failed. An 8B model's program said that a file
// does not exist; that the check had given it a folder, which was the point of the step, only the commands show.
func failedCommand(trace string) string {
	ran := keepIf(py.Splitlines(trace), func(line string) bool { return strings.HasPrefix(line, "+") })
	if len(ran) < 2 {
		return ""
	}
	out := "\nThe commands of the check that ran, with their values; the last one is the one that failed:\n" + clip(strings.Join(lastOf(ran, 5), "\n"), 700)
	for _, word := range firstOf(keepIf(strings.Fields(ran[len(ran)-1]), func(word string) bool { return strings.HasPrefix(word, "/") }), 3) {
		// what the check made for the command is nowhere in the project: say what it is
		if info, err := os.Stat(word); err == nil && info.IsDir() {
			names := []string{}
			if entries, err := os.ReadDir(word); err == nil {
				for _, entry := range firstOf(entries, 8) {
					names = append(names, entry.Name())
				}
			}
			out += fmt.Sprintf("\n%s is a FOLDER. In it: %s", word, cmp.Or(strings.Join(names, ", "), "nothing"))
		} else if err == nil && !strings.HasPrefix(word, "/usr/") && !strings.HasPrefix(word, "/bin/") {
			out += fmt.Sprintf("\n%s is a file of %d bytes", word, info.Size())
		}
	}
	return out
}

func inWords(check, output string) string {
	if !strings.Contains(check, "| diff ") || strings.Contains(output, "Traceback (most recent call last)") {
		return "" // with a traceback, that nothing was printed is not the news
	}
	printed, wanted, something := 0, 0, false
	for _, line := range py.Splitlines(output) {
		if rest, is := strings.CutPrefix(line, "<"); is {
			printed++
			something = something || py.Strip(rest) != ""
		} else if strings.HasPrefix(line, ">") {
			wanted++
		}
	}
	switch {
	case wanted == 0 && printed == 0:
		return ""
	case !something:
		return "\nIn words: NOTHING was printed. The lines marked > must be printed."
	case wanted == 0:
		return "\nIn words: the lines marked < were printed and are too much."
	}
	return "\nIn words: the lines marked < were printed and are wrong. The lines marked > must be printed instead."
}

// appeared: files that are new since the check started. A program that writes its answer to a file instead of printing it, or to
// a file with another name, prints nothing wrong; only the new file says where the answer went.
func (w *Worker) appeared(before []string) string {
	var names []string
	for _, path := range w.space.Files() {
		if !slices.Contains(before, path) {
			names = append(names, w.space.Rel(path))
		}
	}
	if len(names) == 0 || len(names) > 20 {
		return ""
	}
	out := "\nWhile the check ran, new files appeared here: " + strings.Join(firstOf(names, 5), ", ")
	if text, isText := readStrict(under(w.space.Root, names[0])); isText && py.Strip(text) != "" {
		out += fmt.Sprintf("\n%s starts with: %s", names[0], py.Head(flat(text), 120))
	}
	return out
}

// overheard: the commands that the program started, that failed, and whose words the program kept to itself. An 8B model whose
// program gave tesseract an empty file saw "returned non-zero exit status 1" 35 times and never what tesseract had said; it went
// looking for tesseract instead.
func overheard(path string) string {
	text, _ := py.ReadText(path)
	var rows []string
	left := ""
	for _, line := range py.Splitlines(text) {
		value, err := py.Loads(line)
		one, is := value.(*py.Object)
		if err != nil || !is {
			continue
		}
		if file := one.String("left"); file != "" { // only the last one: the commands of the check before it passed
			left = fmt.Sprintf("\nThe program ended itself: %s line %v, in %s, called sys.exit(%s).", file, one.Get("line"), one.String("in"), one.String("code"))
			if values, is := one.Get("values").(*py.Object); is && len(values.Keys()) > 0 {
				var held []string
				for _, name := range values.Keys() {
					held = append(held, fmt.Sprintf("%s = %s", name, values.String(name)))
				}
				left += " There, " + strings.Join(held, ", ")
			}
			continue
		}
		rows = slices.DeleteFunc(rows, func(row string) bool { return strings.Contains(row, "said: "+one.String("said")) }) // the same again
		rows = append(rows, fmt.Sprintf("\nA command that the program started failed: %s\nIt ended with exit code %v and said: %s", one.String("command"), one.Get("exit"), one.String("said")))
	}
	return strings.Join(lastOf(rows, 2), "") + left
}

// howFar says how far a failing check got: parts of the command, tests passed, line of the test script. More is closer.
//
// Only places the model cannot write to count: a line number in its own file says nothing.
func (w *Worker) howFar(output, trace, reached string) []int {
	line := 0
	text, _ := py.ReadText(reached)
	for _, row := range py.Splitlines(text) {
		name, number, _ := strings.Cut(row, "\t")
		n, err := strconv.Atoi(py.Strip(number))
		if name != "<string>" && !w.space.IsProtected(w.inside(name)) {
			continue
		}
		if err != nil {
			break
		}
		line = n
	}
	tests := 0
	for _, number := range passedN.FindAll(output) {
		n, _ := strconv.Atoi(number)
		tests += n
	}
	return []int{len(traceLine.FindIter(trace)), tests, line}
}

// inside is the name of a path relative to the workspace, "" if it is elsewhere.
func (w *Worker) inside(name string) string {
	name = pathText(name)
	if !strings.HasPrefix(name, "/") {
		return name
	}
	rel, within := strings.CutPrefix(name, strings.TrimSuffix(w.space.Root, "/")+"/")
	if !within {
		return ""
	}
	return rel
}

// brokenBy lists the finished steps whose checks fail now. Only the cheap ones are watched all the time; the end checks them all.
func (w *Worker) brokenBy(step *task.Step) []*task.Step {
	var out []*task.Step
	for _, other := range w.state.Steps {
		if other.Status == "done" && other.Check != "" && other.Cost < 3 && other != step {
			if code, _ := w.space.Prove(other.Check, min(20, w.cfg.CheckTimeout), false); code != 0 {
				out = append(out, other)
			}
		}
	}
	return out
}

func farther(score, than []int) bool { return slices.Compare(score, than) > 0 }

// ---- the end of a step ----

func (w *Worker) finish(step *task.Step, how string) {
	step.Status, step.Cost = "done", w.recheckCost
	step.Prints = []string{}
	if w.recheckCost < 5 { // a later step often needs the result
		for _, command := range firstOf(searched(step.Check), 2) {
			if code, output := w.space.Run(command, w.cfg.CheckTimeout, false); code == 0 && py.Strip(output) != "" {
				line := strings.Join(py.Splitlines(py.Strip(output)), " / ")
				step.Prints = append(step.Prints, fmt.Sprintf("`%s` prints: %s", command, clip(line, 160)))
			}
		}
	}
	w.forgetSnapshots(step)
	w.log("step_done", "step", step.ID, "how", how, "attempts", step.Attempts, "turns", step.Turns)
	w.save()
}

// settle: enough. Keep the best version and move on. It is reported as not passing, never as done.
func (w *Worker) settle(step *task.Step, why string) {
	some := slices.ContainsFunc(step.Creates, w.exists) // one file of two is not "nothing"
	step.Status, step.Empty = "settled", !some && !w.produced(step)
	w.forgetSnapshots(step)
	w.log("settled", "step", step.ID, "why", why, "empty", step.Empty)
	w.save()
}

func (w *Worker) forgetSnapshots(step *task.Step) {
	w.start.files = nil
	os.RemoveAll(w.snapshot(step, ""))
	os.RemoveAll(w.snapshot(step, "-best"))
	for _, other := range w.state.Steps {
		other.Saved = 0 // the finished work belongs in every later "as it was"
	}
}

func (w *Worker) snapshot(step *task.Step, kind string) string {
	return filepath.Join(w.store.Dir, "snapshot", fmt.Sprintf("step%d%s", step.ID, kind))
}

func (w *Worker) setAside(step *task.Step, kind string) string {
	return filepath.Join(w.store.Dir, "set-aside", fmt.Sprintf("step%d%s-turn%d", step.ID, kind, step.Turns))
}

// startClean: after a while without success, begin again from the files as they were. Broken leftovers can trap a small model.
func (w *Worker) startClean(step *task.Step) {
	saved := w.setAside(step, "")
	files := w.backTo(w.snapshot(step, ""), saved, true)
	step.Touched, step.Best = []string{}, nil
	w.log("start_clean", "step", step.ID, "files", firstOf(files, 20), "kept_in", saved)
}

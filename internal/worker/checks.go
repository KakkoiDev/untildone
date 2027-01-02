package worker

import (
	"cmp"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/proc"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// Checks: the only way anything becomes done.

var (
	traceLine = py.Compile(`^\++ `, py.M)
	passedN   = py.Compile(`\b(\d+) passed`)
)

// Judged is what came of trying a command as a check.
type Judged struct {
	Useless string   // what makes it useless; "" = nothing
	Undone  []string // files that it had written, changed or removed, and that are as before again
	Lost    []string // those that could not be put back
}

// Judge tries a command as a check, on the files as they are now, and leaves them as they were, whatever it did. What it wrote goes to
// the folder aside. A proposal of an 8B model, `python3 logstats.py access.log > stats.txt && ...`, was refused because it changes files, and
// the empty stats.txt stayed: the next proposal then "already passed", and the model took the file for its own work.
func Judge(space *workspace.Space, command string, seconds float64, aside string) (judged Judged) {
	if !ruleOff("clean-proposals") {
		trial, err := space.Try()
		if err != nil {
			return Judged{Useless: "it could not be tried: " + proc.Error(err)}
		}
		defer trial.End()
		defer func() { judged.Undone, judged.Lost = trial.PutBack(aside) }()
	}
	judged.Useless = tried(space, command, seconds)
	return
}

// judge is Judge for a check that the model proposes.
func (w *Worker) judge(check string) string {
	aside := w.Aside
	for n := 1; aside == "" || w.Aside == "" && exists(aside); n++ { // one folder per time
		aside = filepath.Join(w.space.Root, ".untildone", "set-aside", fmt.Sprintf("proposal-%d", n))
	}
	trying := filepath.Join(w.space.Root, workspace.Trying) // what Judge keeps is gone with a worker that is killed
	_ = w.space.Save(trying)                                // no room: then Judge alone puts back
	defer func() {
		os.RemoveAll(trying)
		os.Remove(filepath.Dir(trying)) // `draft` has no folder of its own there; one with anything in it stays
	}()
	judged := Judge(w.space, check, 30, aside)
	if len(judged.Undone)+len(judged.Lost) > 0 {
		w.log("proposal_undone", "check", check, "files", firstOf(judged.Undone, 20), "lost", firstOf(judged.Lost, 20), "kept_in", aside)
	}
	return judged.Useless
}

// wantedLine is a line of diff with what the answer has and the program did not print.
var wantedLine = regexp.MustCompile(`(?m)^> .*$`)

func tried(space *workspace.Space, command string, seconds float64) string {
	before := space.Fingerprint()
	code, output := space.Prove(command, seconds, false)
	broken, said, told := "", output, cannotRun
	if len(comparisons(command)) > 0 {
		told = shellSays // what is compared is what a program says, and that may be "usage:"
	}
	if strings.Contains(command, "diff") { // what the person wants to see printed: `usage: add.py FILE` in their example says nothing of the check
		said = wantedLine.ReplaceAllString(output, "")
	}
	if found := told.Search(said); found != nil { // the line it is in; not one pattern with .* on both sides, that takes very long on a long line
		broken = said[strings.LastIndex(said[:found.Start(0)], "\n")+1:]
		broken, _, _ = strings.Cut(broken, "\n")
	}
	switch {
	case space.Fingerprint() != before:
		return "it changes files; a check may only look at or run the result"
	case code == 0 && noTestsRan(command, output): // the step writes the first one
		return ""
	case code == 0:
		return alreadyPasses
	case stoppedLate(code, output):
		return fmt.Sprintf("it did not end within %s seconds", py.G(seconds))
	case code == workspace.RanAway && strings.Contains(output, "[stopped: "): // 125 alone does not say it either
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
		if missing := unique(slices.Concat(w.notMade(step), w.notStarted(step), w.goneSince(step))); passed && len(missing) > 0 {
			step.LastCheck = "exit 1\nRequired file missing: " + strings.Join(missing, ", ")
			step.Score = []int{math.MaxInt32, -len(missing)} // farther than any version whose check fails
			return false
		}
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

const notTheSame = "(note: this check failed, and passed when it was run once more with nothing changed, to see which of its commands fails. It does not say " +
	"the same each time: something that it looks at, or that a program in it does, is not the same in every run.)"

// stoppedLate: the time of the command ran out. 124 alone does not say it: a program can end with that itself.
func stoppedLate(code int, output string) bool {
	return code == workspace.TimedOut && strings.Contains(output, "[stopped after ")
}

// measure runs the check, and when it passes, sees whether the program used what goes in.
func (w *Worker) measure(step *task.Step) bool {
	if !w.runCheck(step) {
		return false
	}
	said := w.oldOutput(step, w.cfg.CheckTimeout)
	if said == "" {
		said = w.typedIn(step)
	}
	if said != "" { // a program that prints nothing yet is nearer to the goal than this one
		step.LastCheck, step.Score = "exit 1\n"+said, nil
	}
	return said == ""
}

// putTestsBack: no check runs on a test that the model has changed.
func (w *Worker) putTestsBack() []string {
	restored, err := w.space.RestoreProtected()
	must(err)
	if len(restored) > 0 {
		w.log("protected_restored", "files", restored, "kept_in", w.space.SetAside(restored))
	}
	return restored
}

func (w *Worker) runCheck(step *task.Step) bool {
	restored := w.putTestsBack()
	reached, said := filepath.Join(w.store.Dir, "reached"), filepath.Join(w.store.Dir, "said")
	os.Remove(reached)
	os.Remove(said)
	before, stamps := w.space.Files(), w.stamps()
	started := time.Now()
	check := w.asRun(step)
	code, output := w.space.Prove(check, w.cfg.CheckTimeout, true)
	// The limit of the run cut it off, not its own time: now it is a look after the limit, which has its 10 seconds (P4).
	if stoppedLate(code, output) && w.cfg.Over(0) && time.Since(started) < workspace.AfterTheLimit*time.Second {
		code, output = w.space.Prove(check, w.cfg.CheckTimeout, true)
	}
	w.recheckCost = time.Since(started).Seconds()
	w.noteWrote(step, stamps)
	wroteOver, failed := false, code != 0
	if truth := w.answersOf(step); len(truth) > 0 { // a program that writes over the answer while it is compared proves nothing
		changed, err := w.space.RestoreProtected()
		must(err)
		if changed = keepIf(changed, func(name string) bool { return slices.Contains(truth, name) }); len(changed) > 0 {
			w.log("protected_restored", "files", changed, "kept_in", w.space.SetAside(changed))
			wroteOver = true
			code, output = max(code, 1), strings.TrimLeft(output+"\nThe program wrote over "+strings.Join(changed, ", ")+
				", the right answer it is compared with (undone). With this input it must only print.", "\n")
		}
	}
	fresh := false
	if code != 0 && !wroteOver { // in the copy it would write over the answer as well, and pass
		if now, printed, tried := w.afresh(step, output, w.cfg.CheckTimeout); tried && (now == 0 || py.Strip(printed) != "" && len(printed) < len(output)) {
			code, output, fresh = now, printed, true // else the model sees the notes of forty earlier looks
		}
	}
	if code == 0 {
		if died := w.fromBefore(step, output, w.cfg.CheckTimeout); died != "" {
			code, output = 1, died
		}
	}
	trace := ""
	if code != 0 && w.recheckCost < 5 && (output == "" || strings.Contains(step.Check, "&&")) && !stoppedLate(code, output) { // a trace of one that hung only hangs again
		// What is shown comes from ONE run. A check that makes a folder with mktemp gave another name in each run: an 8B model read
		// "File /tmp/tmp.K5c does not exist" above "/tmp/tmp.BAK is a FOLDER" and could not know that they were the same thing.
		os.Remove(reached)
		os.Remove(said)
		again, printed, ran := w.space.Traced(check, w.cfg.CheckTimeout)
		if check != step.Check {
			ran = withoutCase(ran)
		}
		if trace = ran; again == code && !fresh && output != "" && py.Strip(printed) != "" && !strings.Contains(output, "The program wrote over ") {
			output = printed
		}
		// The run that is traced passed, and the check had failed by itself: its trace shows no command that failed. Of `[ ... ] && grep -q ok out.txt`,
		// which passed every second time, the model and the person were told that "the last command below is the one that failed" and that out.txt
		// "must NOT contain the text ok: take it out". What is true is said instead.
		if again == 0 && failed && !wroteOver {
			trace, output = "", strings.TrimLeft(output+"\n"+notTheSame, "\n")
		}
		_, err := w.space.RestoreProtected()
		must(err)
	}
	step.NoTests = code == 0 && noTestsRan(step.Check, output)
	output, unknown := unknownArguments(output)
	step.Score, step.Aim = w.howFar(output, trace, reached), task.Aim{}
	earlier := ""
	if code != 0 && output == "" && trace != "" {
		earlier = w.earlierPart(step.Check, code, said)
	}
	if earlier != "" {
		output = earlier
	} else if code != 0 && output == "" && trace != "" {
		// `grep -q` and `test` fail without a word; the shell's trace shows which part failed and with what values
		output = "the check printed nothing; the last command below is the one that failed:\n" + strings.Join(lastOf(py.Splitlines(trace), 8), "\n")
		words, aim := plainly(trace, w.space.Root)
		output += words
		if step.CheckFrom == "model" && !ruleOff("honest-words") {
			// What the user's check looks for has to be in the file. What the model's own check looks for is a guess: put in by untildone,
			// "a line that contains roman.py" was the last line of a program that had been right. The guess may be wrong, not the file.
			aim.File, aim.Text = "", ""
		}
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
		step.LastCheck += w.whereItStopped(step.Check, output) + failedCommand(step.Check, trace)
	}
	if code != 0 {
		step.LastCheck += w.cameFurther(step, trace)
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
		step.LastCheck += w.neverCalled(step) + unknown
		step.LastCheck += w.missingNames() + w.staleNames()
		if !stoppedLate(code, output) {
			step.LastCheck += w.onlyTheExit(step.Check, output)
		}
	}
	if lines := failedExamples(step.Check, trace); code != 0 && earlier == "" && len(lines) > 0 {
		step.LastCheck += "\nIn words: it is right when " + strings.Join(lines, ", and ") + ". Above, < is what the program printed, > is what is missing." + onlySpaces(output) + whereItDiffers(output)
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
	out, seen := "", map[string]bool{}
	for _, found := range ranProgram.FindAllStringSubmatch(check, -1) {
		if seen[found[1]] || len(seen) == 3 {
			continue // the check runs it on several examples: said once
		}
		seen[found[1]] = true
		path, err := w.space.Resolve(found[1])
		if err != nil {
			continue
		}
		if text, isText := readStrict(path); isText && py.Strip(text) != "" && !w.canPrint(w.space.Rel(path), map[string]bool{}) {
			out += fmt.Sprintf("\n%s has no print(...) in it: nothing in it can print. It must print its result.", found[1])
		}
	}
	return out
}

// canPrint: the program prints, or a file of the project that it imports does.
func (w *Worker) canPrint(name string, seen map[string]bool) bool {
	text, isText := readStrict(under(w.space.Root, name))
	if seen[name] = true; !isText || printer.MatchString(text) {
		return isText
	}
	for _, m := range importLine.FindAllStringSubmatch(text, -1) {
		for _, word := range moduleName.FindAllString(m[1], -1) {
			for _, part := range []string{strings.ReplaceAll(word, ".", "/") + ".py", filepath.Join(filepath.Dir(name), strings.ReplaceAll(word, ".", "/")+".py")} {
				if !seen[part] && isFile(under(w.space.Root, part)) && w.canPrint(part, seen) {
					return true
				}
			}
		}
	}
	return false
}

var (
	importLine = regexp.MustCompile(`(?m)^[ \t]*(?:from|import)[ \t]+(.+)$`)
	moduleName = regexp.MustCompile(`\w+(?:\.\w+)*`)
	ranProgram = regexp.MustCompile(`\bpython3?\s+([` + letter + `./-]+\.py)\b`)
	printer    = regexp.MustCompile(`\bprint\s*\(|stdout|\bpprint\b|\blogging\b|\becho\b|\bwfile\b|serve_forever`)
)

// failedCommand: the commands of a check with several that ran, the last of which failed. An 8B model's program said that a file
// does not exist; that the check had given it a folder, which was the point of the step, only the commands show.
func failedCommand(check, trace string) string {
	ran := inOrder(check, trace)
	if len(ran) < 2 {
		return ""
	}
	return "\nThe commands of the check that ran, with their values; the last one is the one that failed:\n" + clip(strings.Join(lastOf(ran, 5), "\n"), 700) + whatIs(strings.Join(lastOf(ran, 2), "\n"))
}

// ownHelpers are the commands that sameAs puts around a comparison, as bash traces them. None of them can be what failed.
var ownHelpers = []string{"+ echo", "++ echo", `+ sed -e '/^[[:space:]]*$/d'`, `+ sed -e 's/[[:space:]]*$//' -e '/^$/d'`, `++ sed -e 's/[[:space:]]*$//' -e '/^$/d'`}

var comparesInput = regexp.MustCompile(`^\+ diff (?:.* )?- \S`)

// inOrder are the commands of a trace with the one that failed at the end. The parts of a pipe run side by side and are traced in any
// order: of 1160 times that a model was told "the last one is the one that failed", the last one was `+ echo` 469 times, and the program
// that printed the wrong lines was not among the five that were shown.
func inOrder(check, trace string) []string {
	ran := keepIf(py.Splitlines(trace), func(line string) bool { return strings.HasPrefix(line, "+") })
	if slices.ContainsFunc(ran, func(line string) bool { return strings.HasPrefix(line, "+ diff - /dev/fd/") }) {
		ran = keepIf(ran, func(line string) bool { return !slices.Contains(ownHelpers, line) })
	}
	at := -1
	for n, line := range ran {
		if comparesInput.MatchString(line) {
			at = n
		}
	}
	if at < 0 {
		return firstLevelLast(ran)
	}
	beside := func(line string) bool { // the program whose output it compares
		return strings.Contains(unquoted(check), unquoted(strings.TrimPrefix(line, "+ "))+" | diff ")
	}
	after := keepIf(ran[at+1:], func(line string) bool { return strings.HasPrefix(line, "+ ") })
	if len(failedExamples(check, trace)) > 0 || len(after) == 1 && beside(after[0]) {
		ran = append(slices.Delete(slices.Clone(ran), at, at+1), ran[at])
	}
	return firstLevelLast(ran)
}

// firstLevelLast is a trace without the lines of a `<( )` that come after the last command of the first level. Such a part runs
// beside the command that reads it and is traced after it: "the last one is the one that failed" then pointed at `++ echo`.
func firstLevelLast(ran []string) []string {
	for len(ran) > 0 && strings.HasPrefix(ran[len(ran)-1], "++") && slices.ContainsFunc(ran, func(line string) bool { return strings.HasPrefix(line, "+ ") }) {
		ran = ran[:len(ran)-1]
	}
	return ran
}

// whatIs says of the paths in a command what they are: what the check made for the command is nowhere in the project.
func whatIs(command string) string {
	out := ""
	for _, word := range firstOf(unique(keepIf(strings.Fields(command), func(word string) bool { return strings.HasPrefix(word, "/") })), 3) {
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

var defined = regexp.MustCompile(`(?m)^(@.*\n)?(?:async[ \t]+)?def[ \t]+([A-Za-z]\w*)[ \t]*\(`)

// neverCalled: the functions that the step's Python files define and that nothing uses: no file, no step, no check. An 8B model
// that had to add a second way of working to a program wrote the function for it, 5 times of 6, and did not call it; the check
// failed as before, and nothing said why.
// byAFramework: files whose functions a test runner calls by their names (setup_module, pytest_configure, test_x).
var byAFramework = regexp.MustCompile(`^(test_.*|.*_test|conftest|setup|manage|wsgi|asgi)\.py$`)

func (w *Worker) neverCalled(step *task.Step) string {
	own := keepIf(unique(slices.Concat(w.named(step), step.Touched)), func(name string) bool {
		return strings.HasSuffix(name, ".py") && w.exists(name) && !byAFramework.MatchString(filepath.Base(name))
	})
	if len(own) == 0 {
		return ""
	}
	var all strings.Builder
	for _, s := range w.state.Steps {
		all.WriteString(s.Text + "\n" + s.Check + "\n")
	}
	for _, path := range w.space.FilesN(300) {
		if strings.HasSuffix(path, ".py") {
			if text, isText := readStrict(path); isText && len(text) < 400000 {
				all.WriteString(text + "\n")
			}
		}
	}
	everything := all.String()
	out := ""
	for _, name := range firstOf(own, 4) {
		text, isText := readStrict(under(w.space.Root, name))
		if !isText {
			continue
		}
		var idle []string
		for _, m := range defined.FindAllStringSubmatch(text, -1) {
			function := m[2]
			if m[1] != "" || strings.HasPrefix(function, "test") { // what has a decorator, and a test, is called by others
				continue
			}
			if len(regexp.MustCompile(`\b`+function+`\b`).FindAllStringIndex(everything, 2)) < 2 {
				idle = append(idle, function)
			}
		}
		if len(idle) > 0 {
			out += fmt.Sprintf("\n%s defines %s"+nothingCalls+"%s itself and no other file.", name, strings.Join(firstOf(idle, 3), ", "), name)
		}
	}
	return out
}

// cameFurther: the command at which the check failed when it came farthest, said when it now fails before that. A program that
// had to work for a file and for a folder was rewritten for the folder and failed for the file, then back: each failure named
// one of the two, and nothing said that both are asked.
func (w *Worker) cameFurther(step *task.Step, trace string) string {
	ran := inOrder(step.Check, trace)
	if len(ran) < 2 {
		return ""
	}
	if len(step.Best) == 0 || !farther(step.Best, step.Score) {
		last := strings.Join(lastOf(ran, 2), "\n") // two: the parts of a pipe are traced in any order
		step.Far = clip(last, 400) + whatIs(last)
		return ""
	}
	if step.Far == "" || strings.Contains(step.LastCheck, step.Far) {
		return ""
	}
	return "\nBefore, the check came further than now: it passed this part, and failed at the command below. That one must work too, in the same program:\n" + step.Far
}

var (
	fixtureMissing = regexp.MustCompile(`(?m)^E\s+fixture '(\w+)' not found\s*$`)
	fixtureList    = regexp.MustCompile(`(?m)^>\s+(available fixtures: .*|use 'pytest --fixtures \[testpath\]' for help on them\.)\n?`)
)

// unknownArguments: pytest gives a test function only the arguments that it knows. An 8B model's tests asked for `samples_dir`
// in six functions; pytest answers each with the names of thirty fixtures, and the line that says what is wrong was one in
// 3000 characters, most of which were cut. The lists are left out and the matter is said once.
func unknownArguments(output string) (string, string) {
	var names []string
	for _, m := range fixtureMissing.FindAllStringSubmatch(output, -1) {
		names = append(names, m[1])
	}
	if names = unique(names); len(names) == 0 {
		return output, ""
	}
	return fixtureList.ReplaceAllString(output, ""), fmt.Sprintf("\nIn words: pytest does not know the argument %s of the test functions. "+
		"It gives a test only tmp_path (an empty folder of its own), monkeypatch, capsys, and what the file itself defines with @pytest.fixture. "+
		"Everything else a test makes itself, inside the function.", strings.Join(firstOf(names, 4), ", "))
}

// aHunk is the line of a diff that says where: the lines of what was printed, and those of the answer.
var aHunk = regexp.MustCompile(`^(\d+)(?:,(\d+))?[acd]\d+(?:,\d+)?$`)

func inWords(check, output string) string {
	if !strings.Contains(check, "| diff ") || strings.Contains(output, "Traceback (most recent call last)") {
		return "" // with a traceback, that nothing was printed is not the news
	}
	printed, wanted, something, last := 0, 0, false, 0
	for _, line := range py.Splitlines(output) {
		if rest, is := strings.CutPrefix(line, "<"); is {
			printed++
			something = something || py.Strip(rest) != ""
		} else if strings.HasPrefix(line, ">") {
			wanted++
		} else if at := aHunk.FindStringSubmatch(line); at != nil {
			last, _ = strconv.Atoi(cmp.Or(at[2], at[1]))
		}
	}
	switch {
	case wanted == 0 && printed == 0:
		return ""
	case !something && last > printed: // the lines before are right, and diff does not show them
		return "\nIn words: lines are missing. The lines marked > must be printed too."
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

// wentOn: a 40B model was told only where the program ended itself, in an example that shows an error on purpose. It wrote "the program dies there,
// so the later commands never run", and looked for the mistake in the wrong command, in two steps of the same project.
const wentOn = "\nThe check went on after that and ran more, so this end may be right. What is wrong is only what the lines above show."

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
		if one.Get("ran") != nil { // The rule exit-meant: an example also shows what is refused, and there the program has to end itself.
			if left != "" && !strings.HasSuffix(left, wentOn) && !ruleOff("exit-meant") {
				left += wentOn
			}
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
			if hidden, is := one.Get("hidden").(*py.Object); is && !ruleOff("hidden-error") {
				left += hiddenError(hidden)
			}
			continue
		}
		rows = slices.DeleteFunc(rows, func(row string) bool { return strings.Contains(row, "said: "+one.String("said")) }) // the same again
		rows = append(rows, fmt.Sprintf("\nA command that the program started failed: %s\nIt ended with exit code %v and said: %s", one.String("command"), one.Get("exit"), one.String("said")))
	}
	return strings.Join(lastOf(rows, 2), "") + left
}

// hiddenError is the error that the program caught before it ended itself, and the way to it. A 40B model wrote "cannot read line 1" for
// each mistake in its parser, and looked for the one that made it so for 66 turns; Python had known the line all the time.
func hiddenError(hidden *py.Object) string {
	out := "\nIt ended because of this error, which it caught and did not show: " + hidden.String("error")
	if before, _ := hidden.Get("before").(bool); before { // it may have been meant to be caught: only what is known is said
		out = "\nThe last error that it caught before that: " + hidden.String("error")
	}
	way, _ := hidden.Get("way").([]any)
	for n, value := range way {
		at, is := value.(*py.Object)
		if !is {
			continue
		}
		out += fmt.Sprintf("\n  %s line %v, in %s: %s", at.String("file"), at.Get("line"), at.String("in"), at.String("text"))
		if values, is := at.Get("values").(*py.Object); is && n >= len(way)-2 {
			for _, name := range values.Keys() {
				out += fmt.Sprintf("\n      %s = %s", name, values.String(name))
			}
		}
	}
	return out
}

var firstHunk = regexp.MustCompile(`(?m)^(\d+)(?:,\d+)?([acd])(\d+)(?:,\d+)?$`)

// rightLines: how many lines at the beginning are right already, when the check ends with a comparison (the rule right-lines). Counted in whole
// examples only, the way of an interpreter from "it never ends" to "the last line is missing" was no progress at all.
func rightLines(output string) int {
	at := firstHunk.FindStringSubmatch(output)
	if at == nil {
		return 0
	}
	left, _ := strconv.Atoi(at[1])
	right, _ := strconv.Atoi(at[3])
	switch at[2] {
	case "c":
		return min(left, right) - 1
	case "a":
		return min(left, right-1)
	default:
		return min(left-1, right)
	}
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
	score := []int{len(traceLine.FindIter(trace)), tests, line}
	if right := rightLines(output); right > 0 && !ruleOff("right-lines") {
		score = append(score, right)
	}
	return score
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

// brokenBy lists the finished steps whose checks fail now. Only the cheap ones are watched all the time; the end checks them all, also when
// there is no last look (step nil).
func (w *Worker) brokenBy(step *task.Step) []*task.Step {
	var out []*task.Step
	limit, all := min(20, w.cfg.CheckTimeout), step == nil || guess(step)
	if all { // a guess must not undo what a slow check proves
		limit = w.cfg.CheckTimeout
	}
	w.putTestsBack() // a step without a check has none of its own that did it
	for _, other := range w.state.Steps {
		if other.Status == "done" && other.Check != "" && (other.Cost < 3 || all) && other != step {
			code, said := w.space.Prove(w.asRun(other), limit, false)
			if code != 0 {
				if now, _, tried := w.afresh(other, said, limit); tried && now == 0 {
					code = 0
				}
			}
			if code == 0 {
				if died := w.fromBefore(other, said, limit); died != "" {
					code, said = 1, died
				}
			}
			if missing := unique(append(w.notMade(other), w.goneSince(other)...)); code == 0 && len(missing) > 0 { // as in the last look
				code, said = 1, "Required file missing: "+strings.Join(missing, ", ")
			}
			if code == 0 && (other.Cost < 1 || all) {
				if old := w.oldOutput(other, limit); old != "" {
					code, said = 1, old
				}
			}
			// after the limit of the run a command has little time: a slow check that was cut off says nothing
			if code != 0 && !(step == nil && other.Cost >= 3 && w.cfg.Over(0) && stoppedLate(code, said)) {
				if w.brokeSays == nil {
					w.brokeSays = map[int]string{}
				}
				w.brokeSays[other.ID] = said
				out = append(out, other)
			}
		}
	}
	return out
}

func farther(score, than []int) bool { return slices.Compare(score, than) > 0 }

// ---- the end of a step ----

func (w *Worker) finish(step *task.Step, how string) {
	if !earned(step) {
		// The check that failed is the step's check again. So the report shows it with what it said, the exit code is that of a check that
		// does not pass, and the last look runs it once more: later work may have repaired the file.
		step.Check, step.CheckFrom, step.LastCheck = step.Dropped, "model", step.DroppedSaid
		if tries(step) == step.CheckTurn || !w.check(step) { // after more work it is asked once more: the file may have come only then
			step.Final = true // the work on it is over at the same moment as ever, also with --hours
			w.settle(step, "its check failed for so long that it may be impossible, and nothing else shows that the result is right")
			return
		}
	}
	step.Status, step.Cost = "done", w.recheckCost
	w.keepMade(step)
	step.Prints = []string{}
	if w.recheckCost < 5 { // a later step often needs the result
		for _, command := range firstOf(searched(step.Check), 2) {
			if code, output := w.space.Run(command, w.cfg.CheckTimeout, false); code == 0 && py.Strip(output) != "" {
				line := strings.Join(py.Splitlines(py.Strip(output)), " / ")
				step.Prints = append(step.Prints, fmt.Sprintf("`%s` prints: %s", command, clip(line, 160)))
			}
		}
	}
	w.log("step_done", "step", step.ID, "how", how, "attempts", step.Attempts, "turns", step.Turns)
	w.saveEnd(step)
}

// earned: may this step be called done? A check of the model that fails for ten tries is dropped, because a small model writes
// checks that no program can pass, and the run must not hang on them. That says something about the check, nothing about the
// file. An 8B model's csvjson.py failed its comparison eight times; then `test -s csvjson.py` made the step "done" at once, and
// the next step was told that the mistake is not in that file. Another check of the model that passes does count, but not in
// place of tests: those ran, and failed.
func earned(step *task.Step) bool {
	return step.Dropped == "" || step.Check == step.Dropped || ruleOff("earned-done") || step.CheckFrom == "model" && !showsResults(step.Dropped)
}

// settle: enough. Keep the best version and move on. It is reported as not passing, never as done.
func (w *Worker) settle(step *task.Step, why string) {
	some := slices.ContainsFunc(step.Creates, w.exists)                                  // one file of two is not "nothing"
	step.Status, step.Empty = "settled", !some && !w.produced(step) && step.Clashes == 0 // what broke a finished step was made
	if !step.Final {
		w.firstStays(step)
	}
	w.partPassing(step) // in the version that stays
	w.log("settled", "step", step.ID, "why", why, "empty", step.Empty)
	w.saveEnd(step)
}

// saveEnd saves that the step has ended, and only then deletes its copies: a worker that dies in between would leave a step that goes on
// and has nothing to go back to.
func (w *Worker) saveEnd(step *task.Step) {
	w.start.files = nil
	for _, other := range w.state.Steps {
		other.Saved = 0 // the finished work belongs in every later "as it was"
	}
	w.save()
	os.RemoveAll(w.snapshot(step, ""))
	os.RemoveAll(w.snapshot(step, "-best"))
	os.RemoveAll(w.snapshot(step, "-first"))
}

// firstStays: a step is given up, and no try got as far as what was there before the first one. Then that is its best version. A file of the
// person passed two commands of the check, and the last try, which passed none, was left in its place and called the best.
func (w *Worker) firstStays(step *task.Step) {
	first := w.snapshot(step, "-first")
	if step.Check == "" || exists(w.snapshot(step, "-best")) || !exists(first) || !farther(step.Best, step.Score) {
		return
	}
	was, aside := step.Score, w.setAside(step, "-worse")
	files := w.backTo(first, aside, true)
	w.log("back_to_best", "step", step.ID, "files", firstOf(files, 20), "score", step.Best, "was", was, "kept_in", aside)
	w.check(step)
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

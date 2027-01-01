package worker

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/actions"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// The rule data-afresh. "try.out is what is printed for `bash try.sh`", and try.sh adds two notes and lists them: that is true once. The program
// keeps its notes, as it must, so at the next look at the same check there were four. A right program passed when it was written, failed
// the last look, was "repaired" for 63 turns and ended as FAILED, unless the model made it forget everything at each start.
//
// So when a script of the person is compared with its answer and fails, it is run once more in a copy of the project with the data of the
// beginning: without the files that only programs have made, and with those of the person as they were. A program that crashes over its own data
// stays wrong: it would crash at the second start of the person too.

// leftOver are the files that running programs has made (made) or changed (changed) since the task began.
func (w *Worker) leftOver() (made, changed []string) {
	began := w.space.Began(filepath.Join(w.store.Dir, "original"))
	if began == nil {
		return nil, nil
	}
	for _, path := range w.space.FilesN(300) {
		name := w.space.Rel(path)
		if typed(name) || isProgramName(name) || w.space.IsProtected(name) || slices.Contains(w.state.Ruined, name) ||
			slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool { return slices.Contains(s.Touched, name) }) {
			continue // somebody wrote it
		}
		if !began.File(name) {
			made = append(made, name)
		} else if !began.Is(name, name) && began.Kept(name) != "" {
			changed = append(changed, name)
		}
	}
	return made, changed
}

// leftFolders are the folders that were not there when the task began and hold nothing but what running programs have made, the inner ones first.
//
// Only their files were taken away. "`diary.py init` makes the folder diary and prints `made`, or `there is one already`": with the empty folder still there
// a right program said the second, also on what was called the data of the beginning, and ended as FAILED.
func (w *Worker) leftFolders(made []string) (folders []string) {
	began := w.space.Began(filepath.Join(w.store.Dir, "original"))
	if began == nil {
		return nil
	}
	files := w.space.FilesN(300)
	for _, name := range w.space.Folders() {
		if !began.Folder(name) && !slices.ContainsFunc(files, func(path string) bool {
			file := w.space.Rel(path)
			return strings.HasPrefix(file, name+"/") && !slices.Contains(made, file)
		}) {
			folders = append(folders, name)
		}
	}
	slices.SortFunc(folders, func(a, b string) int { return len(b) - len(a) })
	return folders
}

var scriptIn = regexp.MustCompile(`\b(?:bash|sh) (?:'[^']+\.sh'|[` + letter + `./-]+\.sh)`)

// startsOne is a program that a check starts, with what runs it or by its own name.
var startsOne = regexp.MustCompile(`(?:\b(?:python[\d.]*|bash|sh|zsh|node|ruby|perl|php)\s+(?:-[a-zA-Z]+\s+)*|(?:^|[\s;&|({!])(?:\./))["']?([` + letter + `./-]+)`)

// keepsBetween: the check may be right only once, because the program keeps something. It starts a script, or (the rule kept-between) it is one
// of the person and starts the same program at least twice: `python3 todo.py add milk && python3 todo.py count | grep -qx 1`. A right program
// passed that once, and ended as FAILED with nine times milk in its list. One that is started once has nothing to keep, unless the task says so
// (the rule kept-as-told): when it says something else at the second start, that is a mistake, and it is not forgiven.
func keepsBetween(step *task.Step) bool {
	if scriptIn.MatchString(step.Check) {
		return true
	}
	if step.CheckFrom != "user" || ruleOff("kept-between") {
		return false
	}
	starts := map[string]int{}
	for _, m := range startsOne.FindAllStringSubmatch(step.Check, -1) {
		name := filepath.Clean(m[1])
		if starts[name]++; starts[name] > 1 && (isProgramName(name) || strings.Contains(m[0], "./")) {
			return true
		}
	}
	return false
}

// The rule kept-as-told. "It keeps the list in todo.json. added.out is what is printed for `python3 todo.py add milk`" is true once too: at the next look
// it was "added 2: milk", and the right program ended as FAILED. One start has something to keep when the task says so: that a file which
// the program has left is where it keeps something, or that the answer is for the first time. A file that the check names is output, not memory.
var (
	keptThere = regexp.MustCompile(`(?i)\b(?:keep(?:s|ing)?|kept|stor(?:e|es|ed|ing)|remember(?:s|ed)?)\b`)
	firstTime = regexp.MustCompile(`(?i)\bfirst (?:time|start|run)\b`)
)

// keptAsTold are the sentences of the task that say that a program keeps something, or that an answer is for its first start.
func (w *Worker) keptAsTold(step *task.Step) []string {
	if ruleOff("kept-as-told") {
		return nil
	}
	return keepIf(split(sentenceEnd, w.state.Goal+"\n"+step.Text), func(s string) bool { return keptThere.MatchString(s) || firstTime.MatchString(s) })
}

// rightOnce: the check of this step may be right only on the data of the beginning. left is what running programs have made or changed.
func (w *Worker) rightOnce(step *task.Step, left []string) bool {
	names := func(text, name string) bool {
		return slices.ContainsFunc(checkWord.FindAll(text), func(word string) bool { return strings.TrimRight(word, "./") == name })
	}
	return keepsBetween(step) || slices.ContainsFunc(w.keptAsTold(step), func(said string) bool {
		return keptThere.MatchString(said) && slices.ContainsFunc(left, func(name string) bool { return names(said, name) && !names(step.Check, name) }) ||
			firstTime.MatchString(said) && slices.ContainsFunc(answersIn(step.Check), func(name string) bool { return names(said, name) })
	})
}

// spoiled notes which files of the person a command of the model has changed (before: those that were changed already). They are not the data that a
// program keeps: with the files of the beginning the check of a finished step would pass, although its work is destroyed in the project.
// A command that starts a program of the project may change its data.
func (w *Worker) spoiled(c *call, before []string) {
	for _, name := range w.changedNow(c) {
		if !slices.Contains(before, name) && !slices.Contains(w.state.Ruined, name) {
			w.state.Ruined = append(w.state.Ruined, name)
		}
	}
}

func (w *Worker) changedNow(c *call) []string {
	if c.Tool != "run" && !actions.Writes(c.Tool) || ruleOff("data-afresh") || w.store == nil ||
		!slices.ContainsFunc(w.state.Steps, func(s *task.Step) bool { return keepsBetween(s) || len(w.keptAsTold(s)) > 0 }) ||
		c.Tool == "run" && slices.ContainsFunc(w.programs(), func(name string) bool { return strings.Contains(c.Get("command"), name) }) {
		return nil
	}
	_, changed := w.leftOver()
	return changed
}

// afresh runs the check of a step that failed, and said this, on the data of the beginning. tried is false when there is no reason to.
func (w *Worker) afresh(step *task.Step, said string, limit float64) (code int, output string, tried bool) {
	for _, form := range []string{w.exactly(step), w.refusalsToo(step)} {
		if form == "" {
			continue
		}
		if code, _ := w.space.Prove(form, limit, false); code == 0 {
			return 0, "", true
		}
	}
	if ruleOff("data-afresh") || w.store == nil || crashIn(said) != "" ||
		step.CheckFrom != "user" && len(comparedIn(step)) == 0 {
		return 0, "", false
	}
	made, changed := w.leftOver()
	folders := w.leftFolders(made)
	w.noFolders = false
	if !w.rightOnce(step, slices.Concat(made, folders, changed)) {
		return 0, "", false
	}
	before, whole := w.checksBefore(step)
	once := !keepsBetween(step) // one start: on data that lacks what the steps before have put there, a wrong answer can look right
	if once && !whole {
		return 0, "", false
	}
	folder := filepath.Join(w.store.Dir, "afresh")
	defer os.RemoveAll(folder)
	look := func(without []string, inOrder, tell bool) (int, string, bool) {
		twin := w.asItBegan(folder, without, changed)
		if twin == nil {
			return 0, "", false
		}
		if inOrder {
			for _, check := range before {
				twin.Prove(check, limit, false)
			}
		}
		code, said := twin.Prove(w.asRun(step), limit, tell)
		return code, said, true
	}
	// First with the folders, because the model may have made one by hand that the program needs.
	for _, without := range [][]string{made, slices.Concat(made, folders)} {
		if len(without)+len(changed) == 0 || tried && (code == 0 || len(folders) == 0) {
			continue
		}
		now, said, done := look(without, once, true)
		if !done {
			break
		}
		if now != 0 && !once && len(before) > 0 {
			if again, _, done := look(without, true, false); done && again == 0 {
				now, said = 0, ""
			}
		}
		code, output, tried = now, said, true
		w.noFolders = len(without) > len(made)
		w.log("data_afresh", "step", step.ID, "without", firstOf(without, 20), "as_before", firstOf(changed, 20), "passes", code == 0)
	}
	return code, output, tried
}

// checksBefore is the rule checks-in-order. The person gave a list: `todo.py add milk` proves the first step, and `todo.py count | grep -qx 1` the second. Who
// types them one after the other sees that each is right. But the first had run five times, count printed 5, and the right program ended as FAILED. So
// the checks of the steps before this one put into the fresh data what they put there, once each. whole is false when one of them takes too long.
func (w *Worker) checksBefore(step *task.Step) (checks []string, whole bool) {
	if ruleOff("checks-in-order") || step.CheckFrom != "user" {
		return nil, true
	}
	whole = true
	for _, s := range w.state.Steps {
		if s == step {
			break
		}
		if s.CheckFrom != "user" || s.Check == "" {
			continue
		}
		if s.Cost >= 3 {
			whole = false
			continue
		}
		checks = append(checks, w.asRun(s))
	}
	return checks, whole
}

// asItBegan is a copy of the project with the data of the beginning: without what programs have made, and with what they changed as it was.
func (w *Worker) asItBegan(folder string, made, changed []string) *workspace.Space {
	twin, err := w.space.Twin(folder)
	if err != nil {
		return nil
	}
	began := w.space.Began(filepath.Join(w.store.Dir, "original"))
	for _, name := range made {
		os.Remove(under(twin.Root, name))
	}
	for _, name := range changed {
		text, err := os.ReadFile(began.Kept(name))
		if err != nil || os.WriteFile(under(twin.Root, name), text, 0o666) != nil {
			return nil
		}
	}
	return twin
}

// passesNow runs the check of a step and changes nothing in it.
func (w *Worker) passesNow(step *task.Step) bool {
	code, said := w.space.Prove(w.asRun(step), w.cfg.CheckTimeout, false)
	if code != 0 {
		if now, _, tried := w.afresh(step, said, w.cfg.CheckTimeout); tried {
			code = now
		}
	}
	return code == 0
}

// withoutKept takes what the example has left out of the copy in which a case runs: a list with one note in it is not the case when there are two of the
// example before it, and a right program would be repaired for that. Only when the example itself is right without it: it may need an index that a
// program before it has made.
func (w *Worker) withoutKept() (commands string) {
	if w.store == nil || ruleOff("data-afresh") {
		return ""
	}
	if w.needless == nil {
		w.needless = new(bool)
		if step, _ := w.provenRun(); step != nil {
			code, _, tried := w.afresh(step, "", min(caseSeconds, w.cfg.CheckTimeout))
			*w.needless, w.needlessToo = tried && code == 0, w.noFolders
		}
	}
	if !*w.needless {
		return ""
	}
	made, changed := w.leftOver()
	for _, name := range firstOf(made, 20) {
		commands += `rm -f -- "$folder"/` + py.Quote(name) + "; "
	}
	if w.needlessToo {
		for _, name := range firstOf(w.leftFolders(made), 20) {
			commands += `rmdir -- "$folder"/` + py.Quote(name) + " 2> /dev/null; "
		}
	}
	for _, name := range firstOf(changed, 20) {
		commands += "cp -- " + py.Quote(".untildone/original/files/"+name) + ` "$folder"/` + py.Quote(name) + " 2> /dev/null; "
	}
	return commands
}

// exactly is the comparison without forgiving anything in the answer, when lines of the answer end with spaces, else "". What a person cannot see
// in the file does not count (sameAs), but it is not wrong either: a table with a padded last column, printed as it is in the file to the last
// byte, failed for "1 space too much at the end of the line".
func (w *Worker) exactly(step *task.Step) string {
	if ruleOff("exact-ends") || !slices.ContainsFunc(answersIn(step.Check), func(name string) bool {
		text, err := os.ReadFile(under(w.space.Root, name))
		return err == nil && spaceAtEnd.Match(text)
	}) {
		return ""
	}
	return strings.ReplaceAll(step.Check, `echo; } | sed -e 's/[[:space:]]*$//' -e '/^$/d'`, `echo; } | sed -e '/^[[:space:]]*$/d'`)
}

var spaceAtEnd = regexp.MustCompile(`(?m)[^\s][ \t\r]+$`)

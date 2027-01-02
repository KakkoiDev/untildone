package worker

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule unrun-cases. For a message that no check has seen (unrun-lines), the model writes commands that bring the program there. It has a
// line to aim at, and Python says whether it was run: a case that misses it is no case. Then it is judged as in unseen-program: twice, by who
// sees the task and what was printed, but not the program.
//
// Commands are lists of words. As lines of a shell a 40B model wrote `add-book Dune Frank Herbert 1`: the book was never added, the line not
// reached, and what came after it judged wrongly. And it must copy the words of the task that ask for the message. A program may say more
// than the task speaks of, such as how to use it, and nobody can say that this is wrong.

const (
	mostPlaces   = 4
	placeSeconds = 480.0 // for all of them
)

// tryPlaces gives the checks of the cases in which such a message is not what the task says, and each case in words.
func (w *Worker) tryPlaces(about, blind string, until time.Time) (checks, told []string) {
	if ruleOff("unrun-cases") {
		return nil, nil
	}
	if own := time.Now().Add(time.Duration(placeSeconds * float64(time.Second))); own.Before(until) {
		until = own
	}
	for _, place := range firstOf(w.state.Unrun, mostPlaces) {
		if len(checks) >= mostCases || time.Now().After(until) || w.cfg.Over(0) {
			break
		}
		if check, tale := w.tryPlace(about, blind, place, w.freeCase()); check != "" {
			checks, told = append(checks, check), append(told, tale)
		}
	}
	return checks, told
}

func (w *Worker) tryPlace(about, blind string, place task.Place, number int) (check, tale string) {
	script, answer := fmt.Sprintf("rule-%d.sh", number), fmt.Sprintf("rule-%d.out", number)
	source, _ := readStrict(under(w.space.Root, place.File))
	at, _ := strconv.Atoi(place.Line)
	rows := strings.Split(source, "\n")
	if w.exists(script) || w.exists(answer) || at < 1 || at > len(rows) {
		return "", ""
	}
	near := ""
	for n := max(1, at-6); n <= min(len(rows), at+1); n++ {
		mark := "   "
		if n == at {
			mark = ">> "
		}
		near += mark + rows[n-1] + "\n"
	}
	title := fmt.Sprintf("%s line %s: %s", place.File, place.Line, place.Text)
	kept := false
	defer func() {
		if !kept {
			os.Remove(under(w.space.Root, script))
			os.Remove(under(w.space.Root, answer))
		}
	}()
	put := func(steps []string, must string) {
		write(under(w.space.Root, script), w.caseHead(title, answer)+strings.Join(steps, "\n")+"\ntrue\n")
		write(under(w.space.Root, answer), must+"\n")
	}
	limit := min(caseSeconds, w.cfg.CheckTimeout)
	note := func(words, why string, steps []string, must, got string, stands bool) {
		w.log("rule_tried", "rule", py.Head(title, 120), "case", words, "commands", strings.Join(steps, "\n"), "must", must, "got", py.Head(got, 1500), "stands", stands, "why", why)
	}

	shape := object(py.NewObject("words", text(0, 300), "files", caseFiles, "commands", caseCommands))
	prompt := about + fmt.Sprintf("No check has ever run the line of %s marked with >>:\n%s\nThink of a use of the finished program in which that line is run. It is run only when the "+
		"conditions above it hold: see which value makes them so. The values of the example do not, so another name, number or file may be needed.\n\n"+
		"`words` are the words of the TASK that say what must come out in that case, copied exactly, and empty when the TASK does not speak of it. `commands` run one after the other in a "+
		"copy of the project folder with the program in it, first what has to be there before, and the last one is the one that runs that line. Each is the list of its words, such as "+
		`["python3", "%s", ...]; a value with spaces in it is one word, and nothing of a shell works in it. `+"`files` are new files that they need, mostly none. The program stays as it is.",
		place.File, near, place.File)
	var steps []string
	words, missed := "", ""
	reached := false
	for try := 0; try < 2 && !reached && !w.cfg.Over(0); try++ {
		for found := range w.forms(request{quiet: try == 0}, prompt+missed, shape, 1) {
			words = strings.Trim(found.String("words"), " .`\"'")
			if len(flat(words)) < 8 || !strings.Contains(bareWords(w.state.Goal), bareWords(words)) && !filledIn(w.state.Goal, words) {
				words = ""
				continue
			}
			if steps = w.caseSteps(found, []string{"python3", place.File}); len(steps) == 0 {
				continue
			}
			put(steps, "")
			_, ran := w.space.Lines("bash "+script, limit)
			for _, row := range strings.Split(ran, "\n") {
				reached = reached || strings.HasSuffix(row, "/"+place.File+"\t"+place.Line)
			}
			missed = "\n\nYou wrote these commands before, and that line was not run:\n" + strings.Join(steps, "\n")
		}
	}
	switch {
	case words == "":
		note("", "the task does not speak of it", nil, "", "", false)
		return "", ""
	case !reached:
		note(words, "cannot be tried", steps, "", "", false)
		return "", ""
	}
	each, same := eachPrints(len(steps), func(n int) (string, bool) {
		if w.cfg.Over(0) {
			return "", false
		}
		put(steps[:n], "")
		done, some := w.runCase(script, limit)
		return some, done == 0
	})
	if !same {
		note(words, "cannot be tried", steps, "", "", false)
		return "", ""
	}
	last := len(steps)
	own := withoutEmpty(each[last-1])
	commands := ""
	for i, command := range steps {
		commands += fmt.Sprintf("%d. %s\n", i+1, command)
	}
	question := blind + fmt.Sprintf("These commands are run one after the other in a copy of the project folder:\n%s\nWhat must command %d, `%s`, print by the TASK? One program printed this for it, "+
		"and it may be right or wrong:\n%s\n\nFirst say in `because` what the commands before it have done to what this one works with, and which rule of the TASK decides it. `prints` are the "+
		"lines that command %d must print, exactly, and an empty list for nothing.", commands, last, steps[last-1], clip(own, mostPrinted), last)
	many, longest := answerRoom(own)
	var said []string
	for found := range w.judged(request{}, question, object(py.NewObject("because", text(5, 400), "prints", lines(0, longest, 0, many))), 2) {
		answer := stringsOf(found.Get("prints"))
		if !wholeAnswer(answer, many, longest, own) {
			break
		}
		if said = append(said, withoutEmpty(strings.Join(answer, "\n"))); said[0] == own {
			break // one answer for the program is enough
		}
	}
	if len(said) != 2 || said[0] != said[1] || py.Strip(said[0]) == "" || said[0] == own {
		note(words, "holds", steps, strings.Join(slices.Compact(said), "\n--- or\n"), own, false)
		return "", ""
	}
	right := append(slices.Clone(each[:last-1]), said[0])
	must := strings.Join(keepIf(right, func(s string) bool { return s != "" }), "\n")
	put(steps, must)
	kept = true
	note(words, "", steps, must, own, true)
	w.firstPrinted(script, strings.TrimRight(strings.Join(keepIf(slices.Clone(each), func(s string) bool { return s != "" }), "\n"), "\n"))
	return sameAsCase(script, answer), fmt.Sprintf("%s (%s): `%s` prints `%s`, and must print `%s`", py.Head(words, 200), script, py.Head(steps[last-1], 160), py.Head(own, 160), py.Head(said[0], 160))
}

// The rule plain-cases: with a shell at hand a 40B model began its cases with `cp -r project copy; cd copy`, which is not there, or forgot the
// quotes around a value, and a case that had the right idea said nothing. So it gives files, and commands as lists of words.
var (
	caseFiles    = py.NewObject("type", "array", "maxItems", 6, "items", object(py.NewObject("name", text(1, 60), "content", text(0, 800))))
	caseCommands = py.NewObject("type", "array", "minItems", 1, "maxItems", 10, "items", py.NewObject("type", "array", "minItems", 1, "maxItems", 12, "items", text(1, 300)))
)

var (
	signs     = []string{">", ">>", "<", "|"}
	signAtEnd = regexp.MustCompile(`['"]\s*(?:>>?|<|\|)$`)
	fileLike  = regexp.MustCompile(`^[\pL_./][\pL\pN_./ -]*\.[\pL\pN]+$`)
)

// isSign says that a word is a sign of the shell and no value. Told that nothing of a shell works, a 40B model still wrote
// ["printf", "%s", "a = 1", ">", "edits.txt"]: between quotes the sign was printed, the file stayed empty, and a right program was called
// wrong. A program that compares may be given "<" as a value: for it the sign counts only in front of the name of a file.
func isSign(words []string, n int, start []string) bool {
	if n == 0 || n == len(words)-1 || !slices.Contains(signs, words[n]) {
		return false
	}
	return len(start) > 0 && words[0] != start[0] || words[n] != "|" && fileLike.MatchString(words[n+1])
}

// garbled says that a command of a case was meant for a shell and was taken apart in the wrong place: ["printf", "'%s'", "'travel: hotel\n' >",
// "skills.txt"] prints the sign and the quotes, and the file is never written. A right program was worked on for 8 minutes for it (the rule
// garbled-case). What is given to the program itself can be any text.
func garbled(words, start []string) bool {
	if len(words) < 2 || len(start) > 0 && words[0] == start[0] {
		return false
	}
	return slices.ContainsFunc(words[1:len(words)-1], func(word string) bool { return signAtEnd.MatchString(word) })
}

var (
	signAndFile = regexp.MustCompile(`^(>>?|<)([\pL_./][\pL\pN_./-]*\.[\pL\pN]+)$`)
	setsValue   = regexp.MustCompile(`^([A-Z_][A-Z0-9_]*)=(.*)$`)
)

// shellWords takes what belongs to a shell out of the words of a command: a value for the environment in front of the program (before), a sign
// that is glued to the name of a file, and `2>&1` at the end, which every case has anyway. Given to the program as values, they made another case
// than the one that was meant: nothing was found, and a wrong program was a SUCCESS with "each rule tried" (the rule shell-words).
func shellWords(words, start []string) (before string, rest []string) {
	for n := 0; len(start) > 0 && n < len(words); n++ {
		if m := setsValue.FindStringSubmatch(words[n]); m != nil {
			before += m[1] + "=" + py.Quote(m[2]) + " "
			continue
		}
		if words[n] == start[0] {
			words = words[n:]
		} else {
			before = ""
		}
		break
	}
	if len(words) > 0 && setsValue.MatchString(words[0]) {
		before = ""
	}
	if last := len(words) - 1; last > 0 && words[last] == "2>&1" {
		words = words[:last]
	}
	writes := len(words) > 0 && (words[0] == "printf" || words[0] == "echo")
	for n, word := range words {
		if last := len(word) - 1; writes && last > 0 && word[0] == '\'' && strings.IndexByte(word[1:], '\'') == last-1 {
			word = word[1:last] // quotes of a shell around a word that is one already: they went into the file, and a right program failed on it
		}
		if m := signAndFile.FindStringSubmatch(word); m != nil && n > 0 {
			rest = append(rest, m[1], m[2])
		} else {
			rest = append(rest, word)
		}
	}
	return before, rest
}

// signsJoined, the rule sign-joined: a command that begins with a sign of the shell belongs to the one before it. A 40B model gave one line as
// ["printf", "%s", TEXT] and [">", "rules.txt"]. Taken for the values of a start of the program, that became `python3 proxy.py > rules.txt`:
// it emptied the input, and a right program was UNPROVEN.
func signsJoined(commands []any, start []string) (joined []any) {
	if ruleOff("sign-joined") {
		return commands
	}
	for _, one := range commands {
		words, list := one.([]any)
		if list && len(words) > 0 && len(joined) > 0 {
			first, _ := words[0].(string)
			before, list := joined[len(joined)-1].([]any)
			ownProgram := list && len(start) > 0 && len(before) > 0 && before[0] == any(start[0])
			if list && len(before) > 0 && (len(words) > 1 && slices.Contains(signs, first) && !(first == "|" && ownProgram) || signAndFile.MatchString(first)) {
				joined[len(joined)-1] = slices.Concat(before, words)
				continue
			}
		}
		joined = append(joined, one)
	}
	return joined
}

// wholeCommand is a whole command that starts the program, given as one word; "" when it is none, or asks a shell for more than to take it apart.
func wholeCommand(words, start []string) string {
	if len(words) != 1 || len(start) == 0 {
		return ""
	}
	line := strings.TrimSuffix(words[0], " 2>&1")
	if !strings.HasPrefix(line, start[0]+" "+start[1]+" ") || strings.ContainsAny(line, ";&|<>`$()\n") || strings.Count(line, "'")%2+strings.Count(line, `"`)%2 > 0 {
		return ""
	}
	return line
}

// caseSteps are the commands of a case as lines of a shell; the files that it needs are written before the first one. nil: it cannot be tried.
func (w *Worker) caseSteps(found *py.Object, start []string) (steps []string) {
	files, _ := found.Get("files").([]any)
	made := ""
	var names, emptied []string
	for _, one := range files {
		if f, ok := one.(*py.Object); ok {
			names = append(names, strings.TrimSuffix(strings.TrimPrefix(f.String("name"), "./"), "/"))
		}
	}
	for _, one := range files {
		f, ok := one.(*py.Object)
		if !ok {
			continue
		}
		name := strings.TrimSuffix(strings.TrimPrefix(f.String("name"), "./"), "/")
		if info, err := os.Stat(under(w.space.Root, name)); err == nil && info.IsDir() && name != "" && name != "." || slices.ContainsFunc(names, func(other string) bool { return strings.HasPrefix(other, name+"/") }) {
			continue // a folder, given as a file beside the files in it
		}
		if isProgramName(name) && w.exists(name) {
			continue // a 40B model gave the program along with a good case; the one in the copy is what is tried
		}
		if !filepath.IsLocal(name) || name == "." || strings.HasPrefix(name, ".untildone") {
			return nil // outside of the copy
		}
		if folder := filepath.Dir(name); folder != "." {
			// Who judges sees only the files of the case. It was wrong about a folder that had files of the example in it already.
			if top := strings.Split(filepath.ToSlash(name), "/")[0]; !slices.Contains(emptied, top) {
				emptied = append(emptied, top)
				if !slices.ContainsFunc(w.programs(), func(p string) bool { return strings.HasPrefix(p, top+"/") }) && w.exists(top) {
					made += "rm -rf " + py.Quote(top) + "; "
				}
			}
			made += "mkdir -p " + py.Quote(folder) + "; "
		}
		content := f.String("content")
		if content != "" && !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		made += fmt.Sprintf("printf '%%s' %s > %s; ", py.Quote(content), py.Quote(name))
	}
	commands, _ := found.Get("commands").([]any)
	commands = signsJoined(commands, start)
	brought := map[string]string{}
	for _, one := range files {
		if f, ok := one.(*py.Object); ok {
			brought[strings.TrimPrefix(f.String("name"), "./")] = f.String("content")
		}
	}
	script, left := "", false
	for _, one := range commands {
		words := stringsOf(one)
		if line, ok := one.(string); ok {
			words = strings.Fields(line)
		}
		if lines := unfolded(words, brought); len(lines) > 0 {
			steps = append(steps, lines...)
			continue
		}
		if text := onlyPrinted(words); text != "" {
			if script == "" && len(start) > 1 && strings.Contains(text, start[0]+" "+start[1]) {
				script = text
			}
			left = true
			continue
		}
		if line, ok := one.(string); ok { // the old way: a line of a shell
			steps = append(steps, line)
			continue
		}
		var quoted []string
		before := ""
		if !ruleOff("shell-words") {
			if line := wholeCommand(words, start); line != "" {
				steps = append(steps, line)
				continue
			}
			before, words = shellWords(words, start)
		}
		words = w.started(words, start)
		if !ruleOff("garbled-case") && garbled(words, start) {
			return nil
		}
		for n, word := range words {
			if isSign(words, n, start) {
				quoted = append(quoted, word)
				continue
			}
			quoted = append(quoted, py.Quote(word))
		}
		if len(quoted) > 0 {
			steps = append(steps, before+strings.Join(quoted, " "))
		}
	}
	if script != "" && !slices.ContainsFunc(steps, func(step string) bool { return strings.Contains(step, start[0]+" "+start[1]) }) {
		steps = append(steps, unfolded([]string{"bash", "case.sh"}, map[string]string{"case.sh": script})...)
	}
	if left && len(steps) == 0 {
		steps = []string{"true"} // it does not start the program, and that is what is said then
	}
	if len(steps) > 0 {
		steps[0] = made + steps[0]
	}
	return steps
}

var startsWith = regexp.MustCompile(`\bpython3 +([` + letter + `./-]+\.py)\b`)

// startOf is how the program is started, from the example: python3 and its file. nil: not known.
func startOf(used string) []string {
	if m := startsWith.FindStringSubmatch(used); m != nil {
		return []string{"python3", m[1]}
	}
	return nil
}

// started puts the start of the program in front of words that begin with none. A 40B model found the mistake of a program twice, and gave
// ["folder", "red", "fox"] as the command: only what comes after `python3 ask.py`.
func (w *Worker) started(words, start []string) []string {
	if len(words) == 0 || len(start) == 0 {
		return words
	}
	first := words[0]
	if strings.HasSuffix(first, ".py") && w.exists(first) {
		return append([]string{start[0]}, words...)
	}
	if _, err := exec.LookPath(first); err == nil && !strings.Contains(first, "/") || strings.HasPrefix(first, "./") && w.exists(first) {
		return words
	}
	return append(slices.Clone(start), words...)
}

// filledIn is the rule filled-in: the task says "only `cannot read line N` is printed", and the model copied that as "cannot read line 2", as its case has
// it. Letter by letter that is not in the task, so a message that the task does speak of was not tried: a wrong one stayed in a SUCCESS. A word
// in capitals within backticks stands for what the case has in its place. The rest has to be as it is, and two words of it at least.
func filledIn(goal, words string) bool {
	if ruleOff("filled-in") {
		return false
	}
	type part struct {
		text  string
		stand bool // for something else
	}
	parts := func(text string, inside bool) (out []part) {
		for _, word := range strings.Fields(text) {
			bare := strings.Trim(word, ".,;:!?()*\"'`")
			if bare != "" {
				out = append(out, part{strings.ToLower(bare), inside && placeholder.MatchString(bare)})
			}
		}
		return out
	}
	var task []part
	for n, text := range strings.Split(goal, "`") {
		task = append(task, parts(text, n%2 == 1)...)
	}
	said := parts(words, false)
	type place struct {
		at, from, same, letters int
		filled                  bool
	}
	failed := map[place]bool{} // without it a task with many words in capitals, such as a line of SQL, takes hours
	var fits func(at, from, same, letters int, filled bool) bool
	fits = func(at, from, same, letters int, filled bool) bool {
		here := place{at, from, min(same, 2), min(letters, 8), filled}
		if failed[here] {
			return false
		}
		if from == len(said) {
			return filled && same >= 2 && letters >= 8
		}
		if at == len(task) {
			return false
		}
		if task[at].text == said[from].text && fits(at+1, from+1, same+1, letters+len(said[from].text), filled) {
			return true
		}
		for n := 1; task[at].stand && n <= mostFilled && from+n <= len(said); n++ { // "error on line N: MESSAGE"
			if fits(at+1, from+n, same, letters, true) {
				return true
			}
		}
		failed[here] = true
		return false
	}
	for at := range task {
		if fits(at, 0, 0, 0, false) {
			return true
		}
	}
	return false
}

const mostFilled = 6 // so many words stand in the place of one

func bareWords(s string) string {
	return strings.ToLower(flat(strings.NewReplacer("`", "", "\"", "", "*", "").Replace(s)))
}

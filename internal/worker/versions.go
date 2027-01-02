package worker

import (
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/KakkoiDev/untildone/internal/actions"
	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// otherVersions: the file just written fails its check. Draw other versions of the same file and let the check choose.
//
// In a conversation a small model copies its own last file. Asked afresh, knowing only the files and the failure, it gives real
// alternatives: say what is wrong, then write the file, at different temperatures.
func (a *attempt) otherVersions(step *task.Step, system, start string, action *actions.Action, seenChecks map[string]bool) (string, bool) {
	w := a.Worker
	name, base := action.Get("path"), action.Get("content") // base: the version the next ones are drawn from
	if len(w.partFiles(step)) > 0 {
		return base, false // the mistake may be in any of the parts, and the check does not say in which: the model looks for it
	}
	// The same holds for the steps of a person (the rule no-blind-draws). In the saved projects of several files 109 versions were drawn in 34
	// rounds of about a minute, and not one passed: what one file lacks was often in the other.
	// And for a model that thinks: in 1,114 runs of a 40B model 30 of 2,802 versions passed, and they took 213 minutes. In one of them it named the wrong line
	// of reading.py four times in ten minutes, while other versions of sums.py and hours.py were drawn. It repairs what it has named, if it is let.
	if !ruleOff("no-blind-draws") && (w.cfg.Think != 0 || slices.Contains(w.together(step), filepath.Clean(name))) {
		return base, false
	}
	focus := w.named(step)
	if len(step.Creates) > 0 && len(focus) > 0 && !slices.Contains(focus, name) && name != step.Aim.File {
		return base, false // finished work, or an input: other versions of it do not help this step
	}
	if w.cannotMatter(step, name) || w.idle(step, name) && len(w.usedThere(step, []string{name}, w.spoken(step.Text))) > 0 {
		// One draw for the round that is left out. A turn asks the model twice, a round 3 to 15 times: so the step still ends after
		// fewer requests than with the round, and most of its tries are turns, in which the model can do something else.
		step.Draws++
		w.log("beside_the_check", "step", step.ID, "path", name, "missing", w.notThereYet(step))
		return base, false
	}
	path, err := w.space.Resolve(name)
	must(err)
	kept := "" // the version to go on from, if there is a better one
	tried, doubles := map[string]bool{base: true}, 0
	best, failure, aim := step.Score, step.LastCheck, step.Aim
	// Small changes are cheap, and a 0.8B model can write the line that is missing but not the whole page again with it. For a
	// 1.7B and an 8B model one whole version in six passed the check, one changed line in thirty: so they take turns, a whole
	// version first.
	small := 12
	if len(py.Splitlines(base)) < 2 {
		small = 0
	} else if step.Aim.File != "" {
		small = 4
	} else if w.notYet(step, name) {
		small = 0 // no line of it is wrong: something is missing
	}
	order := drawOrder(small, w.cfg.Versions)
	if small > 0 && len(order) > 2 && order[0] >= 0 && strings.HasSuffix(name, ".py") && failedAt(failure, name) > 0 && !actions.Compiles(base) {
		order[0], order[1], order[2] = order[1], order[2], order[0] // it cannot run and the line is known: that line first, then the page again
	}
	for _, n := range order {
		text, seconds, good := w.version(step, system, start, name, n)
		if tried[text] && n >= 0 {
			if doubles++; doubles == 2 {
				break // it has no other idea; more draws would only cost time
			}
		}
		if !good || tried[text] {
			continue
		}
		if strings.HasSuffix(name, ".py") && !actions.Compiles(text) && actions.Compiles(base) {
			tried[text] = true
			continue // a file that ran is not given up for one that cannot: such a version failed "in a new way" and was kept
		}
		tried[text] = true
		if n < 0 {
			step.Draws += 0.25
		} else {
			step.Draws++
		}
		write(path, text)
		passed := w.check(step)
		if n >= 0 && !passed {
			passed = a.readable(step, name, path)
			if now, err := py.ReadText(path); err == nil && now != text {
				text = now
				tried[text] = true
			}
		}
		if n >= 0 && !passed {
			text, passed = w.withoutCopy(step, path, text, tried)
		}
		if !passed {
			w.failure(step)
			passed = w.passedSecond()
		}
		var number any = n + 1
		if n < 0 {
			number = "line"
		}
		w.log("version", "step", step.ID, "n", number, "path", name, "check", passed, "s", py.Round(seconds, 1))
		if passed {
			return text, true
		}
		// A version that breaks finished work is no step forward. An 8B model's program had to end with exit code 1 for a file
		// that is missing; with sys.exit(0) there the check of the next step ran one command further, the version was kept as
		// the better one, and from then on every draw started from a file that failed the step before.
		if farther(step.Score, best) && len(w.brokenBy(step)) == 0 {
			kept, base, best, failure, aim = text, text, step.Score, step.LastCheck, step.Aim
			continue
		}
		if kept == "" && slices.Equal(step.Score, best) && !seenChecks[w.failure(step)] && len(w.brokenBy(step)) == 0 {
			kept = text // fails in a way not seen before
		}
		write(path, base) // every draw answers the same question
		step.LastCheck, step.Aim = failure, aim
	}
	if kept != "" {
		base = kept
	}
	write(path, base)
	w.check(step)
	return base, false
}

// closed is another version of a file with what a line left open closed (actions.Closed).
func (w *Worker) closed(step *task.Step, name, text string) string {
	if ruleOff("closed") {
		return text
	}
	fixed, lines := actions.Closed(name, text)
	if lines != nil {
		w.log("closed", "step", step.ID, "path", name, "lines", lines)
	}
	return fixed
}

// drawOrder: whole versions are 0 and up (the odd ones start from an empty page), changed lines are below 0. A whole one, four
// lines, a whole one, and so on.
func drawOrder(small, whole int) []int {
	var order []int
	wholes := make([]int, whole)
	for n := range wholes {
		wholes[n] = n
	}
	if whole > 1 {
		wholes[0], wholes[1] = 1, 0
	}
	line := -small
	for len(wholes) > 0 || line < 0 {
		if len(wholes) > 0 {
			order, wholes = append(order, wholes[0]), wholes[1:]
		}
		for range 4 {
			if line < 0 {
				order = append(order, line)
				line++
			}
		}
	}
	return order
}

// sameLines: equal but for the space around each.
func sameLines(a, b []string) bool {
	return slices.EqualFunc(a, b, func(x, y string) bool { return py.Strip(x) == py.Strip(y) })
}

// passedOut is an exit whose code comes from elsewhere: `sys.exit(main())`.
var passedOut = regexp.MustCompile(`\bexit\(\s*[A-Za-z_][\w.]*\(`)

// leftAt is the line with the condition under which the program ended itself, as the probe noted it; 0 when it did not, or when the
// reason is not beside the exit: `sys.exit(main())` at the end of the file, and the `sys.exit(1)` of a `fail(message)` that others call. A
// 40B model was told that its program ended because of the line `if __name__ == '__main__':` and asked what must stand in its place.
func leftAt(output, name string, lines []string) int {
	found := regexp.MustCompile(`The program ended itself: (?:\S*/)?` + py.Literal(filepath.Base(name)) + ` line (\d+),`).FindStringSubmatch(output)
	if found == nil || strings.Contains(output, wentOn) {
		return 0
	}
	at, _ := strconv.Atoi(found[1])
	if at < 1 || at > len(lines) {
		return 0
	}
	depth := func(line string) int { return len(line) - len(py.Lstrip(line)) }
	for n := at - 1; n >= 1; n-- {
		if line := lines[n-1]; py.Strip(line) != "" && depth(line) < depth(lines[at-1]) {
			word := py.Strip(line)
			if strings.HasPrefix(word, "if __name__") {
				break
			}
			if strings.HasPrefix(word, "if ") || strings.HasPrefix(word, "elif ") {
				return n
			}
			if strings.HasPrefix(word, "def ") || strings.HasPrefix(word, "async def ") {
				return 0
			}
			break
		}
	}
	if passedOut.MatchString(lines[at-1]) {
		return 0
	}
	return at
}

// failedAt is the last line of the file that the output of the check names, as a traceback does; 0 when it names none.
func failedAt(output, name string) int {
	at := 0
	for _, found := range regexp.MustCompile(`File "(?:[^"]*/)?`+py.Literal(filepath.Base(name))+`", line (\d+)`).FindAllStringSubmatch(output, -1) {
		at, _ = strconv.Atoi(found[1])
	}
	return at
}

// version asks for one, and how long that took: small changes for n < 0, the whole file for the others. False if it is not usable.
func (w *Worker) version(step *task.Step, system, start, name string, n int) (string, float64, bool) {
	seed := w.seed(step.ID, step.Turns, "v", n)
	if n < 0 {
		heat := []float64{0.4, 0.5, 0.9, 0.7}[(n+400)%4]
		change := w.oneLine
		if step.Aim.File != "" {
			change = w.withLine
		}
		text, seconds := change(step, name, n%2 != 0, heat, seed)
		return w.closed(step, name, actions.Unescaped(name, text)), seconds, py.Strip(text) != ""
	}
	heat := []float64{0.4, 0.8, 0.6, 1.0}[n%4]
	var reply llm.Reply
	if n%2 == 1 { // two ways to ask, because each model does better with a different one
		// This one starts from an empty page when the file is the step's own: a model that is shown its wrong file repairs it for
		// ever, with the same wrong idea in every version; the first draft of another run had only one line missing.
		if slices.Contains(step.Creates, name) {
			w.unseen = name
		}
		reply = w.written(step, name, start, "", heat, seed)
		w.unseen = ""
	} else {
		asked := w.stillToAdd(step, name) + contentOf(actions.New("write_file", "", "path", name)) + lacks(step, name) + oneBlock
		if also := w.also(step, name); also != "" {
			asked = also + "\n\n" + asked
		}
		if theory := w.diagnose(step, heat, seed); theory != "" && (theory != noAnswer || ruleOff("answer-came")) {
			reply = w.content(w.conversation(system, w.brief(step, "")), []string{theory, asked}, start, heat, seed)
		} else { // the facts of the check are in the brief; the question follows them at once
			brief := w.brief(step, "")
			withQuestion := func(ledger []string, budget int) string { return brief(ledger, budget-len(asked)-2) + "\n\n" + asked }
			reply = w.content(w.conversation(system, withQuestion), nil, start, heat, seed)
		}
	}
	why := cutBy(reply)
	text, partial := actions.Body(reply.Text, why != "", start)
	if text = actions.Unescaped(name, text); !partial {
		text = w.closed(step, name, text)
	}
	if short := w.shorter(text); short != "" && ranOn(why) {
		return short, reply.Seconds, true
	}
	return text, reply.Seconds, !partial && py.Strip(text) != "" && why != "repetition" && why != "echo"
}

// withoutCopy tries a failing version without the part that was copied: the check decides whether that belongs there.
func (w *Worker) withoutCopy(step *task.Step, path, text string, tried map[string]bool) (string, bool) {
	short := w.shorter(text)
	if short == "" || tried[short] {
		return text, false
	}
	tried[short] = true
	score := step.Score
	write(path, short)
	passed := w.check(step)
	if passed || !farther(score, step.Score) {
		return short, passed
	}
	write(path, text)
	w.check(step)
	return text, false
}

// withLine gives the file as it is plus what the check misses in it: the model gives the line, then the place. "" if it cannot.
func (w *Worker) withLine(step *task.Step, name string, _ bool, heat float64, seed int64) (string, float64) {
	path, err := w.space.Resolve(name)
	must(err)
	lines, missing := linesOf(path), step.Aim.Text
	if step.Aim.File != name || len(lines) == 0 || len(lines) > 150 {
		return "", 0
	}
	start := actions.Opening(name)
	about := name + ":\n" + start + strings.Join(lines, "\n") + "\n```\n\nTo do: " + clipHead(step.Text, 600) + "\n\n"
	reply := w.small(about+fmt.Sprintf("One line is missing in %s: a line that contains %s. Write that one line and nothing else.", name, missing), start, heat, seed, nil)
	body, _ := actions.Body(reply.Text, false, start)
	added := keepIf(py.Splitlines(body), func(line string) bool { return py.Strip(line) != "" && !slices.Contains(lines, line) })
	if len(added) == 0 || len(added) > 3 || !strings.Contains(py.Lower(strings.Join(added, "\n")), py.Lower(missing)) {
		return "", 0
	}
	shape := object(py.NewObject("after", py.NewObject("type", "integer", "minimum", 0, "maximum", len(lines))))
	place := w.small(name+" with line numbers:\n"+numbered(lines)+"\n\nThis will be added:\n"+strings.Join(added, "\n")+
		"\n\nAfter which line number does it belong? Reply with {\"after\": number}.", "", 0.2, seed, shape)
	at := len(lines)
	if number, is := integer(actions.FirstObject(place.Text).Get("after")); is {
		at = min(max(number, 0), len(lines))
	}
	text := strings.Join(slices.Concat(lines[:at], added, lines[at:]), "\n") + "\n"
	if strings.HasSuffix(name, ".py") && !actions.Compiles(text) {
		return "", 0
	}
	return text, reply.Seconds + place.Seconds
}

func integer(value any) (int, bool) {
	switch n := value.(type) {
	case int64:
		return int(n), true
	case bool: // as in Python, where true is 1
		if n {
			return 1, true
		}
		return 0, true
	}
	return 0, false
}

// oneLine gives the file with one line changed, "" if it cannot. Two seconds instead of twelve, and nothing else can get lost on
// the way.
//
// Every second time the model says which line is wrong; it is often mistaken, so in between each line gets its turn.
func (w *Worker) oneLine(step *task.Step, name string, inTurn bool, heat float64, seed int64) (string, float64) {
	path, err := w.space.Resolve(name)
	must(err)
	lines := linesOf(path)
	var full []int
	for n, line := range lines {
		if py.Strip(line) != "" {
			full = append(full, n+1)
		}
	}
	named, what := failedAt(step.LastCheck, name), "The error is at"
	if left := leftAt(step.LastCheck, name, lines); named == 0 && left > 0 {
		named, what = left, "The program ended itself with an error because of"
	}
	// A long file is too much to look for a line in. But when the error names the line, the lines around it are enough: an 8B
	// model wrote a test file of 126 lines with one quote missing, and wrote the whole file again five times, each with other errors.
	shown, first := numbered(lines), 0
	if len(lines) > 80 {
		if named < 1 || named > len(lines) {
			return "", 0
		}
		first = max(0, named-31)
		last := min(len(lines), named+15)
		shown = fmt.Sprintf("(lines %d to %d of %d)\n%s", first+1, last, len(lines), numberedFrom(lines[first:last], first+1))
	}
	if len(full) == 0 {
		return "", 0
	}
	about := ""
	used := keepIf(w.space.Protected(), func(rel string) bool { return strings.Contains(step.Check, rel) })
	for _, rel := range firstOf(used, 2) {
		if text, isText := readStrict(under(w.space.Root, rel)); isText {
			about += fmt.Sprintf("--- %s\n%s\n", rel, clip(text, 1500))
		}
	}
	about += fmt.Sprintf("To do: %s\n\nNow this fails: %s\n%s\n\n%s with line numbers:\n%s\n\n", clipHead(step.Text, 600), clip(step.Check, 300),
		clipMostHead(step.LastCheck, 900), name, shown)
	at, spent := 0, 0.0
	if named > 0 && named <= len(lines) && py.Strip(lines[named-1]) != "" && w.aimed[step.LastCheck] < 2 {
		// The error names the line: no need to ask which, and what is missing often has to happen before it.
		if w.aimed == nil {
			w.aimed = map[string]int{}
		}
		w.aimed[step.LastCheck]++
		old := lines[named-1]
		indent, opening := old[:len(old)-len(py.Lstrip(old))], actions.Opening(name)
		reply := w.small(about+fmt.Sprintf("%s line %d:\n%s\n\nWrite what must stand in its place: the line corrected, or up to 8 lines when something "+
			"has to be done before it. Reply with those lines only.", what, named, old), opening+indent, heat, seed, nil)
		answer, _, _ := strings.Cut(strings.Trim(strings.TrimPrefix(reply.Text, opening), "\n"), "```")
		rows := strings.Split(py.Rstrip(answer), "\n")
		for len(rows) > 1 && named-1+len(rows)-1 < len(lines) && sameLines(rows[1:], lines[named:named+len(rows)-1]) {
			rows = rows[:1] // it went on with the lines that follow
		}
		for n := len(rows) - 1; n > 0 && named < len(lines) && py.Strip(rows[n]) == py.Strip(lines[named]); n-- {
			rows = rows[:n] // the line after it, written once more
		}
		if py.Strip(rows[0]) == "" || len(rows) > 8 || len(rows) == 1 && py.Strip(rows[0]) == py.Strip(old) {
			return "", reply.Seconds
		}
		rows[0] = indent + py.Strip(rows[0])
		return strings.Join(slices.Concat(lines[:named-1], rows, lines[named:]), "\n") + "\n", reply.Seconds
	}
	if len(lines) > 80 {
		return "", spent // no line is named any more, and the file is too long to look for one
	}
	if inTurn {
		next := 0
		if step.Line != nil {
			next = *step.Line + 1
		}
		step.Line = &next
		at = full[next%len(full)]
	} else {
		shape := object(py.NewObject("line", py.NewObject("type", "integer", "enum", full)))
		reply := w.small(about+"One line of "+name+" is wrong. Which line number? Reply with {\"line\": number}.", "", heat, seed, shape)
		at, _ = integer(actions.FirstObject(reply.Text).Get("line"))
		if spent = reply.Seconds; !slices.Contains(full, at) {
			return "", 0
		}
	}
	old := lines[at-1]
	indent, opening := old[:len(old)-len(py.Lstrip(old))], actions.Opening(name)
	reply := w.small(about+fmt.Sprintf("Line %d is wrong:\n%s\n\nWrite what line %d must be instead. Reply with that one line only.", at, old, at), opening+indent, heat, seed, nil)
	answer, _, _ := strings.Cut(strings.Trim(strings.TrimPrefix(reply.Text, opening), "\n"), "```")
	rows := strings.Split(py.Rstrip(answer), "\n")
	line, more := py.Strip(rows[0]), 1
	if line == py.Strip(old) && len(rows) > 1 && len(rows) <= 4 { // "def greet(name):" and then the next line, corrected
		line, more = strings.Join(append([]string{line}, rows[1:]...), "\n"), len(rows)
	}
	if line == "" {
		return "", 0
	}
	text := strings.Join(slices.Concat(lines[:at-1], []string{indent + line}, lines[min(len(lines), at-1+more):]), "\n") + "\n"
	return text, spent + reply.Seconds
}

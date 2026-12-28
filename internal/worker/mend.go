package worker

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/KakkoiDev/untildone/internal/actions"
	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/py"
)

// The rule mend-line. When the language of a file refuses to read it, it names one line and says what is wrong with it. That is
// all there is to know: the program did not start, so what it should have printed says nothing yet.
//
// A 4B model that wrote a first program in a language new to it put `Vec::new()` in line 11. The compiler said "a path uses
// dots: `Vec.new`" three times. Each time the model was shown that among 1,300 characters about the examples the program did not
// print, wrote all 45 lines again in 130 to 150 seconds, and line 11 still had `::` in it. Asked for the one line, there is
// nothing else to look at and nothing else to write.
//
// So the harness chooses the action of the turn (edit_lines, that line), as it does for the first file of a step, and the
// model writes the line. A line that comes back as it was, or that is refused again in the same words, is not asked for a
// second time: then the model has its turn as always. Every question is a turn, so the limits of an attempt hold.

const mender = "You repair one line of a file. Reply with that line as it must be, in one ``` code block, and nothing else."

// mostMended: an answer of more lines than this is no repair of a line. mendTries: how often the line is asked for in its turn.
const (
	mostMended = 6
	mendTries  = 3
)

var (
	// "[load] rejected syntax_error: a path uses dots: `Vec.new` (columns.blood) at columns.blood:11:39" (Blood),
	// "./main.go:7:2: syntax error: unexpected }" (Go), "x.c:3:5: error: expected ';' before 'return'" (C).
	notRead = py.Compile(`\brejected \w+:|\bsyntax error\b|: error: expected\b`)
	lineAt  = py.Compile(`(?<![\w./-])((?:[\w.-]+/)*[\w.-]+\.\w+):(\d+)(?::\d+)?(?![\w.])`)
	// Python says where first, then shows the line, then says what: `  File "up.py", line 3` ... `SyntaxError: invalid syntax`.
	pythonSays = py.Compile(`^(?:Syntax|Indentation|Tab)Error: `)
	pythonAt   = py.Compile(`^\s*File "([^"]+)", line (\d+)`)
	hint       = py.Compile(`^\s*(?:hint|help|note):`)
	lineNumber = py.Compile(`^\s*\d+ \| ?`)
)

// refusal is the line that a language could not read, and what it said about it.
type refusal struct {
	file string
	line int
	says string
	ends int // the line where the language stopped, when what it missed is at the end of `line`, above it; 0 else
}

func (p refusal) key() string { return fmt.Sprintf("%s:%d %s", p.file, p.line, p.says) }

// refusedAt finds the first place in what a check printed. nil when no language refused a file there.
func refusedAt(printed string) *refusal {
	printed, _, _ = strings.Cut(printed, "\nThe commands of the check that ran")
	lines := py.Splitlines(printed)
	for n, line := range lines {
		var at *py.Match
		switch {
		case pythonSays.Search(line) != nil:
			for back := n - 1; back >= max(0, n-6) && at == nil; back-- {
				at = pythonAt.Search(lines[back])
			}
		case notRead.Search(line) != nil:
			at = lineAt.Search(line)
		}
		if at == nil {
			continue
		}
		number, err := strconv.Atoi(at.Group(2))
		if err != nil || number < 1 {
			continue
		}
		// The place stands at the end of the line. Cut at 300 characters, "main.blood:9:72" became "main.blood:9:7", and what was to be
		// written at that place was written nowhere.
		says := []string{py.Head(py.Strip(line), 800)}
		for _, more := range lines[n+1 : min(len(lines), n+8)] {
			if hint.Search(more) != nil && len(says) < 3 {
				says = append(says, py.Head(py.Strip(more), 300))
			}
		}
		return &refusal{file: strings.TrimPrefix(at.Group(1), "./"), line: number, says: strings.Join(says, "\n")}
	}
	return nil
}

// toMend is the line to ask for now, nil when the model is asked what to do.
func (a *attempt) toMend(allowed []string) *refusal {
	if ruleOff("mend-line") || a.checked == "" || a.checked != a.now || !slices.Contains(allowed, "write_file") {
		return nil // only what the check said of the files as they are now is true of them
	}
	at := refusedAt(a.step.LastCheck)
	if at != nil && filepath.IsAbs(at.file) { // Python names the file by its whole path
		at.file = a.space.Rel(at.file)
	}
	if at == nil || a.mended[at.key()] || a.unwritable(at.file) || a.notBlood(at.file) {
		return nil
	}
	if may := a.mayWrite(); len(may) > 0 && !slices.Contains(may, at.file) {
		return nil
	}
	lines, good := a.linesOf(at.file)
	if !good || at.line > len(lines) {
		return nil
	}
	if above := unfinished(at, lines); above > 0 && !ruleOff("line-above") {
		at.line, at.ends = above, at.line
	}
	return at
}

// The rule line-above. A language reads on over the end of a line, so what is missing there is only missed at the first word of the
// next: "expected `{`, found `if`" names line 7 when line 6 is `if a is .Some(n)` without its `{`. A 40B model that was asked for
// line 7 gave it back as it was, three times, and then with a brace that made the file worse. So the line above is asked for.
var (
	missed   = py.Compile("syntax.?error: expected .*, found |: error: expected .+ before ") // not a type: "type_mismatch: expected `()`, found `u64`"
	columnAt = py.Compile(`:\d+:(\d+)(?![\w.])`)
)

// unfinished is the last line with code above the one where the language stopped, when it missed something at the first word there. 0: no.
func unfinished(at *refusal, lines []string) int {
	first, _, _ := strings.Cut(at.says, "\n")
	found := columnAt.Search(first)
	if found == nil || missed.Search(first) == nil {
		return 0
	}
	here := lines[at.line-1]
	if column, err := strconv.Atoi(found.Group(1)); err != nil || column != len(here)-len(strings.TrimLeft(here, " \t"))+1 {
		return 0
	}
	for n := at.line - 1; n > 0; n-- {
		if code := py.Strip(lines[n-1]); code != "" && !strings.HasPrefix(code, "//") && !strings.HasPrefix(code, "#") {
			return n
		}
	}
	return 0
}

func (a *attempt) linesOf(name string) ([]string, bool) {
	full, err := a.space.Resolve(name)
	if err != nil || !isFile(full) {
		return nil, false
	}
	text, err := py.ReadText(full)
	if err != nil {
		return nil, false
	}
	return py.Splitlines(text), true
}

// mend asks for the line and makes the action of the turn of it. "" as the line when no repair came: the model has the next turn.
func (a *attempt) mend(at *refusal) (llm.Reply, string, string, int) {
	a.mended[at.key()] = true
	lines, _ := a.linesOf(at.file)
	first, last := max(1, at.line-3), min(len(lines), max(at.line, at.ends)+3)
	shown := []string{}
	for n := first; n <= last; n++ {
		shown = append(shown, fmt.Sprintf("%*d | %s", len(strconv.Itoa(last)), n, lines[n-1]))
	}
	stopped, why := at.line, ""
	if at.ends > 0 {
		stopped = at.ends
		why = fmt.Sprintf("That is the first word of line %d: what it expected before it is missing at the end of line %d.\n", at.ends, at.line)
	}
	question := fmt.Sprintf("%s cannot be read by its language, so it did not run. Lines %d to %d of it:\n```\n%s\n```\nIt stopped at line %d and says:\n%s\n%s\n"+
		"Write line %d as it must be: only that line, without its number, changed so that this is gone. When what is wrong stands before it, "+
		"write what is missing there and then the line.", at.file, first, last, strings.Join(shown, "\n"), stopped, at.says, why, at.line)
	if known := a.lookedUp(at, lines[at.line-1]); known != "" {
		question += "\n\n" + known
	}
	prompt := question
	if speaksBlood(at.file) {
		if guide := a.bloodGuide(share(a.talk.budget(), guideShare)); guide != "" {
			prompt = guide + "\n\n" + question // first, so that the next line asked for finds it read already
		}
	}
	start := ""
	if a.cfg.Think == 0 {
		start = actions.Opening(at.file)
	}
	// A small model copies what it sees: shown the line, it gave the line back as it was, with the words of the language right
	// above it. So it is told that, and asked again: each time takes seconds, the page again takes minutes.
	messages := dialog(mender, prompt, start)
	var all llm.Reply
	asked := 0
	for try := range mendTries {
		asked++
		reply, err := a.ask(request{messages: messages, temperature: min(1.2, a.heat+a.idleHeat()+float64(0.3*float64(try))),
			seed: a.seed(a.step.ID, a.step.Attempts, a.turn, "line", try), tokens: 300, stops: a.ends(prompt), quiet: shortAnswer()})
		all.Seconds += reply.Seconds
		all.Cut, all.Finish = reply.Cut, reply.Finish
		if all.Usage == nil {
			all.Usage = reply.Usage
		} else {
			all.Usage = llm.Usage{"completion_tokens": all.Usage["completion_tokens"] + reply.Usage["completion_tokens"], "prompt_tokens": all.Usage["prompt_tokens"]}
		}
		if err != nil || reply.Cut == "server" {
			break
		}
		text, _ := actions.Body(reply.Text, cutBy(reply) != "", start)
		line := mendedLine(lines[at.line-1], text)
		opens := line != "" && !ruleOff("same-braces") && aboutBraces.Search(at.says) == nil && braces(line) != braces(lines[at.line-1])
		if line != "" && !opens {
			return all, question, line, asked
		}
		again := fmt.Sprintf("That is line %d as it is now, and so it is refused again:\n%s\n\nWrite it differently, so that this is gone. Only the line.", at.line, at.says)
		if opens {
			again = fmt.Sprintf("Line %d is now:\n%s\nWhat you wrote opens or closes another number of `{` `}` than it does, and so the blocks of the file would no longer fit. "+
				"Write the line again so that this is gone, with the same `{` and `}` as it has now:\n%s", at.line, lines[at.line-1], at.says)
		} else if py.Strip(text) == "" {
			again = fmt.Sprintf("No line came. Write line %d as it must be, so that this is gone:\n%s", at.line, at.says)
		}
		messages = append(dialog(mender, prompt, start+py.Head(reply.Text, 600)), llm.Message{Role: "user", Content: again})
		if start != "" {
			messages = append(messages, llm.Message{Role: "assistant", Content: start})
		}
	}
	return all, question, "", asked
}

// The rule same-braces. A line asked for alone is one line of a file whose blocks fit. A 4B model that was asked for line 7,
// `if !std.sys.Fs.exists(path)? {`, wrote it without its `{`; the compiler then stopped at a `}` thirty lines below, which could
// only be mended by taking it out, and the whole file was written again in three minutes. So a line that opens or closes another
// number of braces than the one in its place is not taken: the model is told and asked again. Not when the language itself
// speaks of a delimiter: then the braces are what is wrong.
var aboutBraces = py.Compile("delimiter|unmatched|unclosed|never closed|brace|expected `?[{}]|[Uu]nexpected end|unexpected EOF")

// braces is how many blocks a text opens more than it closes, outside strings and comments.
func braces(text string) int {
	n := 0
	inCode(text, func(code string) string {
		n += strings.Count(code, "{") - strings.Count(code, "}")
		return code
	})
	return n
}

// mendedLine is the answer as it goes into the file, "" when it is no repair of the line.
func mendedLine(old, answer string) string {
	got := py.Splitlines(strings.Trim(answer, "\n"))
	if len(got) > 0 && !slices.ContainsFunc(got, func(line string) bool { return lineNumber.Search(line) == nil }) {
		for n := range got { // it copied the numbers that it was shown
			got[n] = lineNumber.Sub("", got[n])
		}
	}
	if len(got) == 0 || len(got) > mostMended || py.Strip(strings.Join(got, "")) == "" {
		return ""
	}
	if indent := old[:len(old)-len(strings.TrimLeft(old, " \t"))]; indent != "" && got[0] == strings.TrimLeft(got[0], " \t") {
		for n := range got { // the line stands where it stood
			if got[n] != "" {
				got[n] = indent + got[n]
			}
		}
	}
	if len(got) == 1 && strings.TrimRight(got[0], " \t") == strings.TrimRight(old, " \t") {
		return ""
	}
	return strings.Join(got, "\n") + "\n"
}

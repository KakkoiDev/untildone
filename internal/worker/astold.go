package worker

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
)

// The rule as-told. Some refusals of the Blood compiler are an instruction that leaves nothing to decide: "`let mut` was removed;
// write `let` instead", "a path uses dots: `Vec.new`", "Blood has no `as` cast operator; use `.to_u64()` instead", "Blood has no
// `&`: pass `v`" (and "no method `.to_u64` on `u64`", which is what the third makes of a cast that was not needed; and "no method
// `.push_str` on `str`" with the hint "on `str` use `s.push(more)`"). A model that has only ever written Rust puts all four into every draft, and a 4B model that was shown the line
// and those words gave the line back as it was, or another line of the file in its place. Each one cost a turn of two minutes and
// was still there after it.
//
// What a machine can do for certain, the model is not asked for (as with the bracket that Python misses, the rule closed). So
// the harness writes what the compiler says, compiles again, and goes on until the compiler says something that takes a
// decision. That is the model's turn: a type that does not fit, a method that does not exist.
//
// The four are the words of Blood 0.0.25. When a later compiler says it differently, nothing is found and nothing is changed.

var (
	toldRemoved = py.Compile("rejected old_syntax: `([^`]+)` was removed; write `([^`]+)` instead")
	toldDots    = py.Compile("rejected syntax_error: a path uses dots: `")
	toldCast    = py.Compile("has no `as` cast operator; use `\\.to_\\w+\\(\\)` instead")
	toldBorrow  = py.Compile("has no `&`: pass `")
	toldPush    = py.Compile("no method `\\.push_str` on `str`[^\n]*\n.*on `str` use `s\\.push\\(more\\)`", py.S)
	toldSame    = py.Compile("rejected dot_call: no method `\\.to_(\\w+)` on `(\\w+)`")
	position    = py.Compile(`:(\d+):(\d+)(?![\w.])`)
	castTo      = py.Compile(`(?<=[\w)\]]) as (\w+)\b`)
	twoColons   = py.Compile(`::(?!<)`)
)

// mostTold: so many times the compiler is asked again for one write. Each time is a compile, about a second.
const mostTold = 40

// inCode changes the parts of a Blood text that are neither in a string nor in a comment.
func inCode(text string, change func(code string) string) string {
	var out strings.Builder
	for _, line := range py.SplitlinesKeep(text) {
		start := 0
		for at := 0; at < len(line); at++ {
			switch {
			case line[at] == '"':
				out.WriteString(change(line[start:at]))
				end := at + 1
				for end < len(line) && line[end] != '"' {
					if line[end] == '\\' {
						end++
					}
					end++
				}
				end = min(end+1, len(line))
				out.WriteString(line[at:end])
				start, at = end, end-1
			case strings.HasPrefix(line[at:], "//"):
				out.WriteString(change(line[start:at]))
				out.WriteString(line[at:])
				start, at = len(line), len(line)
			}
		}
		out.WriteString(change(line[start:]))
	}
	return out.String()
}

// asTold is the text as the compiler said to write it, and what was done in a few words; "" when what it says takes a decision.
func asTold(text string, at *refusal) (string, string) {
	count := 0
	counted := func(found *py.Regexp, with func(*py.Match) string) string {
		return inCode(text, func(code string) string {
			count += len(found.FindAll(code))
			return found.SubFunc(with, code)
		})
	}
	if fixed, what := toldMore(text, at); what != "" {
		return fixed, what
	}
	switch {
	case toldRemoved.Search(at.says) != nil:
		told := toldRemoved.Search(at.says)
		old, now := told.Group(1), told.Group(2)
		if fixed := counted(py.Compile(`(?<![\w])`+py.Escape(old)+`(?![\w])`), func(*py.Match) string { return now }); count > 0 {
			return fixed, fmt.Sprintf("`%s` for `%s` (%d)", now, old, count)
		}
	case toldDots.Search(at.says) != nil:
		if fixed := counted(twoColons, func(*py.Match) string { return "." }); count > 0 {
			return fixed, fmt.Sprintf("`.` for `::` (%d)", count)
		}
	case toldCast.Search(at.says) != nil:
		if fixed := counted(castTo, func(m *py.Match) string { return ".to_" + m.Group(1) + "()" }); count > 0 {
			return fixed, fmt.Sprintf("`.to_TYPE()` for `as TYPE` (%d)", count)
		}
	case toldSame.Search(at.says) != nil:
		// `n as u64` where n is a u64 already: written as `.to_u64()` it is a method that a u64 does not have, and nothing is what it does
		told := toldSame.Search(at.says)
		lines := py.SplitlinesKeep(text)
		if call := ".to_" + told.Group(1) + "()"; told.Group(1) == told.Group(2) && at.line <= len(lines) && strings.Contains(lines[at.line-1], call) {
			lines[at.line-1] = strings.Replace(lines[at.line-1], call, "", 1)
			return strings.Join(lines, ""), fmt.Sprintf("without `%s` on a `%s` (1)", call, told.Group(2))
		}
	case toldPush.Search(at.says) != nil:
		lines := py.SplitlinesKeep(text)
		if at.line <= len(lines) && strings.Contains(lines[at.line-1], ".push_str(") {
			lines[at.line-1] = strings.Replace(lines[at.line-1], ".push_str(", ".push(", 1)
			return strings.Join(lines, ""), "`.push(` for `.push_str(` on a text (1)"
		}
	case toldBorrow.Search(at.says) != nil:
		where := position.Search(at.says)
		lines := py.SplitlinesKeep(text)
		if where == nil || at.line > len(lines) {
			break
		}
		line, column := lines[at.line-1], 0
		fmt.Sscan(where.Group(2), &column)
		// the column counts characters, and the place may be the `&` or the name behind it
		for _, n := range []int{column - 1, column - 2} {
			if runes := []rune(line); n >= 0 && n < len(runes) && runes[n] == '&' && (n+1 >= len(runes) || runes[n+1] != '&') && (n == 0 || runes[n-1] != '&') {
				lines[at.line-1] = string(runes[:n]) + string(runes[n+1:])
				return strings.Join(lines, ""), "without `&` (1)"
			}
		}
	}
	return text, ""
}

// writeAsTold writes the files as the compiler says, as long as it says one of these things, and checks again. What was done, in
// words for the model and the journal, nil when nothing was; and whether the check passes now.
func (w *Worker) writeAsTold(step *task.Step) (done []string, passed bool) {
	if ruleOff("as-told") || !runsBlood() || !w.hasBlood() {
		return nil, false
	}
	for range mostTold {
		at := refusedAt(step.LastCheck)
		if at == nil {
			break
		}
		if filepath.IsAbs(at.file) {
			at.file = w.space.Rel(at.file)
		}
		full, err := w.space.Resolve(at.file)
		if err != nil || !isBlood(at.file) || !isFile(full) || w.unwritable(at.file) {
			break
		}
		text, err := py.ReadText(full)
		if err != nil {
			break
		}
		fixed, what := asTold(text, at)
		if what == "" || fixed == text {
			break
		}
		write(full, fixed)
		done = append(done, what)
		w.log("as_told", "step", step.ID, "path", at.file, "line", at.line, "what", what)
		if passed = w.check(step); passed {
			break
		}
	}
	return done, passed
}

package worker

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// More of what the Blood compiler says exactly, found by counting every line the model was asked to repair in 25 runs (110 of
// them): 9 times an argument convention, 9 times a failure nobody handles, 3 times a `catch` that leaves cases out, 2 times a
// string in single quotes. Each cost a question to the model of 6 to 50 seconds, and when the line came back wrong, a whole
// file of three minutes.
//
// These leave nothing to decide and belong to the rule as-told: `"` for `'` (a text in single quotes, and one character in
// single quotes where a text is wanted: `split(' ')`), `mut` at the call, `mut x: T` for
// `x: mut T`, and `.clone()` on an argument that the callee keeps (the compiler offers `move` too, which gives the value away;
// a copy is right wherever `move` is).
//
// Three are one decision, taken once for all programs, and are the rule passed-on: a failure that nobody handles is passed on
// to the caller. The compiler names both ways, and names this one first in its hint ("propagate it with `expr?`"). So the
// failure is added to the `fails` of the function, a call that can fail gets its `?`, and a `catch` that leaves cases out gets
// `_ => ?`. At the top that is a program that ends with an error when its input is wrong. The other way, a value in place of
// the failure, is the model's to write: what it writes itself with `try`, `catch` or `??` is never refused in these words.
// (The one Blood program that a 4B model finished had written `catch { .. => 0 }` for wrong input, and printed nothing for
// "abc" where an error was wanted.)

var (
	toldQuotes  = py.Compile("rejected syntax_error: a string takes double quotes")
	toldText    = py.Compile("rejected type_mismatch: expected `str`, found `u64`")
	oneChar     = py.Compile(`^'(?:[^'\\"]|\\.)'`)
	toldMutCall = py.Compile("takes argument \\d+ by `mut`, but this argument is `view`; the callee writes it: write `mut` at the call")
	toldParam   = py.Compile("mutability goes before the parameter name: write `mut x: T` instead of `x: mut T`")
	toldKeeps   = py.Compile("takes argument \\d+ by `move`, but this argument is `view`[^\n]*or `\\.clone\\(\\)` it")
	toldFails   = py.Compile("rejected unhandled_failure: `([\\w.]+)` is not handled here — add `")
	toldRaises  = py.Compile("rejected unhandled_failure: `[\\w.]+` raises `")
	toldCatch   = py.Compile("rejected non_exhaustive_match: this `catch` does not cover every case of `[\\w.]+` — handle the remaining cases, or add `_ => \\?`")
	paramMut    = py.Compile(`(\w+):\s*mut\s+`)
	startsValue = py.Compile(`^[A-Za-z_]`)
	plainValue  = py.Compile(`[A-Za-z_][\w.]*(?:\[[^\[\]]*\])*`)
	// The rule exit-code. `return 1` in a main without a type: the compiler says "add `-> u64` to the signature", and refuses to start a
	// main that returns a u64: "a program's entry returns () or u8". It came in 5 of 6 tasks, and each time the line with the
	// number was asked for, where nothing is wrong.
	// The rule text-is-bytes. `write_out(out.as_bytes())` is how Rust prints a text; in Blood the text itself is given. Flint wrote it in
	// 17 of 18 runs, in all six tasks (114 of its 115 `.as_bytes()` stand there). The hint of the compiler names two other ways,
	// for programs that want the bytes, and so each one was a question to the model.
	toldBytes = py.Compile("rejected dot_call: no method `\\.as_bytes` on `str`")
	takesText = py.Compile(`\bwrite_(?:out|text)\(`)
	toldExit  = py.Compile("rejected type_mismatch: expected `\\(\\)`, found `[ui]\\d+`;.*\\([\\w.]*\\bmain\\) at ")
	mainHead  = py.Compile(`^\s*(?:pub\s+)?(fn\s+main\s*\(\s*\))(?!\s*->)`)
	fnStart   = py.Compile(`^\s*(?:pub\s+)?fn\s+(\w+)`)
	failsRow  = py.Compile(`\bfails\s*\{([^{}]*)\}`)
	needsRow  = py.Compile(`\bneeds\b`)
	catchOpen = py.Compile(`\bcatch\s*\{`)
	restArm   = py.Compile(`(?:^|[\s,{])_\s*=>`)
)

// columnOf is where on its line the compiler points, counted from 0 in characters; -1 when it does not say.
func columnOf(at *refusal) int {
	where := position.Search(at.says)
	if where == nil {
		return -1
	}
	column, err := strconv.Atoi(where.Group(2))
	if err != nil {
		return -1
	}
	return column - 1
}

// closes is the place behind the bracket that closes the one at open, -1 when none does. What a string holds is no bracket.
func closes(text []rune, open int) int {
	depth := 0
	for n := open; n < len(text); n++ {
		switch text[n] {
		case '"':
			for n++; n < len(text) && text[n] != '"'; n++ {
				if text[n] == '\\' {
					n++
				}
			}
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth--; depth <= 0 {
				return n + 1
			}
		}
	}
	return -1
}

// argumentEnd is the place behind the argument that begins at from: its comma, or the bracket that closes the call. -1: none.
func argumentEnd(line []rune, from int) int {
	for n := from; n < len(line); n++ {
		switch line[n] {
		case '"':
			for n++; n < len(line) && line[n] != '"'; n++ {
				if line[n] == '\\' {
					n++
				}
			}
		case '(', '[', '{':
			end := closes(line, n)
			if end < 0 {
				return -1
			}
			n = end - 1
		case ',', ')', ']', '}':
			return n
		}
	}
	return -1
}

// withoutBytes leaves out the `.as_bytes()` that ends what `write_out` or `write_text` is given, and says how many there were. Anywhere
// else the bytes may be wanted, and that is the model's to write.
func withoutBytes(line string) (string, int) {
	const call = ".as_bytes()"
	count := 0
	for from := 0; ; {
		found := takesText.Search(line[from:])
		if found == nil {
			return line, count
		}
		open := from + found.End(0) - 1
		from = open + 1
		length := closes([]rune(line[open:]), 0)
		if length < 0 {
			continue
		}
		end := open + len(string([]rune(line[open:])[:length])) - 1 // the bracket that closes the call
		if strings.HasSuffix(line[open:end], call) {
			line = line[:end-len(call)] + line[end:]
			count++
		}
	}
}

// toldMore is asTold for what this file adds; "" when it is none of them.
func toldMore(text string, at *refusal) (string, string) {
	lines := py.SplitlinesKeep(text)
	if at.line < 1 || at.line > len(lines) {
		return text, ""
	}
	line, place := []rune(lines[at.line-1]), columnOf(at)
	here := place >= 0 && place < len(line)
	put := func(now string, what string) (string, string) {
		lines[at.line-1] = now
		return strings.Join(lines, ""), what
	}
	passes := !ruleOff("passed-on")
	if !ruleOff("familiar-calls") {
		if now, what := inBloodWords(text, string(line), at.says); what != "" {
			return put(now, what)
		}
	}
	switch {
	case toldExit.Search(at.says) != nil && here && line[place] >= '0' && line[place] <= '9' && !ruleOff("exit-code"):
		for n, head := range lines {
			if m := mainHead.Search(head); m != nil {
				lines[n] = head[:m.End(1)] + " -> u8" + head[m.End(1):]
				return strings.Join(lines, ""), "`-> u8` at `fn main`, which returns an exit code (1)"
			}
		}
	case toldBytes.Search(at.says) != nil && !ruleOff("text-is-bytes"):
		if now, count := withoutBytes(string(line)); count > 0 {
			return put(now, fmt.Sprintf("a text is written as it is, without `.as_bytes()` (%d)", count))
		}
	case toldQuotes.Search(at.says) != nil && here && line[place] == '\'':
		end := place + 1
		for ; end < len(line) && line[end] != '\''; end++ {
			if line[end] == '\\' {
				end++
			}
		}
		if inner := string(line[place+1 : min(end, len(line))]); end < len(line) && !strings.Contains(inner, `"`) {
			return put(string(line[:place])+`"`+inner+`"`+string(line[end+1:]), "`\"` for `'` around a text (1)")
		}
	case toldText.Search(at.says) != nil && here && oneChar.Search(string(line[place:])) != nil:
		// `'x'` is a number in Blood, the character; where a text is wanted it is `"x"`
		inner := oneChar.Search(string(line[place:])).Group(0)
		return put(string(line[:place])+`"`+inner[1:len(inner)-1]+`"`+string(line[place+len([]rune(inner)):]), "`\"` for `'` around a text (1)")
	case toldMutCall.Search(at.says) != nil && here && !strings.HasPrefix(string(line[place:]), "mut ") && startsValue.Search(string(line[place:])) != nil:
		return put(string(line[:place])+"mut "+string(line[place:]), "`mut` at the call, on what the callee writes (1)")
	case toldParam.Search(at.says) != nil:
		if m := paramMut.Search(string(line)); m != nil && len(paramMut.FindAll(string(line))) == 1 {
			return put(string(line)[:m.Start(0)]+"mut "+m.Group(1)+": "+string(line)[m.End(0):], "`mut x: T` for `x: mut T` (1)")
		}
	case toldKeeps.Search(at.says) != nil && here:
		end := argumentEnd(line, place)
		if end < 0 {
			break
		}
		value := strings.TrimRight(string(line[place:end]), " \t")
		if plainValue.Fullmatch(value) != nil && !strings.HasSuffix(value, ".clone()") {
			return put(string(line[:place])+value+".clone()"+string(line[place+len([]rune(value)):]), "`.clone()` on what the callee keeps (1)")
		}
	case passes && toldFails.Search(at.says) != nil:
		failure := toldFails.Search(at.says).Group(1)
		for n := at.line - 1; n >= 0; n-- {
			start := fnStart.Search(lines[n])
			if start == nil {
				continue
			}
			head, rest := strings.TrimRight(lines[n], " \t\r\n"), ""
			rest = lines[n][len(head):]
			if !strings.HasSuffix(head, "{") {
				break // a head over several lines: left to the model
			}
			what := fmt.Sprintf("`%s` added to the `fails` of `fn %s` (1)", failure, start.Group(1))
			if row := failsRow.Search(head); row != nil {
				named := []string{}
				for _, name := range strings.Split(row.Group(1), ",") {
					if name = strings.TrimSpace(name); name != "" {
						named = append(named, name)
					}
				}
				for _, name := range named {
					if name == failure {
						return text, ""
					}
				}
				lines[n] = head[:row.Start(0)] + "fails { " + strings.Join(append(named, failure), ", ") + " }" + head[row.End(0):] + rest
				return strings.Join(lines, ""), what
			}
			if needsRow.Search(head) != nil {
				break
			}
			lines[n] = strings.TrimRight(head[:len(head)-1], " \t") + " fails { " + failure + " } {" + rest
			return strings.Join(lines, ""), what
		}
	case passes && toldRaises.Search(at.says) != nil && here:
		open := place
		for open < len(line) && (line[open] == '.' || line[open] == '_' || line[open] >= '0' && line[open] <= '9' || line[open] >= 'a' && line[open] <= 'z' || line[open] >= 'A' && line[open] <= 'Z') {
			open++
		}
		if open == place || open >= len(line) || line[open] != '(' {
			break
		}
		end := closes(line, open)
		if end < 0 || end < len(line) && (line[end] == '?' || line[end] == '.') {
			break // it has its `?`, or the call goes on: which part fails is not said
		}
		return put(string(line[:end])+"?"+string(line[end:]), "`?` behind a call that can fail (1)")
	case passes && toldCatch.Search(at.says) != nil && place >= 0:
		whole, from := []rune(text), 0
		for _, before := range lines[:at.line-1] {
			from += len([]rune(before))
		}
		from += min(place, len(line))
		found := catchOpen.Search(string(whole[from:]))
		if found == nil {
			break
		}
		open := from + len([]rune(string(whole[from:])[:found.End(0)])) - 1
		end := closes(whole, open)
		if end < 0 || restArm.Search(string(whole[open+1:end-1])) != nil {
			break
		}
		body, what := string(whole[open+1:end-1]), "`_ => ?` in a `catch` that left cases out (1)"
		last := body[strings.LastIndex(body, "\n")+1:]
		if strings.Contains(body, "\n") && strings.TrimSpace(last) == "" { // the bracket alone on its line: an arm on a line of its own
			arms := strings.Split(strings.TrimRight(body[:len(body)-len(last)], "\n"), "\n")
			indent := arms[len(arms)-1][:len(arms[len(arms)-1])-len(strings.TrimLeft(arms[len(arms)-1], " \t"))]
			return string(whole[:open+1]) + body[:len(body)-len(last)] + indent + "_ => ?\n" + last + string(whole[end-1:]), what
		}
		kept := strings.TrimRight(body, " \t")
		switch {
		case strings.TrimSpace(kept) == "":
			kept = " "
		case strings.HasSuffix(kept, ","):
			kept += " "
		default:
			kept += ", "
		}
		return string(whole[:open+1]) + kept + "_ => ? " + string(whole[end-1:]), what
	}
	return text, ""
}

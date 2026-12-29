package worker

import (
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The rule familiar-calls. A 40B model writes Blood with the calls of the languages it knows: `line.slice(2, line.len())` was refused
// 51 times in 18 runs of six tasks, and `text.find("**", i + 2)` or `line.starts_with("{{", i)` with "expected 2 arguments, got 3"
// eight times in one run. What these mean is certain, so the harness writes it as Blood does (inBloodWords). For the others the way
// is a choice (stop, or go on with something else?), so the model is shown the ways that Blood has (waysOf).
//
// Every form here was run with Blood 0.0.25.

var (
	noSlice    = py.Compile("no method `\\.(slice|substring)` on `(?:str|view str)`")
	arity      = py.Compile(`rejected argument_arity_mismatch: expected (\d+) arguments?, got (\d+)`)
	receiver   = py.Compile(`[A-Za-z_][\w.]*(?:\[[^\[\]"]*\])?$`)
	optionCall = py.Compile(`dot_call: (?:no method .\.)?(is_none|is_some|is_ok|is_err|unwrap|unwrap_or|expect)\b`)
	cutsStart  = py.Compile("no method `\\.(trim_start_matches|trim_left_matches|trim_prefix|remove_prefix|removeprefix|lstrip)` on `str`")
	cutsEnd    = py.Compile("no method `\\.(trim_end_matches|trim_right_matches|trim_suffix|remove_suffix|removesuffix|rstrip)` on `str`")
	trimsText  = py.Compile(`\.trim(?:_start|_end)?\(\s*"`)
	charWanted = py.Compile("expected `u32`, found `str`")
	noShow     = py.Compile("no impl of `std\\.Show` for this type")
	calls      = py.Compile(`\.(\w+)\(`)
)

const (
	optionWay = "In Blood a call that can fail gives its value itself and no Option: it has no `.is_none()`, `.is_some()` or `.unwrap()`. " +
		"Ask first and then call: `if !s.contains(\" \") { continue }`, then `let p = s.split_once(\" \")?` with `p.before` and `p.after`. " +
		"Or say what to take when it fails: `s.find(\"x\") ?? s.len()`. For a value `o` that is an `Option<T>`: `if o == .None { }` and `o ?? 0`."
	startWay = "`s.strip_prefix(\"set \")?` is `s` without that beginning. It fails with `std.NotFound` when `s` does not begin so: ask `s.starts_with(\"set \")` first. `s.trim()` takes nothing between its brackets."
	endWay   = "`s.strip_suffix(\".txt\")?` is `s` without that end. It fails with `std.NotFound` when `s` does not end so: ask `s.ends_with(\".txt\")` first. `s.trim()` takes nothing between its brackets."
	charWay  = "`for c in s.chars()` gives characters, and a character is a number (`u32`), no text: compare it with single quotes, `c == '{'`, and append it with `out.push_char(c)`."
)

// arguments of the call whose bracket opens at open, and where it closes; -1 when it does not close on this line.
func arguments(line string, open int) (out []string, end int) {
	depth, start := 0, open+1
	for at := open; at < len(line); at++ {
		switch line[at] {
		case '"':
			for at++; at < len(line) && line[at] != '"'; at++ {
				if line[at] == '\\' {
					at++
				}
			}
		case '\'':
			if at+2 < len(line) && line[at+2] == '\'' {
				at += 2
			} else if at+3 < len(line) && line[at+1] == '\\' {
				at += 3
			}
		case '(', '[', '{':
			depth++
		case ',':
			if depth == 1 {
				out, start = append(out, strings.TrimSpace(line[start:at])), at+1
			}
		case ')', ']', '}':
			if depth--; depth == 0 {
				if last := strings.TrimSpace(line[start:at]); last != "" {
					out = append(out, last)
				}
				return out, at
			}
		}
	}
	return nil, -1
}

// inBloodWords writes the first call of a line that Blood has in another form. what: "" when there is none.
func inBloodWords(text, line, says string) (now, what string) {
	slice, wrong := noSlice.Search(says), arity.Search(says)
	names := []string{}
	if slice != nil {
		names = []string{slice.Group(1)}
	} else if wrong != nil && wrong.Group(1) == "2" && wrong.Group(2) == "3" { // the text itself counts as one of them
		names = []string{"find", "starts_with"}
	}
	for _, name := range names {
		if strings.Contains(text, "fn "+name+"(") { // a function of the program itself
			continue
		}
		call := "." + name + "("
		for from := 0; ; {
			at := strings.Index(line[from:], call)
			if at < 0 {
				break
			}
			at += from
			from = at + len(call)
			given, end := arguments(line, from-1)
			on := receiver.Search(line[:at])
			if end < 0 || on == nil {
				continue
			}
			of, rest := on.Group(0), line[end+1:]
			switch {
			case slice != nil && len(given) == 2 && !strings.HasPrefix(given[1], "-") && !strings.HasPrefix(given[0], "-"):
				return line[:at] + "[" + given[0] + ".." + given[1] + "]" + rest, "`x[a..b]` for `x." + name + "(a, b)` (1)"
			case slice != nil && len(given) == 1 && strings.Contains(given[0], ".."):
				return line[:at] + "[" + given[0] + "]" + rest, "`x[a..b]` for `x." + name + "(a..b)` (1)"
			case slice != nil && len(given) == 1 && !strings.HasPrefix(given[0], "-"):
				return line[:at] + "[" + given[0] + ".." + of + ".len()]" + rest, "`x[a..x.len()]` for `x." + name + "(a)` (1)"
			case slice == nil && len(given) == 2 && name == "find":
				return line[:at] + ".find_from(" + given[0] + ", " + given[1] + ")" + rest, "`.find_from(x, i)` for `.find(x, i)` (1)"
			case slice == nil && len(given) == 2:
				return line[:at] + "[" + given[1] + ".." + of + ".len()].starts_with(" + given[0] + ")" + rest, "`s[i..s.len()].starts_with(x)` for `s.starts_with(x, i)` (1)"
			}
		}
	}
	return line, ""
}

// waysOf is how Blood does what the refused line tries, where that takes a decision; "" when nothing is known of it.
func waysOf(says, line string) string {
	switch {
	case ruleOff("familiar-calls"):
	case optionCall.Search(says) != nil:
		return optionWay
	case cutsStart.Search(says) != nil:
		return startWay
	case cutsEnd.Search(says) != nil:
		return endWay
	case arity.Search(says) != nil && trimsText.Search(line) != nil:
		if strings.Contains(line, ".trim_end(") {
			return endWay
		}
		return startWay
	case charWanted.Search(says) != nil, noShow.Search(says) != nil && strings.Contains(says, "${"):
		return charWay
	}
	return ""
}

// signatures are the declarations of the methods in a line that was given a wrong number of arguments: "match the signature" is all
// that the compiler says, and not what the signature is.
func signatures(says, line string) []string {
	if arity.Search(says) == nil || ruleOff("familiar-calls") {
		return nil
	}
	var code strings.Builder
	inCode(line, func(part string) string { code.WriteString(part + " "); return part })
	var names []string
	for _, m := range calls.FindIter(code.String()) {
		for _, home := range []string{"std.text", "std.Vec", "std.Map", "std.Set"} {
			names = append(names, home+"."+m.Group(1))
		}
	}
	found, _ := shows(firstOf(names, 3*4)) // most of them do not exist, which is no news
	return firstOf(found, mostShown/2)
}

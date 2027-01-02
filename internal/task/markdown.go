package task

import (
	"bytes"
	"encoding/binary"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/KakkoiDev/untildone/internal/py"
)

// Item is one step of a TASK.md.
type Item struct {
	Text      string `json:"text"`
	Check     string `json:"check"`
	Ticked    bool   `json:"ticked,omitempty"` // [x]
	NoCommand bool   `json:"-"`                // it has a line `check:`, and no command anywhere
}

var (
	listItem = py.Compile(`^(\s*)([-*+]|\d+[.)])\s+(\[[ xX]\]\s*)?(.+)$`)
	// "check: x", "**Check:** x", "**Check**: x"
	checkLine  = py.Compile(`^\s*(?:[-*+]\s+)?(?:check\s*[:：]|([*_]{1,3})check\s*(?:\1\s*[:：]|[:：]\s*\1))\s*(.*)$`, py.I)
	boldStart  = py.Compile(`^\s*(?:[-*+]\s+)?([*_]{1,3})check\s*[:：]`, py.I) // of "**check: x**", see checkBold
	stepsTitle = py.Compile(`^(#+)\s*(?:steps\b|手順|ステップ)|^\**steps\**[:：]?\**\s*$`, py.I)
	heading    = py.Compile(`^(#+)\s`)
	hashes     = py.Compile(`^#+\s*`)
	fence      = py.Compile("^(\\s*)(```+|~~~+)")
	opens      = py.Compile("^(```+|~~~+)\\s*[\\w.+-]*$")                                                    // "```bash" behind "check:" or a list mark
	across     = py.Compile(`^ {0,3}(?:(?:-[ \t]*){3,}|(?:\*[ \t]*){3,}|(?:_[ \t]*){3,})$`)                  // "- - -", a line across the page
	joins      = regexp.MustCompile(`(?i)^\s*(?:,|;|&&|\+|、)?\s*(?:(?:and|then)\s+)?$|^\s*(?:and|then)\s*$`) // between two checks on one line
	alone      = regexp.MustCompile("^\\s*`[^`]+`\\s*$")
	emptyBox   = regexp.MustCompile(`^\[[ xX]?\]$`)
	needsRoom  = py.Compile(`\|\||;|\n|#|&\s*$`)
	strictly   = py.Compile(`(?:^|[;&|({\n])[ \t]*set[ \t]+(?:-\w*e|-\w*o[ \t]+errexit)`) // a `set -e` anywhere in a check
)

// ReadText reads a file as people save them: with a byte order mark, as UTF-16, or with a letter that is not UTF-8.
func ReadText(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return Decode(data), nil
}

// Decode is ReadText of what is read already: a TASK.md from stdin is the same as one that is named.
func Decode(data []byte) string {
	var order binary.ByteOrder
	switch {
	case bytes.HasPrefix(data, []byte{0xff, 0xfe}):
		order = binary.LittleEndian
	case bytes.HasPrefix(data, []byte{0xfe, 0xff}):
		order = binary.BigEndian
	default:
		return py.Newlines(py.Decode(bytes.TrimPrefix(data, []byte("\ufeff"))))
	}
	var units []uint16
	for rest := data[2:]; len(rest) > 1; rest = rest[2:] {
		units = append(units, order.Uint16(rest))
	}
	return py.Newlines(string(utf16.Decode(units)))
}

// checkBold is the command of a line "**check: x**", which ends with the marks that it begins with. Not one pattern for the whole
// line: with a command between two runs of spaces that took a time that grows with the cube of the length.
func checkBold(line string) (command string, is bool) {
	m := boldStart.Match(line)
	if m == nil {
		return "", false
	}
	inside, closed := strings.CutSuffix(py.Strip(line[len(m.Group(0)):]), m.Group(1))
	inside = py.Strip(inside)
	return inside, closed && inside != ""
}

// proof is the command of a line "check: command"; it may be empty.
func proof(line string) (command string, is bool) {
	if m := checkLine.Match(line); m != nil {
		return m.Group(2), true
	}
	return checkBold(line)
}

// unprompted takes the "$ " of a terminal from commands that were copied with it: no command is called "$", so they could never pass.
// Where some line has none, it is perhaps what the command printed, and everything stays as it is.
func unprompted(lines []string) []string {
	out := slices.Clone(lines)
	for n, line := range lines {
		if line = py.Strip(line); line == "" || remark.Match(line) != nil {
			continue
		}
		rest, found := strings.CutPrefix(line, "$ ")
		if !found {
			return lines
		}
		out[n] = py.Lstrip(rest)
	}
	return out
}

// command is a check without the backquotes around it; those inside belong to the shell.
func command(text string) string { return unprompted([]string{unquoted(text)})[0] }

func unquoted(text string) string {
	text = py.Strip(text)
	if strings.Trim(text, "`") == "" || opens.Match(text) != nil { // the shell would run nothing, or an idle bash, and that passes
		return ""
	}
	around := text[:len(text)-len(strings.TrimLeft(text, "`"))]
	if around != "" {
		if end := strings.TrimRight(text, ".。"); strings.HasSuffix(end, around) { // "`test -f a`." is a sentence
			text = end
		}
	}
	if around != "" && strings.HasSuffix(text, around) && len(text) > 2*len(around) {
		inside := text[len(around) : len(text)-len(around)]
		// Several commands in backquotes. Without the outer ones they are one garbled command, and "`grep -q a f`, `grep -q b f`"
		// passed with b missing: a grep with -q does not mind that the other words are no files.
		if all, several := spans(strings.Split(inside, around)); several {
			return all
		}
		return py.Strip(inside)
	}
	if strings.Count(text, "`")%2 == 1 {
		return py.Strip(strings.Trim(text, "`"))
	}
	return text
}

// spans joins the checks of a line, cut at the backquotes: command, what stands between, command, ... Not so when one of the pieces
// is no whole command, or something else stands between: then the backquotes are the shell's own, as in "x=`cat f`; test $x".
func spans(parts []string) (string, bool) {
	if len(parts) < 3 || len(parts)%2 == 0 {
		return "", false
	}
	all := ""
	for n, part := range parts {
		if n%2 == 1 {
			if !joins.MatchString(part) {
				return "", false
			}
			continue
		}
		code, open := bareWords(part)
		if part == "" || part != py.Strip(part) || open || strings.Count(code, "(") != strings.Count(code, ")") {
			return "", false
		}
		all = both(all, part)
	}
	return all, true
}

// both joins two checks of one step: both must pass.
func both(first, second string) string {
	if first == "" || second == "" {
		return first + second
	}
	// Left of && bash forgets a `set -e`, also in brackets and in all that they hold. So the first is asked how it ended afterwards.
	if strictly.Search(first) != nil || strictly.Search(second) != nil {
		return "( " + first + "\n)\ngot=$?; [ $got = 0 ] || exit $got\n( " + second + "\n)"
	}
	alone := func(check string) string {
		if needsRoom.Search(check) != nil {
			return "( " + check + "\n)"
		}
		return check
	}
	return alone(first) + " && " + alone(second)
}

// onward is the check that begins with found, the end of line n-1, and the line after it. A command may go on below its line: until the
// backquote that opened it is closed, or after a `\`, a `|` or a `&&`. "python3 a.py \" alone passed, whatever the "| grep -q y" below it
// would have said. Where its end is missing, nothing below belongs to it.
func onward(lines []string, n int, found string) (check string, end int) {
	rows, space := []string{py.Strip(found)}, -1
	for end = n; unfinished(rows); end++ {
		if end == len(lines) || py.Strip(lines[end]) == "" || listItem.Match(lines[end]) != nil || heading.Match(lines[end]) != nil ||
			stepsTitle.Match(lines[end]) != nil || fence.Match(lines[end]) != nil {
			return command(found), n
		}
		if _, is := proof(lines[end]); is {
			return command(found), n
		}
		row := lines[end]
		if space < 0 {
			space = len(row) - len(py.Lstrip(row))
		}
		if head := py.Head(row, space); py.Strip(head) == "" {
			row = row[len(head):]
		}
		rows = append(rows, strings.TrimRight(row, " \t"))
	}
	if len(rows) == 1 {
		return command(found), n
	}
	whole := strings.Join(rows, "\n")
	if strings.Count(rows[0], "`")%2 == 1 && rows[0][0] == '`' && !strings.HasSuffix(strings.TrimRight(whole, ".。"), "`") { // closed in the middle of a line: a sentence
		return command(found), n
	}
	return script(strings.Split(unquoted(whole), "\n")), end
}

// movedIn are the lines from n on that are moved in further than the line `check:` above them (to margin), which is a code block without
// marks. None when the first is in backquotes.
func movedIn(lines []string, n, margin int) (rows []string) {
	space := lines[n][:len(lines[n])-len(py.Lstrip(lines[n]))]
	if indent(space) <= margin || strings.HasPrefix(lines[n][len(space):], "`") {
		return nil
	}
	for ; n < len(lines) && strings.HasPrefix(lines[n], space) && py.Strip(lines[n]) != "" && listItem.Match(lines[n]) == nil; n++ {
		if _, is := proof(lines[n]); is {
			break
		}
		rows = append(rows, lines[n][len(space):])
	}
	return rows
}

// unfinished: the command in these rows goes on below them.
func unfinished(rows []string) bool {
	whole, last := strings.Join(rows, "\n"), rows[len(rows)-1]
	if strings.HasPrefix(whole, "`") && !strings.HasPrefix(whole, "``") && strings.Count(whole, "`")%2 == 1 {
		return true
	}
	code, _ := bareWords(last)
	for _, sign := range []string{"\\", "|", "&&"} {
		if strings.HasSuffix(last, sign) && strings.HasSuffix(code, sign) { // not in quotes, and not in a comment
			return true
		}
	}
	return false
}

var (
	goesOn = py.Compile(`(?:\\|\||&&|\|&|[({])\s*$|<<|\$[?!]|PIPESTATUS|^\s*(?:[|&)}]|(?:then|elif|else|fi|do|done|esac|function)\b)`)
	loops  = py.Compile(`(?:^|[;&|({]|\b(?:do|then|else))\s*(?:if|for|while|until|case|select)\b`)
	closes = py.Compile(`[;&]\s*(?:fi|done|esac)\b`)
	begins = py.Compile(`^(?:if|for|while|until|case|select)\b`)
	remark = py.Compile(`^\s*#`)
	ends   = py.Compile(`^\s*set\s+(?:-\w*e|-\w*o\s+errexit)`) // the shell itself ends the script at the first command that fails
	ready  = py.Compile(`^(?:mkdir|rm)\s[^;&|<>()#]*$`)
)

// script is the command in a code block. Where every line is a command of its own, all of them must pass: bash would only tell how the last
// one ended. What belongs together over several lines (a loop, a long text, a line that asks how the one before ended) stays as it is.
// A loop or a condition that is closed on its own line is a command of its own, and so is one that ends in `&`.
// A folder that is made for the program is there when the check runs again, and a file that is cleared away is not there at first: that
// such a line fails says nothing about the work, unless it is the last one.
func script(code []string) string {
	code = unprompted(code)
	whole, lines := py.Strip(strings.Join(code, "\n")), []string{}
	strict, several := false, false
	for _, line := range code {
		if line = py.Strip(line); line == "" || remark.Match(line) != nil {
			continue
		}
		// `grep -q "print(" a.py` is a command of its own: a sign in quotes or in a comment opens nothing.
		code, open := bareWords(line)
		open = open || begins.Search(code) != nil && len(closes.FindAll(code)) != len(loops.FindAll(code))
		if open || goesOn.Search(code) != nil || strings.Count(code, "`")%2 == 1 ||
			strings.Count(code, "(") != strings.Count(code, ")") || strings.Count(code, "{") != strings.Count(code, "}") {
			return whole
		}
		strict = strict || ends.Search(line) != nil
		several = several || strings.Contains(line, ";")
		if needsRoom.Search(line) != nil {
			line = "{ " + line + "\n}" // no brackets: a `cd` or a variable is for the lines below, too
		}
		lines = append(lines, line)
	}
	if len(lines) < 2 || strict && several { // between && the shell forgets its -e: `a; b` would pass although a failed
		return whole
	}
	for n, line := range lines[:len(lines)-1] {
		if ready.Search(line) != nil {
			lines[n] = "{ " + line + " || true\n}"
		}
	}
	return strings.Join(lines, " &&\n")
}

// bareWords is what of a line bash reads as its own words and signs: without quoted text, comments and escaped signs. Of text in double
// quotes $? and $! stay, which ask how the line before ended. open: a quote is not closed on this line.
func bareWords(line string) (code string, open bool) {
	var out strings.Builder
	quote := byte(0)
	for i := 0; i < len(line); i++ {
		switch c := line[i]; {
		case quote == '\'':
			if c == quote {
				quote = 0
			}
		case c == '\\':
			if i++; i == len(line) {
				out.WriteByte(c) // the line goes on
			}
		case quote == '"':
			if c == quote {
				quote = 0
			} else if c == '$' {
				for _, asks := range []string{"$?", "$!", "${?", "${PIPESTATUS", "$PIPESTATUS"} {
					if strings.HasPrefix(line[i:], asks) {
						out.WriteString("$?")
					}
				}
			}
		case c == '\'' || c == '"':
			quote = c
			out.WriteByte('_') // a word stands here: "#" behind it is no comment
		case c == '#' && (i == 0 || strings.IndexByte(" \t;&|(", line[i-1]) >= 0):
			return out.String(), false
		default:
			out.WriteByte(c)
		}
	}
	return out.String(), quote != 0
}

// indent is how far a line is moved in, with a tab at every fourth place.
func indent(space string) int {
	width := 0
	for _, c := range space {
		width++
		if c == '\t' {
			width = (width + 3) / 4 * 4
		}
	}
	return width
}

// DraftNote stands in a TASK.md of `untildone draft`. Who takes it out says that the checks are theirs now.
const DraftNote = "<!-- untildone draft: the model thought up these checks. Read them, and take this line out when they are right. -->"

var draftLine = regexp.MustCompile(`(?m)^[ \t]*<!-- untildone draft:.*(?:\n|$)\n?`)

// Accepted is the text without that line.
func Accepted(text string) string { return draftLine.ReplaceAllString(text, "") }

// IsDraft: the line is still there.
func IsDraft(text string) bool { return strings.Contains(text, "<!-- untildone draft:") }

// Marks that nobody sees: the direction marks that an editor puts in for Hebrew and Arabic text, the space of no width and the byte order
// mark of a text that was copied from somewhere. One of them before `- [ ]` or `check:` hid the step, or the check of the person, and a
// check that the model thought up took its place.
const unseenMark = `\x{061c}\x{200b}\x{200e}\x{200f}\x{202a}-\x{202e}\x{2060}\x{2066}-\x{2069}\x{feff}`

var (
	anyMark = regexp.MustCompile(`[` + unseenMark + `]`)
	// where they are taken out: before the words of a line, around the colon of `check:` and at its end. Between other words they stay.
	markPlaces = []*regexp.Regexp{
		regexp.MustCompile(`^(?:[\s\p{Z}` + unseenMark + `]|[-*+#_` + "`" + `~]|\d+[.)]|\[[ xX]?\])+`),
		regexp.MustCompile(`(?i)check[*_` + unseenMark + `]*\s*[:：][\s*_` + "`" + unseenMark + `]*`),
		regexp.MustCompile("[\\s`*_" + unseenMark + `]+$`),
	}
)

// seen is the line as a person sees its beginning, its `check:` and its end.
func seen(line string) string {
	if !anyMark.MatchString(line) {
		return line
	}
	for _, place := range markPlaces {
		line = place.ReplaceAllStringFunc(line, func(found string) string { return anyMark.ReplaceAllString(found, "") })
	}
	return line
}

// ParseMarkdown reads a TASK.md: prose is the goal; each list item under `## Steps` is a step; a `check: command` below it proves it.
//
// `- [ ]` items are steps wherever they are. Without a Steps heading and without those, a list with checks is the list of steps. What
// cannot be understood stays in the goal or in the step it follows: nothing a person sees in the file may get lost.
func ParseMarkdown(text string) (string, []Item) {
	raw := slices.DeleteFunc(py.Splitlines(text), IsDraft) // what is in a code block is taken as it is
	lines := slices.Clone(raw)
	for n := range lines {
		lines[n] = seen(lines[n])
	}
	items := make([]*py.Match, len(lines))
	known, kind, checked := false, "", false // kind: "-" or ".", of the last item before the first check
	example := 0                             // the line after a code block or a comment: what is in it is no step, and does not tell what the steps are
	for n, line := range lines {
		if n >= example {
			_, _, example = block(raw, lines, n+1)
			example = max(example, comment(lines, n+1))
		}
		if items[n] = listItem.Match(line); across.Match(line) != nil {
			items[n] = nil
		}
		if n < example {
			continue
		}
		known = known || stepsTitle.Match(line) != nil || items[n] != nil && items[n].Has(3)
		if _, is := proof(line); is {
			checked = true
		}
		if items[n] != nil && !checked {
			kind = last(items[n].Group(2))
		}
	}
	if known || !checked {
		kind = ""
	}
	var goal []string
	steps := []Item{}
	level, deep := 0, 0                         // of the Steps heading we are under, 0 = none; how far the step is moved in
	blank, awaited, over := false, false, false // after an empty line; after a line `check:`, the command comes below it; a heading ended the steps
	listed := -1                                // how far the items below a line `check:` are moved in: each of them is a check
	margin := 0                                 // how far the word `check` is moved in, of a line without a command
	prove := func(found string) {
		step := &steps[len(steps)-1]
		step.Check = both(step.Check, found)
	}
	// more: commands in backquotes, each on a line of its own right below a check, are checks as well; the first alone was run, and said SUCCESS
	more := func(n int) int {
		for ; n < len(lines) && items[n] == nil && alone.MatchString(lines[n]); n++ {
			prove(command(lines[n]))
		}
		return n
	}
	for n := 0; n < len(lines); {
		line, item := lines[n], items[n]
		n++
		if end := comment(lines, n); end > 0 { // it stays as text, and nothing in it is a step or a check
			if rows := strings.Join(raw[n-1:end], "\n"); len(steps) > 0 && !over && indent(line[:len(line)-len(py.Lstrip(line))]) > 1 {
				steps[len(steps)-1].Text += "\n" + rows
			} else {
				goal = append(goal, rows)
			}
			n = end
			continue
		}
		if code, mark, end := block(raw, lines, n); end > 0 { // code: no line of it is a heading, a step or a check
			n = end
			switch {
			case awaited:
				prove(script(code))
			case len(steps) > 0 && !over:
				steps[len(steps)-1].Text += "\n" + strings.Join(append(append([]string{py.Strip(line)}, code...), mark), "\n")
			default:
				goal = append(append(append(goal, line), code...), mark)
			}
			awaited, blank, listed = false, false, -1
			continue
		}
		if py.Strip(line) == "" {
			blank = true
			if level == 0 {
				goal = append(goal, line)
			}
			continue
		}
		head, title := heading.Match(line), stepsTitle.Match(line)
		found, check := proof(line)
		if item != nil && (awaited || listed == indent(item.Group(1))) && opens.Match(item.Group(4)) != nil { // "- ```bash" below "check:"
			if below(lines, n, item.Group(4)) {
				n, awaited = n-1, true
				continue
			}
		}
		switch {
		case head != nil || title != nil:
			depth := 6
			if head != nil {
				depth = len(head.Group(1))
			}
			if title != nil {
				level = depth
				break
			}
			if depth <= level { // `### Part 2` is still under `## Steps`
				level = 0
			}
			over = level == 0
			goal = append(goal, hashes.Sub("", line))
		case check && len(steps) > 0 && !over:
			steps[len(steps)-1].NoCommand = true
			if opens.Match(found) != nil { // "check: ```bash": the command is the code block that begins here, or the line below
				if below(lines, n, found) {
					n--
				}
				found = ""
			}
			awaited, blank, listed = found == "", false, -1
			if !awaited {
				found, n = onward(lines, n, found)
				prove(found)
				n = more(n)
			} else if margin = indent(line[:len(line)-len(py.Lstrip(line))]); item != nil {
				margin = indent(line[:len(line)-len(item.Group(4))])
			}
			continue
		case item != nil && (level > 0 || item.Has(3) || kind != "" && last(item.Group(2)) == kind) && (len(steps) == 0 || indent(item.Group(1)) < deep+2):
			words := py.Strip(item.Group(4))
			if emptyBox.MatchString(words) {
				words = ""
			}
			steps = append(steps, Item{Text: words, Ticked: strings.ContainsAny(item.Group(3), "xX")})
			deep, over = indent(item.Group(1)), false
		case item != nil && (awaited || listed == indent(item.Group(1))):
			found, n = onward(lines, n, item.Group(4))
			prove(found)
			awaited, blank, listed = false, false, indent(item.Group(1))
			continue
		case awaited:
			if rows := movedIn(lines, n-1, margin); len(rows) > 1 {
				prove(script(rows))
				n += len(rows) - 1
				break
			}
			found, n = onward(lines, n, line)
			prove(found)
			n = more(n)
		case len(steps) > 0 && !over && (strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "\t") || level > 0 && !blank):
			steps[len(steps)-1].Text += "\n" + py.Strip(line)
		default:
			goal = append(goal, line)
		}
		awaited, blank, listed = false, false, -1
		// "- ```bash": the item opens a code block, and the marks that close it must not open another one
		if item != nil && opens.Match(item.Group(4)) != nil && below(lines, n, item.Group(4)) {
			code, mark, end := block(raw, lines, n)
			rows := strings.Join(append(code, mark), "\n")
			if len(steps) > 0 && !over {
				steps[len(steps)-1].Text += "\n" + rows
			} else {
				goal = append(goal, rows)
			}
			n = end
		}
	}
	for n := range steps {
		steps[n].Text = py.Strip(steps[n].Text)
		steps[n].NoCommand = steps[n].NoCommand && steps[n].Check == ""
	}
	steps = slices.DeleteFunc(steps, func(s Item) bool { return s.Text == "" && s.Check == "" }) // "- [ ]", left by an editor: nothing to do
	whole := py.Strip(strings.Join(goal, "\n"))
	if len(steps) == 0 { // one goal and its check, without any list
		for _, found := range goalChecks(py.Splitlines(whole)) {
			if len(steps) == 0 {
				steps = append(steps, Item{Text: whole})
			}
			prove(found)
		}
	}
	return whole, steps
}

// goalChecks are the commands of a goal that has no list: in backquotes behind "check:", or below it, also in a code block. Without
// those marks it is a sentence ("Check: everything in English"), and what is inside a code block is an example.
func goalChecks(lines []string) (commands []string) {
	awaited := false // after a line `check:`
	for n := 0; n < len(lines); {
		if end := comment(lines, n+1); end > 0 {
			n = end
			continue
		}
		if code, _, end := block(lines, lines, n+1); end > 0 {
			if awaited {
				commands = append(commands, script(code))
			}
			n, awaited = end, false
			continue
		}
		found, check := proof(lines[n])
		switch {
		case check && opens.Match(found) != nil && below(lines, n+1, found):
			awaited = true
			continue // the line is read once more, as the start of the block
		case check:
			awaited = found == "" || opens.Match(found) != nil
			if strings.HasPrefix(found, "`") && !awaited {
				whole, end := onward(lines, n+1, found)
				commands, n = append(commands, whole), end
				continue
			}
		case py.Strip(lines[n]) != "":
			row, waited := py.Strip(lines[n]), awaited
			awaited = false
			if waited && strings.HasPrefix(row, "`") {
				if whole, end := onward(lines, n+1, row); end > n+1 || strings.HasSuffix(row, "`") {
					commands, n = append(commands, whole), end
					continue
				}
			}
		}
		n++
	}
	return commands
}

// below leaves of the line before n only the fence that it ends with, when that fence is closed: then it is read once more, as the start
// of a code block.
func below(lines []string, n int, mark string) bool {
	line := lines[n-1]
	lines[n-1] = line[:len(line)-len(py.Lstrip(line))] + mark
	if _, _, end := block(lines, lines, n); end > 0 {
		return true
	}
	lines[n-1] = line
	return false
}

// comment is the line after the comment of several lines that the line before n opens with `<!--`; 0: there is none, or nothing closes it.
// A person who takes steps out of the file that way does not want them to be worked on.
func comment(lines []string, n int) int {
	if line := py.Strip(lines[n-1]); !strings.HasPrefix(line, "<!--") || strings.Contains(line, "-->") {
		return 0
	}
	for k := n; k < len(lines); k++ {
		if strings.Contains(lines[k], "-->") {
			return k + 1
		}
	}
	return 0
}

func last(text string) string { return text[len(text)-1:] }

// block gives the lines of the code block that the line before n opens, without its own indent, its marks, and the line after it. end 0:
// there is no block, or nothing closes it.
func block(raw, lines []string, n int) (code []string, mark string, end int) {
	open := fence.Match(lines[n-1])
	if open == nil {
		return nil, "", 0
	}
	space, mark := open.Group(1), open.Group(2)
	if mark[0] == '`' && strings.Contains(lines[n-1][len(open.Group(0)):], "`") { // "```npm test``` must pass" is a sentence
		return nil, "", 0
	}
	for k := n; k < len(lines); k++ {
		if last := py.Strip(lines[k]); strings.HasPrefix(last, mark) && strings.Trim(last, mark[:1]) == "" { // the same marks, or more of them
			return code, mark, k + 1
		}
		row := raw[k]
		if head := py.Head(row, len(space)); py.Strip(head) == "" {
			row = row[len(head):]
		}
		code = append(code, row)
	}
	return nil, "", 0
}

// GarbledCheck is the number of the first step whose check did not come through the reading of the file as it is written there: a
// byte that is not UTF-8, as of a file saved as Latin-1, becomes `�`, and `! grep -q caf� out.txt` passes whatever is in the file.
// 0: every check is the one that the person wrote.
func GarbledCheck(path string, steps []Item) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	return GarbledIn(data, steps)
}

// GarbledIn is GarbledCheck for a text that was read already.
func GarbledIn(data []byte, steps []Item) int {
	if utf8.Valid(data) || bytes.HasPrefix(data, []byte{0xff, 0xfe}) || bytes.HasPrefix(data, []byte{0xfe, 0xff}) {
		return 0
	}
	return slices.IndexFunc(steps, func(s Item) bool { return strings.ContainsRune(s.Check, utf8.RuneError) }) + 1
}

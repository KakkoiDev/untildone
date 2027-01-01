package py

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A small backtracking matcher that takes the regular expressions of the Python code as they are. Go's own regexp has no
// lookaround, and its \w \b \s know ASCII only; with it, "überblick.txt" would be another file name here than there.
//
// Supported: literals, classes, ( ) (?: ) | ^ $ \Z \b . \w \d \s and their opposites, * + ? {m,n} greedy and lazy, (?= ) (?! )
// (?<= ) (?<! ), (?i: ), \1 to \9. Offsets are bytes; "." and sets take one character.

// Flags as in Python's re.
const (
	I = 1 << iota // ignore case
	M             // ^ and $ at every line
	S             // . also matches a line break

	asPython // \w and \b know no marks, see IsWord: for the tables that Python made
)

// Regexp is a compiled pattern, safe for use by several goroutines.
type Regexp struct {
	pattern string
	first   node
	groups  int
	flags   int
	limit   int // steps, 0: none
}

// TooLong is the panic of a pattern with a limit.
type TooLong struct{ Pattern string }

// Limited is the same pattern, but one search panics with TooLong after so many steps. Some patterns need them without end for some texts.
func (re *Regexp) Limited(steps int) *Regexp {
	out := *re
	out.limit = steps
	return &out
}

// Match holds the places a pattern matched.
type Match struct {
	text  string
	spans []int
}

type run struct {
	text  string
	spans []int
	left  *int // steps, nil: no limit
	re    *Regexp
}

func (r *run) step() {
	if r.left == nil {
		return
	}
	if *r.left--; *r.left < 0 {
		panic(TooLong{r.re.pattern})
	}
}

// next is what has to match after a node; a node gives it every way it can match itself, best first.
type next func(at int) bool

type node func(r *run, at int, then next) bool

// Compile panics on a pattern it does not know: they are all written in the program.
func Compile(pattern string, flags ...int) *Regexp {
	re := &Regexp{pattern: pattern}
	for _, f := range flags {
		re.flags |= f
	}
	p := &parser{re: re, in: []rune(pattern), flags: re.flags}
	re.first, _ = p.either()
	if p.at < len(p.in) {
		p.fail("unbalanced )")
	}
	return re
}

// Search finds the first match, or nil.
func (re *Regexp) Search(text string) *Match { return re.from(text, 0, re.steps(), false) }

// Match finds a match at the start of the text, or nil.
func (re *Regexp) Match(text string) *Match {
	return re.try(text, 0, re.steps(), func(int) bool { return true })
}

func (re *Regexp) steps() *int {
	if re.limit == 0 {
		return nil
	}
	left := re.limit
	return &left
}

// Fullmatch matches the whole text, or nil.
func (re *Regexp) Fullmatch(text string) *Match {
	return re.try(text, 0, re.steps(), func(end int) bool { return end == len(text) })
}

// FindIter returns every match, one after the other.
func (re *Regexp) FindIter(text string) []*Match {
	var out []*Match
	at, further, left := 0, false, re.steps()
	for at <= len(text) {
		m := re.from(text, at, left, further)
		if m == nil {
			break
		}
		out = append(out, m)
		at, further = m.End(0), m.End(0) == m.Start(0)
	}
	return out
}

// FindAll is findall for a pattern with at most one group: that group, or else the whole match.
func (re *Regexp) FindAll(text string) []string {
	var out []string
	for _, m := range re.FindIter(text) {
		out = append(out, m.Group(min(re.groups, 1)))
	}
	return out
}

// Sub replaces every match with a fixed text (no group references).
func (re *Regexp) Sub(with, text string) string {
	return re.SubFunc(func(*Match) string { return with }, text)
}

// SubFunc replaces every match with what the function gives for it.
func (re *Regexp) SubFunc(with func(*Match) string, text string) string {
	var out strings.Builder
	at := 0
	for _, m := range re.FindIter(text) {
		out.WriteString(text[at:m.Start(0)])
		out.WriteString(with(m))
		at = m.End(0)
	}
	out.WriteString(text[at:])
	return out.String()
}

// Group returns a group's text, "" when it took no part (see Has). Group 0 is the whole match.
func (m *Match) Group(n int) string {
	if !m.Has(n) {
		return ""
	}
	return m.text[m.spans[2*n]:m.spans[2*n+1]]
}

// Has tells whether the group took part in the match.
func (m *Match) Has(n int) bool { return m.spans[2*n] >= 0 }

// Start is a byte offset, -1 for a group that took no part. So is End.
func (m *Match) Start(n int) int { return m.spans[2*n] }

// End is the offset after the group.
func (m *Match) End(n int) int { return m.spans[2*n+1] }

// Escape is re.escape.
func Escape(text string) string {
	var out strings.Builder
	for _, c := range text {
		if strings.ContainsRune("()[]{}?*+-|^$\\.&~# \t\n\r\v\f", c) {
			out.WriteByte('\\')
		}
		out.WriteRune(c)
	}
	return out.String()
}

func (re *Regexp) from(text string, at int, left *int, further bool) *Match {
	for start := at; start <= len(text); {
		if m := re.try(text, start, left, func(end int) bool { return !further || end > at }); m != nil {
			return m
		}
		_, size := utf8.DecodeRuneInString(text[start:])
		start += max(1, size)
	}
	return nil
}

func (re *Regexp) try(text string, at int, left *int, good next) *Match {
	r := &run{text: text, spans: make([]int, 2*re.groups+2), left: left, re: re}
	r.step()
	for n := range r.spans {
		r.spans[n] = -1
	}
	if !re.first(r, at, func(end int) bool { r.spans[1] = end; return good(end) }) {
		return nil
	}
	r.spans[0] = at
	return &Match{text, r.spans}
}

// ---- reading a pattern ----

type parser struct {
	re    *Regexp
	in    []rune
	at    int
	flags int // of the group being read
}

func (p *parser) fail(why string) {
	panic(fmt.Sprintf("py: pattern %q at %d: %s", p.re.pattern, p.at, why))
}

func (p *parser) sees(text string) bool {
	if strings.HasPrefix(string(p.in[p.at:min(len(p.in), p.at+len(text))]), text) {
		p.at += len(text)
		return true
	}
	return false
}

// Each reading function also returns how many characters the node takes, -1 if that varies (a lookbehind needs it).

func (p *parser) either() (node, int) {
	first, width := p.row()
	ways := []node{first}
	for p.sees("|") {
		n, w := p.row()
		ways = append(ways, n)
		if w != width {
			width = -1
		}
	}
	if len(ways) == 1 {
		return first, width
	}
	return func(r *run, at int, then next) bool {
		for _, way := range ways {
			if way(r, at, then) {
				return true
			}
		}
		return false
	}, width
}

func (p *parser) row() (node, int) {
	var nodes []node
	width := 0
	for p.at < len(p.in) && p.in[p.at] != '|' && p.in[p.at] != ')' {
		n, w := p.item()
		nodes = append(nodes, n)
		if width < 0 || w < 0 {
			width = -1
		} else {
			width += w
		}
	}
	return chain(nodes), width
}

func chain(nodes []node) node {
	switch len(nodes) {
	case 0:
		return func(_ *run, at int, then next) bool { return then(at) }
	case 1:
		return nodes[0]
	}
	first, rest := nodes[0], chain(nodes[1:])
	return func(r *run, at int, then next) bool {
		return first(r, at, func(at int) bool { return rest(r, at, then) })
	}
}

func (p *parser) item() (node, int) {
	c, flags := p.in[p.at], p.flags
	var one func(rune) bool // set when the item is exactly one character
	var n node
	width := 0
	switch c {
	case '(':
		n, width = p.group()
	case '^':
		p.at++
		n = place(func(text string, at int) bool { return at == 0 || flags&M != 0 && text[at-1] == '\n' })
	case '$':
		p.at++
		n = place(func(text string, at int) bool {
			return at == len(text) || text[at] == '\n' && (at+1 == len(text) || flags&M != 0)
		})
	case '.':
		p.at++
		one = func(c rune) bool { return c != '\n' || flags&S != 0 }
	case '[':
		one = p.set()
	case '\\':
		p.at++
		if p.sees("b") {
			word := p.word()
			n = place(func(text string, at int) bool {
				before, _ := utf8.DecodeLastRuneInString(text[:at])
				after, _ := utf8.DecodeRuneInString(text[at:])
				return (at > 0 && word(before)) != (at < len(text) && word(after))
			})
		} else if p.sees("Z") {
			n = place(func(text string, at int) bool { return at == len(text) })
		} else if p.at < len(p.in) && p.in[p.at] >= '1' && p.in[p.at] <= '9' {
			n, width = p.again(int(p.in[p.at]-'0')), -1
		} else if one = p.class(); one == nil {
			one = p.same(p.escaped())
		}
	case '*', '+', '?':
		p.fail("nothing to repeat")
	default:
		p.at++
		one = p.same(c)
	}
	if one != nil {
		width = 1
		n = func(r *run, at int, then next) bool {
			c, size := utf8.DecodeRuneInString(r.text[at:])
			return size > 0 && one(c) && then(at+size)
		}
	}
	low, high, some := p.times()
	if !some {
		return n, width
	}
	lazy := p.sees("?")
	if low == high && width >= 0 {
		width *= low
	} else {
		width = -1
	}
	if one != nil {
		return repeatOne(one, low, high, lazy), width
	}
	return repeat(n, low, high, lazy), width
}

// again is \1 to \9: the text of that group once more.
func (p *parser) again(number int) node {
	p.at++
	flags := p.flags
	return func(r *run, at int, then next) bool {
		if r.spans[2*number] < 0 {
			return false
		}
		end := at
		for _, want := range r.text[r.spans[2*number]:r.spans[2*number+1]] {
			c, size := utf8.DecodeRuneInString(r.text[end:])
			if size == 0 || c != want && (flags&I == 0 || unicode.ToLower(c) != unicode.ToLower(want)) {
				return false
			}
			end += size
		}
		return then(end)
	}
}

func place(good func(string, int) bool) node {
	return func(r *run, at int, then next) bool { return good(r.text, at) && then(at) }
}

const noLimit = int(^uint(0) >> 1)

func (p *parser) times() (low, high int, some bool) {
	switch {
	case p.sees("*"):
		return 0, noLimit, true
	case p.sees("+"):
		return 1, noLimit, true
	case p.sees("?"):
		return 0, 1, true
	case p.at < len(p.in) && p.in[p.at] == '{':
		inside, _, closed := strings.Cut(string(p.in[p.at+1:]), "}")
		from, to, two := strings.Cut(inside, ",")
		low, err := strconv.Atoi(from)
		if from == "" && two {
			low, err = 0, nil
		}
		high := low
		if two {
			high = noLimit
			if to != "" {
				var bad error
				if high, bad = strconv.Atoi(to); bad != nil {
					err = bad
				}
			}
		}
		if !closed || err != nil {
			p.fail("not a {m,n}")
		}
		p.at += len(inside) + 2
		return low, high, true
	}
	return 0, 0, false
}

// repeatOne needs no recursion, so a long text costs no stack.
func repeatOne(one func(rune) bool, low, high int, lazy bool) node {
	return func(r *run, at int, then next) bool {
		if lazy {
			for n := 0; ; n++ {
				r.step()
				if n >= low && then(at) {
					return true
				}
				c, size := utf8.DecodeRuneInString(r.text[at:])
				if n >= high || size == 0 || !one(c) {
					return false
				}
				at += size
			}
		}
		end, n := at, 0
		for n < high {
			r.step()
			c, size := utf8.DecodeRuneInString(r.text[end:])
			if size == 0 || !one(c) {
				break
			}
			end += size
			n++
		}
		for ; n >= low; n-- {
			r.step()
			if then(end) {
				return true
			}
			if n > 0 {
				_, size := utf8.DecodeLastRuneInString(r.text[at:end])
				end -= size
			}
		}
		return false
	}
}

func repeat(n node, low, high int, lazy bool) node {
	return func(r *run, at int, then next) bool {
		var again func(at, count int) bool
		again = func(at, count int) bool {
			r.step()
			more := func() bool {
				return count < high && n(r, at, func(end int) bool {
					return (end > at || count < low) && again(end, count+1) // an empty round leads nowhere
				})
			}
			if count < low {
				return more()
			}
			if lazy {
				return then(at) || more()
			}
			return more() || then(at)
		}
		return again(at, 0)
	}
}

func (p *parser) group() (node, int) {
	p.at++
	look, ahead, not := false, false, false
	number := 0
	switch {
	case p.sees("?:"):
	case p.sees("?i:"):
		defer func(before int) { p.flags = before }(p.flags)
		p.flags |= I
	case p.sees("?="):
		look, ahead = true, true
	case p.sees("?!"):
		look, ahead, not = true, true, true
	case p.sees("?<="):
		look = true
	case p.sees("?<!"):
		look, not = true, true
	case p.sees("?"):
		p.fail("unknown group")
	default:
		p.re.groups++
		number = p.re.groups
	}
	n, width := p.either()
	if !p.sees(")") {
		p.fail("missing )")
	}
	if look {
		if !ahead && width < 0 {
			p.fail("a lookbehind needs a fixed width")
		}
		return around(n, width, ahead, not), 0
	}
	if number == 0 {
		return n, width
	}
	return func(r *run, at int, then next) bool {
		return n(r, at, func(end int) bool {
			from, to := r.spans[2*number], r.spans[2*number+1]
			r.spans[2*number], r.spans[2*number+1] = at, end
			if then(end) {
				return true
			}
			r.spans[2*number], r.spans[2*number+1] = from, to
			return false
		})
	}, width
}

func around(n node, width int, ahead, not bool) node {
	return func(r *run, at int, then next) bool {
		start, enough := at, true
		if !ahead {
			for i := 0; i < width && enough; i++ {
				_, size := utf8.DecodeLastRuneInString(r.text[:start])
				start, enough = start-size, size > 0
			}
		}
		found := enough && n(r, start, func(end int) bool { return ahead || end == at })
		return found != not && then(at)
	}
}

func (p *parser) word() func(rune) bool {
	if p.flags&asPython != 0 {
		return isWordInPython
	}
	return IsWord
}

// class reads \w \d \s and their opposites, after the backslash.
func (p *parser) class() func(rune) bool {
	var in func(rune) bool
	switch unicode.ToLower(p.in[p.at]) {
	case 'w':
		in = p.word()
	case 'd':
		in = unicode.IsDigit
	case 's':
		in = IsSpace
	default:
		return nil
	}
	p.at++
	if unicode.IsUpper(p.in[p.at-1]) {
		return func(c rune) bool { return !in(c) }
	}
	return in
}

func (p *parser) escaped() rune {
	c := p.in[p.at]
	p.at++
	if known, ok := map[rune]rune{'n': '\n', 't': '\t', 'r': '\r', 'f': '\f', 'v': '\v', '0': 0}[c]; ok {
		return known
	}
	if c == 'x' {
		code, err := strconv.ParseInt(string(p.in[p.at:p.at+2]), 16, 32)
		if err != nil {
			p.fail("not a \\x")
		}
		p.at += 2
		return rune(code)
	}
	if c < 128 && (unicode.IsLetter(c) || unicode.IsDigit(c)) {
		p.fail("unknown escape")
	}
	return c
}

func (p *parser) set() func(rune) bool {
	p.at++
	flags, not := p.flags, p.sees("^")
	var parts []func(rune) bool
	for first := true; first || !p.sees("]"); first = false {
		if p.at >= len(p.in) {
			p.fail("missing ]")
		}
		read := func() (rune, func(rune) bool) {
			c := p.in[p.at]
			p.at++
			if c != '\\' {
				return c, nil
			}
			if in := p.class(); in != nil {
				return 0, in
			}
			return p.escaped(), nil
		}
		from, in := read()
		if in != nil {
			parts = append(parts, in)
			continue
		}
		if p.at+1 < len(p.in) && p.in[p.at] == '-' && p.in[p.at+1] != ']' {
			p.at++
			to, _ := read()
			parts = append(parts, func(c rune) bool { return from <= c && c <= to })
			continue
		}
		parts = append(parts, p.same(from))
	}
	return func(c rune) bool {
		in := func(c rune) bool {
			for _, part := range parts {
				if part(c) {
					return true
				}
			}
			return false
		}
		found := in(c)
		if !found && flags&I != 0 {
			low := unicode.ToLower(c)
			found = in(low) || in(unicode.ToUpper(low))
		}
		return found != not
	}
}

// same matches one character, with Python's idea of "the same letter" (the four i's of Turkish are one).
func (p *parser) same(want rune) func(rune) bool {
	if p.flags&I == 0 || !unicode.IsLetter(want) {
		return func(c rune) bool { return c == want }
	}
	all := map[rune]bool{want: true}
	for c := unicode.SimpleFold(want); c != want; c = unicode.SimpleFold(c) {
		all[c] = true
	}
	if strings.ContainsRune("iIıİ", want) {
		all['i'], all['I'], all['ı'], all['İ'] = true, true, true, true
	}
	return func(c rune) bool { return all[c] }
}

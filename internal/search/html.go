package search

import (
	"fmt"
	"html"
	"mime"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/KakkoiDev/untildone/internal/guard"
)

// The standard library has no parser for HTML. This one only tells tags from text, and it has to survive what strangers write: each
// loop below goes over the page once, or a fixed number of times, so that 2 MB of nonsense cannot keep us busy.

type token struct {
	kind   byte   // '<' a tag begins, '/' it ends, 't' text
	name   string // of the tag, in small letters
	text   string // of 't', and what is inside <title> and the like; entities are not decoded yet
	attrs  [][2]string
	closed bool // <br/>
}

func (t *token) attr(name string) string {
	for _, a := range t.attrs {
		if strings.EqualFold(a[0], name) {
			return html.UnescapeString(a[1])
		}
	}
	return ""
}

func (t *token) hasClass(class string) bool {
	for _, c := range strings.Fields(t.attr("class")) {
		if c == class {
			return true
		}
	}
	return false
}

var unseen = regexp.MustCompile(`(?i)display\s*:\s*none|visibility\s*:\s*hidden|font-size\s*:\s*0(?:[a-z%]*\s*(?:!\s*important\s*)?(?:;|$))|opacity\s*:\s*0(?:\.0*)?\s*(?:!\s*important\s*)?(?:;|$)`)

// hidden: a person who looks at the page does not see this. Words for a model alone are put there.
func (t *token) hidden() bool {
	for _, a := range t.attrs {
		switch strings.ToLower(a[0]) {
		case "hidden":
			return true
		case "aria-hidden":
			return strings.EqualFold(a[1], "true") && !t.closed // for those who listen; <i aria-hidden="true"/> is a picture, and people see what follows
		case "style":
			if unseen.MatchString(html.UnescapeString(a[1])) {
				return true
			}
		}
	}
	return false
}

// shown: a <dialog open> is a part of the page.
func (t *token) shown() bool {
	return t.name == "dialog" && slices.ContainsFunc(t.attrs, func(a [2]string) bool { return strings.EqualFold(a[0], "open") })
}

type scanner struct {
	page    string
	pos     int
	missing map[string]bool // tags of raw that are not closed any more from here on, so that nobody looks for them again
}

// raw: inside these a "<" means nothing.
var raw = map[string]bool{"script": true, "style": true, "title": true, "textarea": true, "iframe": true, "noembed": true, "xmp": true}

const blank = " \t\r\n\f"

func letter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }

// next is the next piece of the page, false at the end.
func (s *scanner) next() (token, bool) {
	for s.pos < len(s.page) {
		rest := s.page[s.pos:]
		if rest[0] != '<' {
			return s.words(rest, 0), true
		}
		switch {
		case len(rest) > 1 && letter(rest[1]):
			return s.tag('<', 1)
		case len(rest) > 2 && rest[1] == '/' && letter(rest[2]):
			return s.tag('/', 2)
		case strings.HasPrefix(rest, "<!--"):
			s.after(2, "-->")
		case len(rest) > 1 && strings.IndexByte("!?/", rest[1]) >= 0:
			s.after(1, ">")
		default:
			return s.words(rest, 1), true // "a < b"
		}
	}
	return token{}, false
}

func (s *scanner) words(rest string, from int) token {
	end := strings.IndexByte(rest[from:], '<')
	if end < 0 {
		end = len(rest) - from
	}
	s.pos += from + end
	return token{kind: 't', text: rest[:from+end]}
}

// after moves behind the next mark, or to the end when there is none.
func (s *scanner) after(skip int, mark string) {
	at := strings.Index(s.page[s.pos+skip:], mark)
	if at < 0 {
		s.pos = len(s.page)
		return
	}
	s.pos += skip + at + len(mark)
}

func (s *scanner) tag(kind byte, skip int) (token, bool) {
	p, i := s.page, s.pos+skip
	upTo := func(marks string) string {
		start := i
		for i < len(p) && strings.IndexByte(marks, p[i]) < 0 {
			i++
		}
		return p[start:i]
	}
	over := func(marks string) {
		for i < len(p) && strings.IndexByte(marks, p[i]) >= 0 {
			i++
		}
	}
	t := token{kind: kind, name: strings.ToLower(upTo(blank + "/>"))}
	for {
		over(blank + "/")
		if i >= len(p) {
			s.pos = len(p) // the page ends inside a tag: nothing more to see
			return token{}, false
		}
		if p[i] == '>' {
			t.closed = p[i-1] == '/'
			i++
			break
		}
		start := i
		if p[i] == '=' {
			i++
		}
		upTo(blank + "/>=")
		name, value := p[start:i], ""
		over(blank)
		if i < len(p) && p[i] == '=' {
			i++
			over(blank)
			if i < len(p) && (p[i] == '"' || p[i] == '\'') {
				quote := p[i : i+1]
				i++
				value = upTo(quote)
				i++
			} else {
				value = upTo(blank + ">")
			}
		}
		t.attrs = append(t.attrs, [2]string{name, value})
	}
	s.pos = i
	if kind == '<' && raw[t.name] {
		if end := s.close(t.name); end >= 0 {
			t.text, s.pos = p[i:end], end
		} else if t.name == "script" || t.name == "style" {
			s.pos = len(p)
		}
	}
	return t, true
}

// close is where </name begins, -1 if nowhere.
func (s *scanner) close(name string) int {
	if s.missing[name] {
		return -1
	}
	for at := s.pos; ; at += 2 {
		found := strings.Index(s.page[at:], "</")
		if found < 0 {
			if s.missing == nil {
				s.missing = map[string]bool{}
			}
			s.missing[name] = true
			return -1
		}
		at += found
		end := at + 2 + len(name)
		if end <= len(s.page) && strings.EqualFold(s.page[at+2:end], name) && (end == len(s.page) || !letter(s.page[end])) {
			return at
		}
	}
}

// inside gives the text up to the end of the tag that has just begun, on one line.
func (s *scanner) inside(name string) string {
	var b strings.Builder
	for depth := 1; ; {
		here := s.pos
		t, more := s.next()
		if !more {
			break
		}
		if t.kind == 't' {
			b.WriteString(html.UnescapeString(t.text))
			continue
		}
		if t.name == name {
			if t.kind == '/' {
				depth--
			} else if name == "a" {
				depth = 0 // links are never inside each other: this one was not closed
			} else {
				depth++
			}
			if depth == 0 {
				if t.kind == '<' {
					s.pos = here
				}
				break
			}
		}
		if !inline[t.name] {
			b.WriteByte(' ')
		}
	}
	return oneLine(b.String())
}

// ends is where each tag that is closed has its end: from the place behind the one tag to the place behind the other. One walk over
// the page finds them all; to look for each end on its own, a page of tags that are never closed would be read again for every one.
// The end of a <p>, an <li>, a cell and the like need not be written: each also ends where the next one of its kind begins (a <p>: any block), and
// where the block that it is in ends, or the page.
func ends(page string) map[int]int {
	s, out, open := &scanner{page: page}, map[int]int{}, map[string][]int{}
	last := func(name string) int {
		if stack := open[name]; len(stack) > 0 {
			return stack[len(stack)-1]
		}
		return -1
	}
	end := func(name string, at int) { out[last(name)], open[name] = at, open[name][:len(open[name])-1] }
	for {
		at := s.pos
		t, more := s.next()
		if !more {
			for name := range endless {
				for _, begun := range open[name] {
					out[begun] = len(page)
				}
			}
			return out
		}
		for name, e := range endless {
			switch {
			case t.kind == '<' && e.next[t.name] && last(name) >= 0:
				if !slices.ContainsFunc(e.within, func(list string) bool { return last(list) > last(name) }) {
					end(name, at)
				}
			case t.kind == '/' && t.name != name && blocks[t.name] && last(t.name) >= 0:
				for last(name) > last(t.name) {
					end(name, at)
				}
			}
		}
		if t.kind == '<' && (!t.closed || t.hidden()) { // a browser takes the "/" of <div hidden/> for nothing
			open[t.name] = append(open[t.name], s.pos)
		} else if t.kind == '/' && last(t.name) >= 0 {
			end(t.name, s.pos)
		}
	}
}

func set(names string) map[string]bool {
	out := map[string]bool{}
	for _, name := range strings.Fields(names) {
		out[name] = true
	}
	return out
}

var (
	// not what the page is about, and what no browser draws: the words in a <canvas>, a <video> or an <audio> are for a browser that cannot show
	// the thing, a <datalist> is no part of the page, the <annotation> of a formula is its source, and a <dialog> is closed unless it says `open`
	dropped = set("nav header footer svg noscript template button select canvas video audio datalist annotation dialog")
	// these begin a line
	lines = set(`p div br li ul ol dl dt dd tr table h1 h2 h3 h4 h5 h6 section article main aside figure figcaption pre blockquote hr
		form fieldset details summary address option body`)
	// these end a <p>
	blocks = set(`p div ul ol li dl dt dd table h1 h2 h3 h4 h5 h6 section article main aside figure figcaption pre blockquote hr form fieldset details
		summary address nav header footer td th tr tbody thead tfoot`)
	// those whose end need not be written: what ends one when it begins, unless a list or table of its own has begun in it
	endless = map[string]struct {
		next   map[string]bool
		within []string
	}{
		"p": {blocks, nil}, "li": {set("li"), []string{"ul", "ol"}}, "dt": {set("dt dd"), []string{"dl"}}, "dd": {set("dt dd"), []string{"dl"}},
		"td": {set("td th tr tbody tfoot"), []string{"table"}}, "th": {set("td th tr tbody tfoot"), []string{"table"}}, "tr": {set("tr tbody tfoot"), []string{"table"}},
		"option": {set("option optgroup"), []string{"select"}},
	}
	// a word can go on through these; all others are a space
	inline = set("a b i u s em strong span code sub sup font mark small abbr var kbd samp cite q ins del big tt wbr time data bdi bdo")
)

var unbroken = strings.NewReplacer("\n", " ", "\r", " ")

// pageText is what a person would read on the page, with its title first.
func pageText(page string) string {
	s := &scanner{page: page}
	var title string
	var b strings.Builder
	var pre int
	var bullet bool
	var closed map[int]int    // see ends; made when the first tag is to be dropped
	open := map[string]bool{} // tags of dropped that are never closed: they would take the rest of the page with them
	for {
		t, more := s.next()
		if !more {
			break
		}
		switch {
		case t.kind == 't':
			text := html.UnescapeString(t.text)
			if pre == 0 {
				text = unbroken.Replace(text)
			}
			if bullet && strings.TrimSpace(text) != "" {
				b.WriteString("- ")
				bullet = false
			}
			b.WriteString(text)
		case t.name == "title" && t.kind == '<':
			if title == "" {
				title = oneLine(html.UnescapeString(t.text))
			}
		case t.kind == '<' && (dropped[t.name] && !t.closed && !open[t.name] && !t.shown() || t.hidden() && (!open[t.name] || closed[s.pos] > 0)):
			if closed == nil {
				closed = ends(page)
			}
			if end, is := closed[s.pos]; is {
				s.pos = end
			} else {
				open[t.name] = true
			}
			b.WriteByte('\n')
		case lines[t.name]:
			b.WriteByte('\n')
			if t.name == "li" {
				bullet = t.kind == '<'
			}
			if t.name == "pre" && t.kind == '<' {
				pre++
			} else if t.name == "pre" {
				pre = max(0, pre-1)
			}
		case !inline[t.name]:
			b.WriteByte(' ')
		}
	}
	text := squeeze(b.String())
	if text == "" || title == "" || strings.HasPrefix(text, title) {
		return text // a title alone is no page: the rest is made by scripts
	}
	return title + "\n" + text
}

// squeeze leaves one space between words and no empty lines: a small model has no room for them.
func squeeze(text string) string {
	var b strings.Builder
	for line := range strings.Lines(strings.ReplaceAll(text, "\r", "\n")) {
		if line = oneLine(line); line != "" {
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(line)
		}
	}
	return b.String()
}

// oneLine also takes out what cannot be seen: control characters, which could steer a terminal, and characters that hide or turn text around.
func oneLine(text string) string {
	return strings.Join(strings.Fields(strings.Map(guard.Visible, text)), " ")
}

// cut leaves at most max characters, and no half words. Japanese and Chinese have no spaces, so there any place will do.
func cut(text string, max int) string {
	if len(text) <= max {
		return text
	}
	runes := []rune(text)
	if len(runes) <= max {
		return text
	}
	apart := func(r rune) bool {
		return unicode.IsSpace(r) || unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana) || r == '。' || r == '、'
	}
	end := max
	for end > 0 && !apart(runes[end-1]) && !apart(runes[end]) {
		end--
	}
	if end == 0 {
		end = max // one endless word
	}
	return strings.TrimSpace(string(runes[:end]))
}

var metaCharset = regexp.MustCompile(`(?i)<meta[^>]{0,200}charset\s*=\s*["']?\s*([\w-]+)`)

// decode makes UTF-8 of a page. The old Western sets are easy; for others, such as Shift_JIS, the standard library has no table, and
// an error is better than a page of wrong characters.
func decode(body []byte, header, who string) (string, error) {
	_, params, _ := mime.ParseMediaType(header)
	charset := strings.ToLower(params["charset"])
	if charset == "" {
		if m := metaCharset.FindSubmatch(body[:min(len(body), 4096)]); m != nil {
			charset = strings.ToLower(string(m[1]))
		}
	}
	unknown := func() (string, error) {
		return "", fmt.Errorf("%s is written in the character set %s, which untildone cannot read. Use another page", who, charset)
	}
	if isUTF16(body) {
		charset = "utf-16"
		return unknown()
	}
	if len(body) == largest { // the limit may have cut the last character in two
		for i := 1; i < utf8.UTFMax && i < len(body); i++ {
			if utf8.RuneStart(body[len(body)-i]) {
				if !utf8.FullRune(body[len(body)-i:]) {
					body = body[:len(body)-i]
				}
				break
			}
		}
	}
	text := string(body)
	if strings.HasPrefix(charset, "iso-2022") && strings.Contains(text, "\x1b") {
		return unknown() // looks like plain ASCII, and is not
	}
	if utf8.ValidString(text) {
		return text, nil // whatever it says it is
	}
	switch charset {
	case "", "utf-8", "utf8", "us-ascii":
		return strings.ToValidUTF8(text, "\uFFFD"), nil
	case "iso-8859-1", "latin1", "windows-1252", "cp1252", "iso-8859-15":
		var b strings.Builder
		for _, c := range body {
			if c >= 0x80 && c < 0xa0 {
				b.WriteString(html.UnescapeString(fmt.Sprintf("&#%d;", c))) // browsers read these numbers as windows-1252, and so does Go
			} else {
				b.WriteRune(rune(c))
			}
		}
		return b.String(), nil
	}
	return unknown()
}

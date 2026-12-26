package ui

import (
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
)

// line is one row on the screen, already wrapped and cleaned.
type line struct {
	lead     string // time, mark or indent
	text     string
	leadTone tone
	tone     tone
	cont     bool // goes on from the line above
}

// pager shows a part of a long list of lines. The viewport of Bubbles measures every line whenever one is added, which is too
// slow for 100,000 of them; this one touches only what is visible.
type pager struct {
	lines  []line
	w, h   int
	top    int
	live   bool // follows the end until the reader scrolls up
	follow bool

	query string
	hits  []int
	hit   int
}

var (
	pagerKeys = viewport.DefaultKeyMap()
	toTop     = key.NewBinding(key.WithKeys("g", "home"), key.WithHelp("g", "top"))
	toEnd     = key.NewBinding(key.WithKeys("G", "end"), key.WithHelp("G", "end"))
)

func (p *pager) bottom() int { return max(0, len(p.lines)-p.h) }

func (p *pager) goTo(top int) {
	p.top = max(0, min(top, p.bottom()))
	p.follow = p.live && p.top == p.bottom()
}

func (p *pager) resize(w, h int) {
	p.w, p.h = w, max(h, 0)
	p.settle()
}

func (p *pager) settle() {
	if p.follow {
		p.top = p.bottom()
	}
	p.top = max(0, min(p.top, p.bottom()))
}

func (p *pager) set(lines []line) {
	p.lines = lines
	p.settle()
}

func (p *pager) key(msg tea.KeyPressMsg) bool {
	switch {
	case key.Matches(msg, pagerKeys.Up):
		p.goTo(p.top - 1)
	case key.Matches(msg, pagerKeys.Down):
		p.goTo(p.top + 1)
	case key.Matches(msg, pagerKeys.PageUp):
		p.goTo(p.top - max(1, p.h-1))
	case key.Matches(msg, pagerKeys.PageDown):
		p.goTo(p.top + max(1, p.h-1))
	case key.Matches(msg, pagerKeys.HalfPageUp):
		p.goTo(p.top - max(1, p.h/2))
	case key.Matches(msg, pagerKeys.HalfPageDown):
		p.goTo(p.top + max(1, p.h/2))
	case key.Matches(msg, toTop):
		p.goTo(0)
	case key.Matches(msg, toEnd):
		p.goTo(p.bottom())
	default:
		return false
	}
	return true
}

// find lists the lines that hold the query, also where it was broken over two lines.
func find(lines []line, query string) []int {
	query = strings.ToLower(query)
	if query == "" {
		return nil
	}
	var hits []int
	low := ""
	for i := range lines {
		if i == 0 || low == "" {
			low = strings.ToLower(lines[i].text)
		}
		next := ""
		if i+1 < len(lines) {
			next = strings.ToLower(lines[i+1].text)
		}
		hit := strings.Contains(low, query)
		if !hit && next != "" && lines[i+1].cont {
			hit = across(low, next, query)
		}
		if hit {
			hits = append(hits, i)
		}
		low = next
	}
	return hits
}

func across(a, b, query string) bool {
	a = a[max(0, len(a)-len(query)):]
	b = b[:min(len(b), len(query))]
	if strings.Contains(b, query) {
		return false // the next line has it by itself
	}
	return strings.Contains(a+b, query) || strings.Contains(a+" "+b, query)
}

// found takes the result of a search and goes to the first hit at or after the line at the top.
func (p *pager) found(query string, hits []int) {
	p.query, p.hits, p.hit = query, hits, 0
	for i, at := range hits {
		if at >= p.top {
			p.hit = i
			break
		}
	}
	p.showHit()
}

func (p *pager) nextHit(by int) {
	if n := len(p.hits); n > 0 {
		p.hit = (p.hit + by + n) % n
		p.showHit()
	}
}

func (p *pager) showHit() {
	if len(p.hits) == 0 {
		return
	}
	if at := p.hits[p.hit]; at < p.top || at >= p.top+p.h {
		p.goTo(at - p.h/3)
	}
	p.follow = false
}

func (p *pager) view(t *theme) string {
	var b strings.Builder
	current := -1
	if len(p.hits) > 0 {
		current = p.hits[p.hit]
	}
	for i := p.top; i < min(p.top+p.h, len(p.lines)); i++ {
		if i > p.top {
			b.WriteByte('\n')
		}
		l := p.lines[i]
		lead := cut(l.lead, p.w)
		if i == current {
			b.WriteString(t.accent.Render(lead))
		} else if lead != "" {
			b.WriteString(t.tone(l.leadTone).Render(lead))
		}
		text := cut(l.text, p.w-width(lead))
		if p.query != "" {
			b.WriteString(mark(text, p.query, l.tone, t))
		} else if text != "" {
			b.WriteString(t.tone(l.tone).Render(text))
		}
	}
	return b.String()
}

func mark(text, query string, k tone, t *theme) string {
	low := strings.ToLower(text)
	query = strings.ToLower(query)
	if len(low) != len(text) || !strings.Contains(low, query) {
		return t.tone(k).Render(text)
	}
	var b strings.Builder
	for {
		at := strings.Index(low, query)
		if at < 0 {
			break
		}
		if at > 0 {
			b.WriteString(t.tone(k).Render(text[:at]))
		}
		b.WriteString(t.found.Render(text[at : at+len(query)]))
		text, low = text[at+len(query):], low[at+len(query):]
	}
	if text != "" {
		b.WriteString(t.tone(k).Render(text))
	}
	return b.String()
}

package ui

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
)

// feed reads a growing file of the engine piece by piece and lays it out as lines. Both happen in commands, so a big one never
// holds up a key.
type feed[T any] struct {
	page  screen
	now   func() time.Time
	fetch func(after int64) ([]T, int64, error)
	paint func(items []T, before *T, w int) []line
	size  func(*T) int // about the memory it takes, with its lines

	items   []T
	sizes   int
	gone    int  // so many old ones were dropped
	redo    bool // they are still in the pager
	next    int64
	epoch   int // rises when what was read is thrown away
	reading poll
	loaded  bool
	err     string

	pager  pager
	laid   int // so many items are in the pager, at width laidW
	laidW  int
	laying bool
	wanted string // the search
}

// A night of work writes more than a screen should hold. Beyond this many bytes the oldest entries are dropped. It is enough for
// 100,000 lines, which take about 18 MB.
const feedLimit = 26 << 20

const leftOut = "Earlier entries are left out here. All of them are in the folder .untildone."

type (
	readMsg[T any] struct {
		epoch int
		after int64
		items []T
		next  int64
		err   error
	}
	laidMsg[T any] struct {
		epoch, w, from, upTo, gone int
		redo                       bool
		lines                      []line
	}
	hitsMsg[T any] struct {
		query string
		hits  []int
		n     int
	}
)

func (f *feed[T]) reset() {
	f.items, f.next, f.laid, f.laidW, f.loaded = nil, 0, 0, 0, false
	f.sizes, f.gone, f.redo = 0, 0, false
	f.epoch++
	f.pager.set(nil)
	f.pager.hits = nil
}

func (f *feed[T]) read() tea.Cmd {
	if !f.reading.start(false) {
		return nil
	}
	fetch, epoch, after := f.fetch, f.epoch, f.next
	return to(f.page, func() tea.Msg {
		items, next, err := fetch(after)
		return readMsg[T]{epoch, after, items, next, err}
	})
}

func (f *feed[T]) add(items []T) {
	for i := range items {
		f.sizes += f.size(&items[i])
	}
	f.items = append(f.items, items...)
	if f.sizes <= feedLimit {
		return
	}
	n := 0
	for ; n < len(f.items)-1 && f.sizes > feedLimit*3/4; n++ {
		f.sizes -= f.size(&f.items[n])
	}
	f.items = slices.Clone(f.items[n:])
	f.gone += n
	f.laid = max(0, f.laid-n)
	f.redo = true
}

func (f *feed[T]) lay() tea.Cmd {
	from, upTo, w, redo := f.laid, len(f.items), f.pager.w, false
	if w != f.laidW {
		from = 0
	} else if f.redo {
		from, upTo, redo = 0, f.laid, true // first the same lines without the dropped ones, so that the reader stays in place
	}
	if f.laying || w <= 0 || from == upTo && !redo {
		return nil
	}
	f.laying = true
	var before *T
	if from > 0 {
		before = &f.items[from-1]
	}
	items, epoch, paint, gone := f.items[from:upTo:upTo], f.epoch, f.paint, f.gone
	return to(f.page, func() tea.Msg {
		lines := paint(items, before, w)
		if gone > 0 && from == 0 {
			b := painter{w: w}
			b.add(" ", plain, leftOut, dim)
			b.gap()
			lines = append(b.out, lines...)
		}
		return laidMsg[T]{epoch, w, from, upTo, gone, redo, lines}
	})
}

func (f *feed[T]) search(query string) tea.Cmd {
	f.wanted = query
	if query == "" {
		f.pager.query, f.pager.hits = "", nil
		return nil
	}
	lines := f.pager.lines[:len(f.pager.lines):len(f.pager.lines)]
	return to(f.page, func() tea.Msg { return hitsMsg[T]{query, find(lines, query), len(lines)} })
}

func (f *feed[T]) update(msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case readMsg[T]:
		f.reading.done(f.now())
		if msg.epoch != f.epoch {
			return f.page.tick() // and not read(): the record of this task may be gone, and what is there now is of another one
		}
		f.err = ""
		if msg.err != nil {
			f.err = sentence(msg.err)
			return nil
		}
		if msg.next < msg.after { // the file was replaced
			f.reset()
			if msg.next == 0 {
				return f.read()
			}
		}
		f.next, f.loaded = msg.next, true
		f.add(msg.items)
	case laidMsg[T]:
		f.laying = false
		if msg.epoch != f.epoch || msg.gone != f.gone {
			return nil
		}
		f.redo = false
		p := &f.pager
		if msg.from > 0 {
			p.set(append(p.lines, msg.lines...))
		} else {
			top := 0
			if n := len(p.lines); n > 0 {
				top = p.top * len(msg.lines) / n
			}
			if msg.redo {
				top = max(0, len(msg.lines)-(len(p.lines)-p.top))
			}
			p.top, p.hits = top, nil
			p.set(msg.lines)
		}
		f.laid, f.laidW = msg.upTo, msg.w
		if f.wanted != "" && f.laid == len(f.items) {
			return f.search(f.wanted)
		}
	case hitsMsg[T]:
		if msg.query != f.wanted || msg.n > len(f.pager.lines) {
			return nil
		}
		if msg.query == f.pager.query && f.pager.hits != nil { // more lines came: stay where the reader is
			f.pager.hits = msg.hits
			f.pager.hit = min(f.pager.hit, max(0, len(msg.hits)-1))
			return nil
		}
		f.pager.found(msg.query, msg.hits)
		if f.pager.hits == nil {
			f.pager.hits = []int{}
		}
	}
	return nil
}

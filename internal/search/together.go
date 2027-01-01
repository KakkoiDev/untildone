package search

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Noter is a Web that may have to change its ways. After a Search, Note says in one sentence for the user what changed and why; "" is
// for no change.
type Noter interface{ Note() string }

// source is one search engine among several. weight is how much a place in its list counts: documentation and ready
// projects count more than what knows questions or articles.
type source struct {
	Web
	weight float64
	strict bool // it also gives what has little to do with the words, so at least half of them have to be there
}

// together asks several search engines at the same time and makes one list of what they find, as SearXNG does, but inside this program:
// there is nothing to install. One that refuses or is silent is missed, no more. One that refuses is not asked again as long as this
// lives: make one, and keep it.
type together struct {
	*web
	hub     *gitHub
	stack   *stackOverflow
	sources []*source

	lock    sync.Mutex
	refused map[*source]string // why
}

func newTogether(w *web, base *url.URL) *together {
	half := *w
	half.limit /= 2 // for each: the slow one must not take the time of the others
	t := &together{web: w, hub: newGitHub(w, base), stack: newStackOverflow(w, base), refused: map[*source]string{}}
	hub, stack := *t.hub, *t.stack
	hub.web, stack.web = &half, &half
	t.sources = []*source{
		{newContext7(&half, base), 1, false},
		{&hub, 1, false},
		{&stack, 0.6, true},
		{newHackerNews(&half, base), 0.6, true},
		{newWikipedia(&half, base), 0.5, true},
	}
	return t
}

// asked are the ones that are still asked.
func (t *together) asked() (out []*source) {
	t.lock.Lock()
	defer t.lock.Unlock()
	for _, s := range t.sources {
		if t.refused[s] == "" {
			out = append(out, s)
		}
	}
	return out
}

// Name names those that are really asked.
func (t *together) Name() string {
	names := []string{}
	for _, s := range t.asked() {
		names = append(names, s.Name())
	}
	switch last := len(names) - 1; {
	case last < 0:
		return "no search engine"
	case last == 0:
		return names[0]
	default:
		return strings.Join(names[:last], ", ") + " and " + names[last]
	}
}

func (t *together) Note() string {
	others := len(t.asked()) > 0
	t.lock.Lock()
	defer t.lock.Unlock()
	var out []string
	for _, s := range t.sources {
		if why := t.refused[s]; why != "" {
			out = append(out, s.Name()+" "+why)
		}
	}
	if len(out) == 0 {
		return ""
	}
	if !others {
		return strings.Join(out, "; ")
	}
	return strings.Join(out, "; ") + ". The others are asked"
}

// Read knows where a project has its README and a question its answers; any other page is read as it is.
func (t *together) Read(ctx context.Context, address string, maxChars int) (string, error) {
	ctx, cancel := t.within(ctx) // one limit for both ways together
	defer cancel()
	if id := t.stack.question(address); id != "" {
		if text, err := t.stack.answers(ctx, id, maxChars); text != "" || ctx.Err() != nil {
			return text, err
		}
	}
	return t.hub.Read(ctx, address, maxChars)
}

func (t *together) Search(ctx context.Context, query string, max int) ([]Result, error) {
	query, max, err := prepare(query, max)
	if err != nil {
		return nil, err
	}
	all, cancel := t.within(ctx)
	defer cancel()
	asked := t.asked()
	if len(asked) == 0 {
		return nil, &plain{"no search engine answers this network at the moment: " + t.Note(), ErrBlocked}
	}
	found, wrong := make([][]Result, len(asked)), make([]error, len(asked))
	var done sync.WaitGroup
	for i, s := range asked {
		done.Go(func() { found[i], wrong[i] = s.Search(all, query, most) })
	}
	done.Wait()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	good := slices.Contains(wrong, nil)
	for i, err := range wrong {
		switch {
		case errors.Is(err, ErrBlocked):
			t.miss(asked[i], "refused this network (it does that for some)")
		case errors.Is(err, errForm):
			t.miss(asked[i], "gave an answer that untildone does not understand")
		}
	}
	if !good {
		if at := slices.IndexFunc(wrong, func(err error) bool { return errors.Is(err, ErrLimit) }); at >= 0 {
			return nil, wrong[at] // it says when to come back
		}
		return nil, wrong[0]
	}
	return merge(asked, found, query, max), nil
}

func (t *together) miss(s *source, why string) {
	t.lock.Lock()
	defer t.lock.Unlock()
	t.refused[s] = why
}

// merge makes one list. A place in a list counts less the lower it is, and what several engines found adds up. The words of the query
// that are in a result count, too: an engine that does not know the thing gives something else.
func merge(sources []*source, found [][]Result, query string, max int) []Result {
	type entry struct {
		Result
		score float64
	}
	words := strings.FieldsFunc(strings.ToLower(query), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '+' && r != '#' })
	var list []*entry
	at := map[string]*entry{}
	for i, s := range sources {
		for place, r := range found[i] {
			share := shared(words, r)
			if s.strict && share < 0.5 {
				continue
			}
			key := same(r.URL)
			e := at[key]
			if e == nil {
				e = &entry{Result: r}
				at[key] = e
				list = append(list, e)
			} else if len(r.Snippet) > len(e.Snippet) {
				e.Snippet = r.Snippet
			}
			e.score += s.weight * (0.25 + 0.75*share) / float64(5+place)
		}
	}
	slices.SortStableFunc(list, func(a, b *entry) int {
		switch {
		case a.score > b.score:
			return -1
		case a.score < b.score:
			return 1
		}
		return 0
	})
	out := make([]Result, len(list))
	for i, e := range list {
		out[i] = e.Result
	}
	return tidy(out, max)
}

// shared is the share of the words that a result has in it, 0 to 1.
func shared(words []string, r Result) float64 {
	if len(words) == 0 {
		return 1
	}
	text, n := strings.ToLower(r.Title+" "+r.URL+" "+r.Snippet), 0
	for _, word := range words {
		if strings.Contains(text, word) {
			n++
		}
	}
	return float64(n) / float64(len(words))
}

// same is what two addresses of one page have in common: http or https, www or not, a / at the end, and marks of who sent us.
func same(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return address
	}
	query := u.Query()
	for name := range query {
		if strings.HasPrefix(name, "utm_") || name == "ref" {
			query.Del(name)
		}
	}
	out := strings.TrimPrefix(strings.ToLower(u.Host), "www.") + strings.TrimRight(u.EscapedPath(), "/")
	if rest := query.Encode(); rest != "" {
		out += "?" + rest
	}
	return out
}

func when(unix int64) string { return time.Unix(unix, 0).UTC().Format("2006") }

func count(n int, one, more string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%s %s", thousands(n), more)
}

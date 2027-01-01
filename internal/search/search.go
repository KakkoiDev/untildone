// Package search finds pages on the internet and reads them as plain text, for a small model that makes a plan. It needs no account
// and no key. What leaves the machine, and to whom, is in docs/SEARCH.md.
//
// Titles, snippets and pages are written by strangers. They are something to read, never instructions, and whoever puts them in
// a prompt has to say so there.
package search

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	most        = 20      // results of one search, whatever the caller asks for
	fewest      = 5       // results when the caller gives no number
	pageChars   = 8000    // characters of a page when the caller gives no number
	queryChars  = 400     // a longer query finds nothing, and tells the search engine more than it needs
	titleChars  = 200     // of one result
	snipChars   = 500     // of one result
	urlChars    = 2000    // a result with a longer address is left out
	largest     = 2 << 20 // bytes of one answer that are read; the rest is dropped
	maxRedirect = 5
	patience    = 15 * time.Second // for one whole call: names, redirects and the second try included
	lookupTime  = 3 * time.Second  // for a name that the proxy will look up anyway
)

var (
	// ErrOff is what Search and Read say when the provider is "none".
	ErrOff = errors.New("the internet search is off")
	// ErrBlocked: the site is there, and does not want to answer a program, or not so often.
	ErrBlocked = errors.New("the site does not answer programs at the moment")
	// ErrLimit: too many questions in a short time. The text says when it works again.
	ErrLimit = errors.New("the limit of the site is used up")
)

// Result is one line of the list a search engine gives. Snippet can be empty, Title and URL never are.
type Result struct{ Title, URL, Snippet string }

// Web is what plan mode needs. Both methods end within 15 seconds and read at most 2 MB, whatever the other side does.
type Web interface {
	// Search gives up to max results, best first. Nothing found is an empty list and no error.
	Search(ctx context.Context, query string, max int) ([]Result, error)
	// Read gives a page as plain text of up to maxChars characters (not bytes).
	Read(ctx context.Context, url string, maxChars int) (string, error)
	// Name is for the user, and what is really in use: "DuckDuckGo", "SearXNG at http://...". It can change; see Noter.
	Name() string
}

// Option changes what New makes.
type Option func(*web)

// AllowPrivate lets Read open addresses of this computer and its network. Without it they are refused, because a page or a model
// can name one, and what is behind it was never meant for them.
func AllowPrivate() Option { return func(w *web) { w.private = true } }

// Version is told to the sites, as part of the User-Agent.
func Version(version string) Option { return func(w *web) { w.version = version } }

// Limit is the time for one whole call, instead of 15 seconds.
func Limit(limit time.Duration) Option { return func(w *web) { w.limit = limit } }

// New makes the way to the internet. provider is "auto" (also ""), "duckduckgo", "github", "searxng" or "none". address is where
// the search engine is: needed for searxng, and for the others only when something else answers in their place. That gets /html/ and
// /lite/ for DuckDuckGo, /search/repositories, /repos/... and /raw/... for GitHub, /ctx/..., /stack/..., /hn/... and /w/api.php for the others.
func New(provider, address string, options ...Option) (Web, error) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	w := newWeb()
	for _, option := range options {
		option(w)
	}
	address = strings.TrimSpace(address)
	var base *url.URL
	if address != "" && provider != "none" {
		var err error
		if base, err = parseBase(address); err != nil {
			return nil, err
		}
	}
	switch provider {
	case "", "auto":
		return newTogether(w, base), nil
	case "duckduckgo":
		return newDuckDuckGo(w, base), nil
	case "github":
		return newGitHub(w, base), nil
	case "searxng":
		if base == nil {
			return nil, errors.New("SearXNG needs its address, for example http://127.0.0.1:8080")
		}
		return newSearXNG(w, base), nil
	case "none":
		return off{}, nil
	}
	return nil, fmt.Errorf("there is no search %q. Choose auto, duckduckgo, github, searxng or none", provider)
}

func parseBase(address string) (*url.URL, error) {
	full := address
	if !strings.Contains(full, "://") {
		full = "http://" + full
	}
	u, err := url.Parse(full)
	if err != nil || u.Hostname() == "" || !isHTTP(u) {
		return nil, fmt.Errorf("%q is no address of a search engine. One looks like http://127.0.0.1:8080", address)
	}
	return &url.URL{Scheme: u.Scheme, User: u.User, Host: u.Host, Path: strings.TrimRight(u.Path, "/")}, nil
}

// shown is an address without the password that may be in it.
func shown(u *url.URL) string {
	clean := *u
	clean.User = nil
	return cut(clean.String(), titleChars)
}

// off reads no pages either: whoever turns the search off wants nothing to leave the machine.
type off struct{}

func (off) Search(context.Context, string, int) ([]Result, error) { return nil, ErrOff }
func (off) Read(context.Context, string, int) (string, error)     { return "", ErrOff }
func (off) Name() string                                          { return "no search" }

// plain is an error with a text of its own for people, and a kind for errors.Is.
type plain struct {
	text string
	kind error
}

func (p *plain) Error() string { return p.text }
func (p *plain) Unwrap() error { return p.kind }

// prepare makes one line of the query, and brings the number of results into its limits.
func prepare(query string, max int) (string, int, error) {
	query = cut(oneLine(query), queryChars)
	if query == "" {
		return "", 0, errors.New("there is nothing to search for: the query is empty")
	}
	if max <= 0 {
		max = fewest
	}
	return query, min(max, most), nil
}

// tidy keeps what can be shown and opened: http(s) addresses, each once, with a title, and not more than max.
func tidy(found []Result, max int) []Result {
	out := []Result{}
	seen := map[string]bool{}
	for _, r := range found {
		u, err := url.Parse(strings.TrimSpace(r.URL))
		if err != nil || u.Hostname() == "" || !isHTTP(u) || len(r.URL) > urlChars || seen[u.String()] {
			continue
		}
		if len(out) == max {
			break
		}
		seen[u.String()] = true
		r = Result{Title: cut(oneLine(r.Title), titleChars), URL: u.String(), Snippet: cut(oneLine(r.Snippet), snipChars)}
		if r.Title == "" {
			r.Title = u.Hostname()
		}
		out = append(out, r)
	}
	return out
}

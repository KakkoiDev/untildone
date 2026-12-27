package search

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// duckDuckGo reads the two pages DuckDuckGo has for browsers without scripts. They need no key, and there is no promise that they
// stay as they are: hence the second one, and an error, not an empty list, for a page that we do not understand.
type duckDuckGo struct {
	*web
	name  string
	pages []*url.URL
}

func newDuckDuckGo(w *web, base *url.URL) *duckDuckGo {
	if base != nil {
		return &duckDuckGo{web: w, name: "DuckDuckGo at " + shown(base), pages: []*url.URL{base.JoinPath("html/"), base.JoinPath("lite/")}}
	}
	return &duckDuckGo{web: w, name: "DuckDuckGo", pages: []*url.URL{
		{Scheme: "https", Host: "html.duckduckgo.com", Path: "/html/"},
		{Scheme: "https", Host: "lite.duckduckgo.com", Path: "/lite/"},
	}}
}

func (d *duckDuckGo) Name() string { return d.name }

func (d *duckDuckGo) Search(ctx context.Context, query string, max int) ([]Result, error) {
	query, max, err := prepare(query, max)
	if err != nil {
		return nil, err
	}
	ctx, cancel := d.within(ctx)
	defer cancel()
	var first error
	for _, page := range d.pages {
		found, err := d.ask(ctx, page, query)
		if err == nil {
			return tidy(found, max), nil
		}
		// Told to go away, we go: the other door is not for getting around that.
		if errors.Is(err, ErrBlocked) || ctx.Err() != nil {
			return nil, err
		}
		if first == nil {
			first = err
		}
	}
	return nil, first
}

func (d *duckDuckGo) ask(ctx context.Context, page *url.URL, query string) ([]Result, error) {
	u := *page
	u.RawQuery = url.Values{"q": {query}}.Encode()
	got, err := d.get(ctx, &u, home(page), d.name, "", nil)
	if err != nil {
		return nil, err
	}
	const instead = "Wait some minutes, or use a SearXNG of your own"
	if refused(got.status) {
		return nil, &plain{fmt.Sprintf("%s takes us for a robot and does not answer (HTTP %d). %s", d.name, got.status, instead), ErrBlocked}
	}
	if got.status != http.StatusOK {
		return nil, &plain{fmt.Sprintf("%s answered with HTTP %d %s and no results. Try again later", d.name, got.status, http.StatusText(got.status)), errForm}
	}
	text := strings.ToValidUTF8(string(got.body), "\uFFFD")
	found, known := duckResults(text, got.url)
	switch {
	case known:
		return found, nil
	case puzzle(text, query):
		return nil, &plain{fmt.Sprintf("%s asks for a proof that we are no robot, and gives no results. %s", d.name, instead), ErrBlocked}
	case nothing.MatchString(text):
		return nil, nil
	}
	return nil, &plain{d.name + " answered with a page that untildone does not understand; it may have changed. Use a SearXNG of your own until untildone is updated", errForm}
}

// errForm: DuckDuckGo is there, and what it says is neither results nor a refusal.
var errForm = errors.New("not understood")

var nothing = regexp.MustCompile(`(?i)no[- ](more[- ])?results`)

// puzzle: does the page want a person? The page repeats the query, so a word of the query proves nothing.
func puzzle(page, query string) bool {
	page, query = strings.ToLower(page), strings.ToLower(query)
	for _, word := range []string{"anomaly", "captcha", "challenge-form", "bots use duckduckgo", "unusual traffic"} {
		if strings.Contains(page, word) && !strings.Contains(query, word) {
			return true
		}
	}
	return false
}

// duckResults reads both pages: "html" has result__a and result__snippet, "lite" has result-link and result-snippet. known is
// whether there was any result, also when it was only an advertisement.
func duckResults(page string, at *url.URL) (found []Result, known bool) {
	s := &scanner{page: page}
	open := false // is the last result still without a snippet?
	for {
		t, more := s.next()
		if !more {
			return found, known
		}
		if t.kind != '<' {
			continue
		}
		switch {
		case t.name == "a" && (t.hasClass("result__a") || t.hasClass("result-link")):
			known, open = true, false
			if target := duckTarget(t.attr("href"), at); target != "" {
				found = append(found, Result{Title: s.inside("a"), URL: target})
				open = true
			}
		case open && (t.hasClass("result__snippet") || t.hasClass("result-snippet")):
			found[len(found)-1].Snippet = s.inside(t.name)
			open = false
		}
	}
}

// duckTarget is where a link really goes: DuckDuckGo leads through a page of its own, //duckduckgo.com/l/?uddg=TARGET. "" for
// advertisements and for what is no web page.
func duckTarget(href string, at *url.URL) string {
	u, err := at.Parse(strings.TrimSpace(href))
	if err != nil {
		return ""
	}
	theirs := func() bool {
		host := strings.ToLower(u.Hostname())
		return host == "duckduckgo.com" || strings.HasSuffix(host, ".duckduckgo.com") || u.Host == at.Host
	}
	if theirs() && strings.HasSuffix(strings.TrimRight(u.Path, "/"), "/l") {
		if u, err = url.Parse(u.Query().Get("uddg")); err != nil {
			return ""
		}
	}
	if !isHTTP(u) || u.Hostname() == "" || theirs() && strings.HasSuffix(u.Path, "/y.js") {
		return ""
	}
	return u.String()
}

// home is the address of the search engine as the dialer sees it.
func home(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	return net.JoinHostPort(u.Hostname(), port)
}

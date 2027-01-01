package search

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Sites with a door for programs: an API that is open to everybody, without a key.

// door is one such API.
type door struct {
	*web
	name string
	api  *url.URL
}

func newDoor(w *web, base *url.URL, name, path, host string) *door {
	if base != nil {
		return &door{w, name + " at " + shown(base), base.JoinPath(path)}
	}
	return &door{w, name, &url.URL{Scheme: "https", Host: host, Path: "/"}}
}

func (d *door) Name() string { return d.name }

// ask puts one question and reads the JSON that comes back.
func (d *door) ask(ctx context.Context, path string, query url.Values, into any) error {
	ctx, cancel := d.within(ctx)
	defer cancel()
	u := *d.api.JoinPath(path)
	u.RawQuery = query.Encode()
	got, err := d.get(ctx, &u, home(&u), d.name, "application/json", nil)
	if err != nil {
		return err
	}
	said := strings.ToLower(string(got.body[:min(len(got.body), 4096)]))
	switch {
	case got.status == http.StatusTooManyRequests, got.status != http.StatusOK && strings.Contains(said, "throttle"):
		return &plain{fmt.Sprintf("%s takes no more questions for now. Try again later", d.name), ErrLimit}
	case refused(got.status):
		return &plain{fmt.Sprintf("%s does not answer us (HTTP %d)", d.name, got.status), ErrBlocked}
	case got.status != http.StatusOK:
		return fmt.Errorf("%s answered with HTTP %d %s", d.name, got.status, http.StatusText(got.status))
	}
	if err := json.Unmarshal(got.body, into); err != nil {
		return &plain{d.name + " answered with something that untildone does not understand", errForm}
	}
	return nil
}

// stackOverflow finds questions of programmers that were answered.
type stackOverflow struct {
	*door
	site string // the host of the addresses that are questions
}

func newStackOverflow(w *web, base *url.URL) *stackOverflow {
	site := "stackoverflow.com"
	if base != nil {
		site = base.Host
	}
	return &stackOverflow{newDoor(w, base, "Stack Overflow", "stack", "api.stackexchange.com"), site}
}

func (s *stackOverflow) Search(ctx context.Context, query string, max int) ([]Result, error) {
	query, max, err := prepare(query, max)
	if err != nil {
		return nil, err
	}
	var said struct {
		Items []struct {
			Title, Link string
			Score       int
			Answers     int   `json:"answer_count"`
			Created     int64 `json:"creation_date"`
			Tags        []string
		}
	}
	err = s.ask(ctx, "2.3/search/advanced", url.Values{"q": {query}, "site": {"stackoverflow"}, "order": {"desc"}, "sort": {"relevance"}, "answers": {"1"},
		"pagesize": {strconv.Itoa(max)}}, &said)
	if err != nil {
		return nil, err
	}
	var found []Result
	for _, q := range said.Items {
		if q.Score < 1 { // nobody found it useful
			continue
		}
		found = append(found, Result{html.UnescapeString(q.Title), q.Link, fmt.Sprintf("Question of %s on Stack Overflow, %s, %s. About: %s",
			when(q.Created), count(q.Answers, "answer", "answers"), count(q.Score, "vote", "votes"), strings.Join(q.Tags, ", "))})
	}
	return tidy(found, max), nil
}

var questionPath = regexp.MustCompile(`^/(?:questions|q)/(\d{1,12})(?:/|$)`)

// question is the number of the question that an address leads to, or "".
func (s *stackOverflow) question(address string) string {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || !isHTTP(u) || !strings.EqualFold(strings.TrimPrefix(strings.ToLower(u.Host), "www."), s.site) {
		return ""
	}
	if m := questionPath.FindStringSubmatch(u.Path); m != nil {
		return m[1]
	}
	return ""
}

// answers are the two best ones. The page itself does not let programs read it; its API is there for them.
func (s *stackOverflow) answers(ctx context.Context, id string, maxChars int) (string, error) {
	var said struct {
		Items []struct {
			Score int
			Body  string
		}
	}
	err := s.ask(ctx, "2.3/questions/"+id+"/answers", url.Values{"site": {"stackoverflow"}, "order": {"desc"}, "sort": {"votes"}, "pagesize": {"2"}, "filter": {"withbody"}}, &said)
	if err != nil {
		return "", err
	}
	var out []string
	for _, a := range said.Items {
		if text := pageText(a.Body); text != "" {
			out = append(out, fmt.Sprintf("Answer with %s:\n%s", count(a.Score, "vote", "votes"), text))
		}
	}
	if maxChars <= 0 {
		maxChars = pageChars
	}
	return cut(strings.Join(out, "\n\n"), maxChars), nil
}

// hackerNews finds what programmers talked about: tools that are new, and what they say of them.
type hackerNews struct{ *door }

func newHackerNews(w *web, base *url.URL) *hackerNews {
	return &hackerNews{newDoor(w, base, "Hacker News", "hn", "hn.algolia.com")}
}

func (h *hackerNews) Search(ctx context.Context, query string, max int) ([]Result, error) {
	query, max, err := prepare(query, max)
	if err != nil {
		return nil, err
	}
	var said struct {
		Hits []struct {
			Title, URL, ObjectID string
			Points               int
			Created              int64 `json:"created_at_i"`
		}
	}
	// Few points: hardly anybody cared, and much of it is advertisement.
	err = h.ask(ctx, "api/v1/search", url.Values{"query": {query}, "tags": {"story"}, "numericFilters": {"points>20"}, "hitsPerPage": {strconv.Itoa(max)}}, &said)
	if err != nil {
		return nil, err
	}
	var found []Result
	for _, hit := range said.Hits {
		if hit.URL == "" {
			hit.URL = "https://news.ycombinator.com/item?id=" + url.QueryEscape(hit.ObjectID)
		}
		found = append(found, Result{hit.Title, hit.URL, fmt.Sprintf("On Hacker News in %s, %s", when(hit.Created), count(hit.Points, "point", "points"))})
	}
	return tidy(found, max), nil
}

// wikipedia explains what things are, and has lists of programs.
type wikipedia struct {
	*door
	pages *url.URL
}

func newWikipedia(w *web, base *url.URL) *wikipedia {
	if base == nil {
		base = &url.URL{Scheme: "https", Host: "en.wikipedia.org"}
		return &wikipedia{&door{w, "Wikipedia", base}, base.JoinPath("wiki")}
	}
	return &wikipedia{newDoor(w, base, "Wikipedia", "", ""), base.JoinPath("wiki")}
}

var anyTag = regexp.MustCompile(`<[^>]*>`)

func (p *wikipedia) Search(ctx context.Context, query string, max int) ([]Result, error) {
	query, max, err := prepare(query, max)
	if err != nil {
		return nil, err
	}
	var said struct {
		Query struct {
			Search []struct{ Title, Snippet string }
		}
	}
	err = p.ask(ctx, "w/api.php", url.Values{"action": {"query"}, "list": {"search"}, "format": {"json"}, "srsearch": {query}, "srlimit": {strconv.Itoa(min(max, 5))}}, &said)
	if err != nil {
		return nil, err
	}
	var found []Result
	for _, page := range said.Query.Search {
		found = append(found, Result{page.Title + " - Wikipedia", p.pages.JoinPath(url.PathEscape(strings.ReplaceAll(page.Title, " ", "_"))).String(), html.UnescapeString(anyTag.ReplaceAllString(page.Snippet, ""))})
	}
	return tidy(found, max), nil
}

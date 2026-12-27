package search

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// searXNG asks a SearXNG, a search engine that people run themselves (https://docs.searxng.org).
type searXNG struct {
	*web
	base *url.URL
}

func newSearXNG(w *web, base *url.URL) *searXNG {
	base.Path = strings.TrimSuffix(base.Path, "/search") // people copy the address of the page with the results
	return &searXNG{w, base}
}

func (x *searXNG) Name() string { return "SearXNG at " + shown(x.base) }

func (x *searXNG) Search(ctx context.Context, query string, max int) ([]Result, error) {
	query, max, err := prepare(query, max)
	if err != nil {
		return nil, err
	}
	ctx, cancel := x.within(ctx)
	defer cancel()
	u := *x.base.JoinPath("search")
	u.RawQuery = url.Values{"q": {query}, "format": {"json"}}.Encode()
	got, err := x.get(ctx, &u, home(x.base), x.Name(), "", nil)
	if err != nil {
		return nil, err
	}
	const allow = `Its settings.yml has to allow it: under "search:", "formats: [html, json]"`
	switch {
	case got.status == http.StatusForbidden:
		return nil, &plain{x.Name() + " does not give its results to programs (HTTP 403). " + allow, ErrBlocked}
	case refused(got.status):
		return nil, &plain{fmt.Sprintf("%s does not answer us (HTTP %d): too many questions. Wait some minutes, or turn off its limiter", x.Name(), got.status), ErrBlocked}
	case got.status != http.StatusOK:
		return nil, fmt.Errorf("%s answered with HTTP %d %s and no results. Is the address right?", x.Name(), got.status, http.StatusText(got.status))
	}
	var said struct {
		Results *[]struct{ URL, Title, Content string }
	}
	if err := json.Unmarshal(got.body, &said); err != nil || said.Results == nil {
		return nil, fmt.Errorf("%s did not answer in JSON. Is the address right? %s", x.Name(), allow)
	}
	var found []Result
	for _, r := range *said.Results {
		found = append(found, Result{r.Title, r.URL, r.Content})
	}
	return tidy(found, max), nil
}

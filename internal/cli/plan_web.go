package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/KakkoiDev/untildone/internal/plan"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/search"
)

// openWeb makes the way to the web that `plan` uses: nil for "none". It is the one place that knows the real ones.
var openWeb = func(provider, address string) (plan.Web, error) {
	switch {
	case provider == "none":
		return nil, nil
	case provider == "test" && forTests != "":
		return testWeb(address), nil
	}
	return search.New(provider, address, search.Version(Version))
}

// testWeb is a search engine that the tests in tests/spec play. Only a program that was built for tests takes it.
type testWeb string

func (w testWeb) Name() string { return "a test server" }

func (w testWeb) get(ctx context.Context, address string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("it answers HTTP %d", res.StatusCode)
	}
	return io.ReadAll(io.LimitReader(res.Body, 1<<20))
}

func (w testWeb) Search(ctx context.Context, query string, most int) (found []plan.Result, err error) {
	body, err := w.get(ctx, string(w)+"/search?q="+url.QueryEscape(query))
	if err != nil {
		return nil, err
	}
	err = json.Unmarshal(body, &found)
	return found[:min(most, len(found))], err
}

func (w testWeb) Read(ctx context.Context, address string, most int) (string, error) {
	body, err := w.get(ctx, address)
	return py.Head(string(body), most), err
}

package search

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

func TestGitHubGivesProjectsWithWhatTellsALivingOneFromADeadOne(t *testing.T) {
	list := file(t, "github.json")
	server := serve(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/search/repositories" || q.Get("q") != "ocr python" || q.Get("sort") != "stars" || q.Get("per_page") != "5" ||
			r.Header.Get("Accept") != "application/vnd.github+json" || r.Header.Get("Authorization") != "" {
			t.Errorf("asked for %s with %v", r.URL, r.Header)
		}
		fmt.Fprint(w, list)
	})
	got, err := web1(t, "github", server.URL).Search(t.Context(), "ocr python", 5)
	if err != nil || len(got) != 3 {
		t.Fatal(got, err)
	}
	want := Result{"opendatalab/MinerU", "https://github.com/opendatalab/MinerU",
		"Transforms complex documents like PDFs and Office docs into LLM-ready markdown/JSON for your Agentic workflows. 86,641 stars, last change 2026-12-27, Python, a licence of its own"}
	if got[0] != want {
		t.Errorf("%q", got[0])
	}
	if s := got[1].Snippet; !strings.HasSuffix(s, " 85,270 stars, last change 2024-05-10, Python, no licence stated") || utf8.RuneCountInString(s) > snipChars {
		t.Errorf("a description of a page took the facts away: %q", s)
	}
	if s := got[2].Snippet; !strings.HasSuffix(s, "high accuracy. 41,357 stars, last change 2026-12-23, Python, licence Apache-2.0, archived: no longer maintained") {
		t.Errorf("%q", s)
	}
	if s := (project{Stars: 1}).snippet(); s != "1 star, no licence stated" {
		t.Errorf("of a project that says nothing: %q", s)
	}
}

func TestASentenceIsAskedAgainAsKeywords(t *testing.T) {
	list := file(t, "github.json")
	for _, c := range []struct {
		query string
		asked []string
	}{
		{"What is the best way to read PDF files with Python in 2026?", []string{"What is the best way to read PDF files with Python in 2026?", "read pdf files python"}},
		{"turn an mp3 into text, text, and more", []string{"turn an mp3 into text, text, and more", "turn mp3 text"}},
		{"pdf files with python nothing", []string{"pdf files with python nothing"}}, // five words are no sentence
		{"how do I do it in 2026", []string{"how do I do it in 2026"}},               // nothing left to ask for
	} {
		var asked []string
		server := serve(t, func(w http.ResponseWriter, r *http.Request) {
			if asked = append(asked, r.URL.Query().Get("q")); len(asked) == 1 {
				fmt.Fprint(w, `{"total_count":0,"items":[]}`)
				return
			}
			fmt.Fprint(w, list)
		})
		got, err := web1(t, "github", server.URL).Search(t.Context(), c.query, 5)
		if err != nil || got == nil || (len(got) > 0) != (len(c.asked) > 1) || !reflect.DeepEqual(asked, c.asked) {
			t.Errorf("%q: %q, %v, asked %q", c.query, got, err, asked)
		}
	}
}

func TestGitHubSaysWhenItsLimitIsOver(t *testing.T) {
	soon := fmt.Sprint(time.Now().Add(40 * time.Second).Unix())
	for _, c := range []struct {
		name   string
		status int
		header map[string]string
		body   string
		kind   error
		words  []string
	}{
		{"403 and nothing left", 403, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": soon}, "", ErrLimit, []string{"works again at ", "(in ", "s)"}},
		{"429 with a waiting time", 429, map[string]string{"Retry-After": "90"}, "", ErrLimit, []string{"(in 1m30s)"}},
		{"only words", 403, map[string]string{"X-RateLimit-Remaining": "5"}, `{"message":"You have exceeded a secondary rate limit"}`, ErrLimit, []string{"in about a minute"}},
		{"a time that is over", 403, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": "5"}, "", ErrLimit, []string{"in about a minute"}},
		{"another refusal", 403, map[string]string{"X-RateLimit-Remaining": "5"}, "no", ErrBlocked, []string{"HTTP 403"}},
		{"broken", 500, nil, "", nil, []string{"HTTP 500"}},
		{"no JSON", 200, nil, "<html>", nil, []string{"does not understand"}},
		{"other JSON", 200, nil, "{}", nil, []string{"does not understand"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			server := serve(t, func(w http.ResponseWriter, _ *http.Request) {
				for name, value := range c.header {
					w.Header().Set(name, value)
				}
				w.WriteHeader(c.status)
				fmt.Fprint(w, c.body)
			})
			_, err := web1(t, "github", server.URL).Search(t.Context(), "x", 5)
			says(t, err, append(c.words, "GitHub")...)
			if c.kind != nil && !errors.Is(err, c.kind) || errors.Is(err, ErrLimit) != (c.kind == ErrLimit) {
				t.Errorf("%v", err)
			}
		})
	}
}

const readme = `<!-- logo
 of two lines -->
<h1 align="center">
  <img src="logo.png"
       width="100"/> Tool&nbsp;X
</h1>

[![Build](https://ci.example/badge.svg)](https://ci.example) [![PyPI][pypi-badge]][pypi]
\
![screen](a.png)


Reads **any** [PDF](https://pdf.example), see <https://x.example>. A Vec<T>, and 1 < 2.<br>
- use ` + "`<b>` and `![x](y)`" + `

` + "```python" + `
def f():
    return "<b>"  # <!-- stays -->


print(f())
` + "```" + `
| a | b |
|---|---|
`

const readmeText = `Tool X

Reads **any** [PDF](https://pdf.example), see <https://x.example>. A Vec<T>, and 1 < 2.
- use ` + "`<b>` and `![x](y)`" + `

` + "```python" + `
def f():
    return "<b>"  # <!-- stays -->

print(f())
` + "```" + `
| a | b |
|---|---|`

func TestOfAProjectTheReadmeIsRead(t *testing.T) {
	const byAPI, byFile, page = "/repos/o/r.js/readme", "/raw/o/r.js/HEAD/README.md", "/o/r.js"
	for _, c := range []struct {
		name, address string
		there         map[string]string
		want          string
		asked         []string
	}{
		{"as a file", "/o/r.js", map[string]string{byFile: readme}, readmeText, []string{byFile}},
		{"with a mark and an end that people copy", "/o/r.js.git/?tab=readme#readme", map[string]string{byFile: "hi"}, "hi", []string{byFile}},
		{"under another name", "/o/r.js", map[string]string{byAPI: "hi"}, "hi", []string{byFile, byAPI}},
		{"when the file is empty", "/o/r.js", map[string]string{byFile: "\n", byAPI: "hi"}, "hi", []string{byFile, byAPI}},
		{"or else the page", "/o/r.js", map[string]string{page: "<p>the page"}, "the page", []string{byFile, byAPI, page}},
		{"other pages are pages", "/o/r.js/issues", map[string]string{"/o/r.js/issues": "<p>issues"}, "issues", []string{"/o/r.js/issues"}},
		{"also the one of the owner", "/o", map[string]string{"/o": "<p>owner"}, "owner", []string{"/o"}},
		{"and no way up", "/o/..", map[string]string{"/o/..": "<p>up"}, "up", []string{"/o/.."}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var asked []string
			server := serve(t, func(w http.ResponseWriter, r *http.Request) {
				asked = append(asked, r.URL.Path)
				text, there := c.there[r.URL.Path]
				if !there {
					w.WriteHeader(404)
				}
				if r.URL.Path == byAPI && r.Header.Get("Accept") != "application/vnd.github.raw" {
					t.Error("the API would answer with JSON")
				}
				if strings.HasPrefix(text, "<p>") {
					w.Header().Set("Content-Type", "text/html")
				}
				fmt.Fprint(w, text)
			})
			for _, provider := range []string{"github", "auto"} {
				asked = nil
				got, err := web1(t, provider, server.URL, AllowPrivate()).Read(t.Context(), server.URL+c.address, 0)
				if err != nil || got != c.want || !reflect.DeepEqual(asked, c.asked) {
					t.Errorf("%s: %v, asked %q\n%s", provider, err, asked, got)
				}
			}
		})
	}
}

func TestOnlyAddressesOfGitHubAreProjects(t *testing.T) {
	hub := web1(t, "github", "").(*gitHub)
	for address, want := range map[string]string{
		"https://github.com/o/r": "o/r", "http://www.GitHub.com/o/r/": "o/r", "https://github.com/o/r.git": "o/r",
		"https://gist.github.com/o/r": "/", "https://github.com.example/o/r": "/", "https://example.com/o/r": "/", "https://github.com/o/r/issues": "/",
		"https://github.com/o/%2e%2e": "/", "https://github.com/o/a%2Fb": "/", "git://github.com/o/r": "/",
	} {
		if owner, repo := hub.project(address); owner+"/"+repo != want {
			t.Errorf("%s: %s/%s", address, owner, repo)
		}
	}
}

func TestAReadmeIsCutAndMayHoldNoNonsense(t *testing.T) {
	server, _ := site(t, 200, "text/plain", "one two three")
	if got, err := web1(t, "github", server.URL).Read(t.Context(), server.URL+"/o/r", 9); got != "one two" {
		t.Error(got, err)
	}
	for _, piece := range []string{"<a ", "![", "[![a](b)](c)", "<!--", "`", "```\n", "[]", "&a", "<img src=x>"} {
		start := time.Now()
		markdown(strings.Repeat(piece, largest/len(piece)))
		took := time.Since(start)
		t.Logf("%q: %v", piece, took)
		if took > 30*time.Second {
			t.Errorf("%q took %v", piece, took)
		}
	}
}

// both is DuckDuckGo and GitHub in one server, with a count for each.
func both(t *testing.T, duck, hub http.HandlerFunc) (w Web, ducks, hubs *atomic.Int32) {
	t.Helper()
	ducks, hubs = new(atomic.Int32), new(atomic.Int32)
	server := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/search/repositories" {
			hubs.Add(1)
			hub(w, r)
			return
		}
		ducks.Add(1)
		duck(w, r)
	})
	return web1(t, "", server.URL), ducks, hubs
}

func say(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}
}

func drop(w http.ResponseWriter, _ *http.Request) {
	line, _, _ := w.(http.Hijacker).Hijack()
	_ = line.Close()
}

func TestAutoChangesToGitHubOnceAndSaysWhy(t *testing.T) {
	list := file(t, "github.json")
	for _, c := range []struct {
		name  string
		duck  http.HandlerFunc
		ducks int32
		why   string
	}{
		{"refused", say(202, file(t, "duckduckgo_blocked.html")), 1, "DuckDuckGo refused this network (it does that for some), so the search looks for projects on GitHub instead"},
		{"not reached", drop, 2, "DuckDuckGo could not be reached, so the search looks for projects on GitHub instead"},
		{"not understood", say(200, "<p>new!"), 2, "DuckDuckGo gave an answer that untildone does not understand, so the search looks for projects on GitHub instead"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, ducks, hubs := both(t, c.duck, say(200, list))
			if note := w.(Noter).Note(); note != "" || !strings.HasPrefix(w.Name(), "DuckDuckGo") {
				t.Error("before the first search:", note, w.Name())
			}
			for range 3 {
				if got, err := w.Search(t.Context(), "ocr", 5); err != nil || len(got) != 3 {
					t.Fatal(got, err)
				}
			}
			if ducks.Load() != c.ducks || hubs.Load() != 3 {
				t.Errorf("DuckDuckGo was asked %d times, GitHub %d times", ducks.Load(), hubs.Load())
			}
			if note := w.(Noter).Note(); note != c.why || !strings.HasPrefix(w.Name(), "GitHub") {
				t.Error(note, w.Name())
			}
		})
	}
}

func TestAutoStaysWithDuckDuckGoWhenThatAnswers(t *testing.T) {
	for name, page := range map[string]string{"results": file(t, "duckduckgo_html.html"), "nothing found": "<p>No results."} {
		w, ducks, hubs := both(t, say(200, page), say(200, "{}"))
		for range 2 {
			if _, err := w.Search(t.Context(), "x", 5); err != nil {
				t.Error(name, err)
			}
		}
		if ducks.Load() != 2 || hubs.Load() != 0 || w.(Noter).Note() != "" || !strings.HasPrefix(w.Name(), "DuckDuckGo") {
			t.Error(name, ducks.Load(), hubs.Load(), w.Name())
		}
	}
}

func TestAutoDoesNotTakeABrokenNetworkForARefusal(t *testing.T) {
	w, ducks, _ := both(t, drop, drop)
	for range 2 {
		_, err := w.Search(t.Context(), "x", 5)
		says(t, err, "could not reach DuckDuckGo")
	}
	if ducks.Load() != 4 || w.(Noter).Note() != "" {
		t.Error("the network may be back, but DuckDuckGo was asked", ducks.Load(), "times:", w.(Noter).Note())
	}
	// Refused is refused, whatever GitHub says then.
	w, ducks, _ = both(t, say(403, ""), say(429, ""))
	for range 2 {
		if _, err := w.Search(t.Context(), "x", 5); !errors.Is(err, ErrLimit) {
			t.Error(err)
		}
	}
	if ducks.Load() != 1 {
		t.Error("DuckDuckGo was asked", ducks.Load(), "times")
	}
}

func TestAutoHasTimeLeftForGitHubWhenDuckDuckGoIsSilent(t *testing.T) {
	stop := make(chan struct{})
	list := file(t, "github.json")
	server := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/search/repositories" {
			<-stop
			return
		}
		fmt.Fprint(w, list)
	})
	t.Cleanup(func() { close(stop) })
	w := web1(t, "auto", server.URL, Limit(2*time.Second))
	if got, err := w.Search(t.Context(), "x", 5); err != nil || len(got) != 3 {
		t.Error(got, err)
	}
	w = web1(t, "auto", server.URL)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := w.Search(ctx, "x", 5); !errors.Is(err, context.DeadlineExceeded) || w.(Noter).Note() != "" {
		t.Error("the caller stopped it, not DuckDuckGo:", err, w.(Noter).Note())
	}
}

package search

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// engines are all of them in one server. What is not said answers with nothing found.
type engines struct {
	docs, hub, stack, hacker, wiki http.HandlerFunc
	lock                           sync.Mutex
	asked                          map[string]int
}

func (e *engines) start(t *testing.T, options ...Option) Web {
	t.Helper()
	e.asked = map[string]int{}
	server := serve(t, func(w http.ResponseWriter, r *http.Request) {
		name, answer := "", http.HandlerFunc(nil)
		switch p := r.URL.Path; {
		case p == "/ctx/api/v3/search":
			name, answer = "docs", or(e.docs, say(200, `{"codeSnippets":[],"infoSnippets":[]}`))
		case p == "/search/repositories":
			name, answer = "hub", or(e.hub, say(200, `{"items":[]}`))
		case strings.HasPrefix(p, "/stack/2.3/"):
			name, answer = "stack", or(e.stack, say(200, `{"items":[]}`))
		case p == "/hn/api/v1/search":
			name, answer = "hacker", or(e.hacker, say(200, `{"hits":[]}`))
		case p == "/w/api.php":
			name, answer = "wiki", or(e.wiki, say(200, `{"query":{"search":[]}}`))
		default:
			t.Errorf("nobody lives at %s", p)
			return
		}
		e.lock.Lock()
		e.asked[name]++
		e.lock.Unlock()
		answer(w, r)
	})
	return web1(t, "auto", server.URL, options...)
}

// times says how often one was asked. An engine whose connection broke can still be counting when the search is over.
func (e *engines) times(name string) int {
	e.lock.Lock()
	defer e.lock.Unlock()
	return e.asked[name]
}

func or(a, b http.HandlerFunc) http.HandlerFunc {
	if a != nil {
		return a
	}
	return b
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

func urls(found []Result) (out []string) {
	for _, r := range found {
		out = append(out, r.URL)
	}
	return out
}

func TestSeveralEnginesMakeOneList(t *testing.T) {
	e := &engines{
		docs: say(200, `{"codeSnippets":[{"codeTitle":"Read rows","codeDescription":"csv in python","codeId":"https://docs.python.example/csv.html","rank":2},{"codeTitle":"No page","codeId":"","rank":4}],
			"infoSnippets":[{"breadcrumb":"Overview","content":"What it is","pageId":"https://docs.python.example/csv.html#top","rank":3},{"breadcrumb":"csv > python","content":"first","pageId":"https://docs.python.example/first.html","rank":1}]}`),
		hub: say(200, `{"items":[{"full_name":"a/csv","html_url":"https://github.com/a/csv","description":"csv python","stargazers_count":9},
			{"full_name":"b/both","html_url":"https://github.com/b/both","description":"csv python"}]}`),
		stack: say(200, `{"items":[{"title":"Read a csv in python &amp; more","link":"https://stackoverflow.com/questions/1/x","score":1200,"answer_count":1,"creation_date":1262304000,"tags":["python","csv"]},
			{"title":"csv python, and nobody liked it","link":"https://stackoverflow.com/questions/2/x","score":0,"answer_count":1}]}`),
		hacker: say(200, `{"hits":[{"title":"Both, a csv thing in python","url":"http://www.github.com/b/both/?utm_source=x","points":50,"created_at_i":1262304000,"objectID":"7"},
			{"title":"A csv talk about python","url":null,"points":30,"objectID":"8"},{"title":"Cheese","url":"https://cheese.example","points":900}]}`),
		wiki: say(200, `{"query":{"search":[{"title":"Comma-separated values","snippet":"<span class=\"x\">csv</span> and python"},{"title":"Cheese","snippet":"old"}]}}`),
	}
	w := e.start(t)
	found, err := w.Search(t.Context(), "csv python", 10)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(urls(found), "\n")
	for _, want := range []string{"https://github.com/b/both\n", "https://github.com/a/csv\n", "https://docs.python.example/first.html\n", "https://docs.python.example/csv.html\n", "https://stackoverflow.com/questions/1/x", "https://news.ycombinator.com/item?id=8", "/wiki/Comma-separated_values"} {
		if !strings.Contains(got+"\n", want) {
			t.Errorf("%q is missing in\n%s", want, got)
		}
	}
	if found[0].URL != "https://github.com/b/both" {
		t.Error("two engines found b/both, so it is first:", got)
	}
	if strings.Contains(got, "heese") || strings.Contains(got, "questions/2") || len(found) != 7 {
		t.Error("something is there that has nothing to do with it, or twice:", got)
	}
	for _, r := range found {
		if strings.Contains(r.URL, "stackoverflow") && (r.Title != "Read a csv in python & more" || r.Snippet != "Question of 2010 on Stack Overflow, 1 answer, 1,200 votes. About: python, csv") {
			t.Errorf("%+v", r)
		}
		if strings.Contains(r.URL, "/wiki/") && r.Snippet != "csv and python" {
			t.Errorf("%+v", r)
		}
	}
	if e.times("docs") != 1 || w.(Noter).Note() != "" {
		t.Error(w.(Noter).Note())
	}
}

func TestOneThatRefusesIsMissedAndNotAskedAgain(t *testing.T) {
	list := file(t, "github.json")
	for _, c := range []struct {
		name string
		docs http.HandlerFunc
		why  string
	}{
		{"refused", say(403, ""), "refused this network (it does that for some). The others are asked"},
		{"not understood", say(200, "<p>new!"), "gave an answer that untildone does not understand. The others are asked"},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := &engines{docs: c.docs, hub: say(200, list)}
			w := e.start(t)
			if w.(Noter).Note() != "" || !strings.HasPrefix(w.Name(), "Context7") {
				t.Error("before the first search:", w.(Noter).Note(), w.Name())
			}
			for range 3 {
				if got, err := w.Search(t.Context(), "ocr", 5); err != nil || len(got) != 3 {
					t.Fatal(got, err)
				}
			}
			if e.times("docs") != 1 || e.times("hub") != 3 {
				t.Error("asked", e.times("docs"), e.times("hub"))
			}
			if note := w.(Noter).Note(); !strings.HasPrefix(note, "Context7 at ") || !strings.HasSuffix(note, c.why) || !strings.HasPrefix(w.Name(), "GitHub") {
				t.Error(note, w.Name())
			}
		})
	}
}

func TestABrokenNetworkIsNoRefusal(t *testing.T) {
	e := &engines{docs: drop, hub: drop, stack: drop, hacker: drop, wiki: drop}
	w := e.start(t)
	for range 2 {
		_, err := w.Search(t.Context(), "x", 5)
		says(t, err, "could not reach")
	}
	if e.times("hub") != 2 || w.(Noter).Note() != "" {
		t.Error("the network may be back:", w.(Noter).Note())
	}
	e = &engines{docs: say(403, ""), hub: say(429, ""), stack: say(403, ""), hacker: say(403, ""), wiki: say(403, "")}
	w = e.start(t)
	for range 2 {
		if _, err := w.Search(t.Context(), "x", 5); !errors.Is(err, ErrLimit) { // it says when to come back
			t.Error(err)
		}
	}
	e = &engines{docs: say(403, ""), hub: say(403, ""), stack: say(403, ""), hacker: say(403, ""), wiki: say(403, "")}
	w = e.start(t)
	for range 2 {
		if _, err := w.Search(t.Context(), "x", 5); !errors.Is(err, ErrBlocked) {
			t.Error(err)
		}
	}
	if e.times("wiki") != 1 || w.Name() != "no search engine" {
		t.Error(w.Name())
	}
}

func TestASilentEngineDoesNotTakeTheTimeOfTheOthers(t *testing.T) {
	stop := make(chan struct{})
	e := &engines{wiki: func(http.ResponseWriter, *http.Request) { <-stop }, hub: say(200, file(t, "github.json"))}
	w := e.start(t, Limit(2*time.Second))
	t.Cleanup(func() { close(stop) })
	start := time.Now()
	if got, err := w.Search(t.Context(), "ocr", 5); err != nil || len(got) != 3 || time.Since(start) > 1900*time.Millisecond {
		t.Error(got, err, time.Since(start))
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := w.Search(ctx, "x", 5); !errors.Is(err, context.DeadlineExceeded) || w.(Noter).Note() != "" {
		t.Error("the caller stopped it, and no engine:", err, w.(Noter).Note())
	}
}

func TestTheAnswersOfAQuestionAreRead(t *testing.T) {
	e := &engines{stack: func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/stack/2.3/questions/12/answers" {
			t.Error(r.URL.Path)
		}
		fmt.Fprint(w, `{"items":[{"score":1,"body":"<p>Use <code>csv</code>.</p>"},{"score":-2,"body":"<p>No.</p>"}]}`)
	}}
	w := e.start(t, AllowPrivate())
	site := w.(*together).stack.site
	got, err := w.Read(t.Context(), "http://"+site+"/questions/12/how-to", 0)
	if want := "Answer with 1 vote:\nUse csv.\n\nAnswer with -2 votes:\nNo."; err != nil || got != want {
		t.Errorf("%q, %v", got, err)
	}
	real := newStackOverflow(newWeb(), nil)
	for address, want := range map[string]string{"https://stackoverflow.com/questions/12/x": "12", "https://www.stackoverflow.com/q/12": "12", "https://stackoverflow.com/questions/tagged/12": "",
		"https://stackoverflow.com.example/questions/12": "", "https://stackoverflow.com/users/12": "", "ftp://stackoverflow.com/q/12": ""} {
		if got := real.question(address); got != want {
			t.Errorf("%s: %q", address, got)
		}
	}
}

func TestNonsenseFromAnEngineIsNoCrash(t *testing.T) {
	for _, body := range []string{"", "null", "[]", "{}", `{"items":null,"hits":null,"query":null}`, `{"items":[{}],"hits":[{}],"query":{"search":[{}]}}`, `{"items":"x","hits":3,"query":[]}`, "<html>"} {
		e := &engines{docs: say(200, body), stack: say(200, body), hacker: say(200, body), wiki: say(200, body), hub: say(200, file(t, "github.json"))}
		if got, err := e.start(t).Search(t.Context(), "ocr", 5); err != nil || len(got) != 3 {
			t.Errorf("%q: %v %v", body, got, err)
		}
	}
}

func TestTheSameAddress(t *testing.T) {
	if got := []string{same("http://www.A.example/x/?utm_source=q&b=1#top"), same("https://a.example/x?b=1"), same("https://a.example/X")}; !reflect.DeepEqual(got, []string{"a.example/x?b=1", "a.example/x?b=1", "a.example/X"}) {
		t.Error(got)
	}
}

func TestWhatNobodySeesOnAPageIsNotRead(t *testing.T) {
	page := `<p>Seen.</p><div style="color:red; display: none">one</div><p hidden>two</p><span aria-hidden="true">three</span><p style="font-size:0px">four</p>
		<p style="font-size:0.9em">Small.</p><p aria-hidden="false">Also.</p><div style="visibility:hidden">five<div>six</div></div><p style="opacity:0">seven</p><p style="opacity:0.5">Pale.</p>
		<!-- eight --><input hidden>The end.`
	if got, want := pageText(page), "Seen.\nSmall.\nAlso.\nPale.\nThe end."; got != want {
		t.Errorf("%q", got)
	}
}

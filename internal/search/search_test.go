package search

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

func file(t *testing.T, name string) string {
	t.Helper()
	text, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// site answers every request with the same thing, and counts them.
func site(t *testing.T, status int, kind, body string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var asked atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		w.Header().Set("Content-Type", kind)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	return server, &asked
}

func serve(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return server
}

func web1(t *testing.T, provider, address string, options ...Option) Web {
	t.Helper()
	w, err := New(provider, address, options...)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func reader(t *testing.T, options ...Option) Web {
	return web1(t, "", "", append([]Option{AllowPrivate()}, options...)...)
}

func says(t *testing.T, err error, words ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("there should be an error")
	}
	for _, word := range words {
		if !strings.Contains(err.Error(), word) {
			t.Errorf("%q does not say %q", err, word)
		}
	}
}

func TestNewTakesTheProvidersAndExplainsTheRest(t *testing.T) {
	for _, c := range []struct{ provider, address, name, wrong string }{
		{"", "", "DuckDuckGo, GitHub, Stack Overflow, Hacker News and Wikipedia", ""}, // until one refuses
		{"auto", "", "DuckDuckGo, GitHub, Stack Overflow, Hacker News and Wikipedia", ""},
		{"GitHub", "", "GitHub", ""},
		{"github", "http://127.0.0.1:1", "GitHub at http://127.0.0.1:1", ""},
		{" DuckDuckGo ", "", "DuckDuckGo", ""},
		{"duckduckgo", "http://127.0.0.1:1/x/", "DuckDuckGo at http://127.0.0.1:1/x", ""},
		{"searxng", "localhost:8080", "SearXNG at http://localhost:8080", ""},
		{"searxng", "http://localhost:8080/search?q=x", "SearXNG at http://localhost:8080", ""},
		{"searxng", "https://me:secret@s.example", "SearXNG at https://s.example", ""}, // the name is shown, the password is not
		{"none", "", "no search", ""},
		{"searxng", "", "", "needs its address"},
		{"searxng", "ftp://x", "", "is no address"},
		{"google", "", "", "Choose auto, duckduckgo, github, searxng or none"},
	} {
		w, err := New(c.provider, c.address)
		if c.wrong != "" {
			says(t, err, c.wrong)
		} else if err != nil || w.Name() != c.name {
			t.Errorf("New(%q, %q): %v, %v", c.provider, c.address, w, err)
		}
	}
}

func TestWithoutAProviderNothingLeavesTheMachine(t *testing.T) {
	server, asked := site(t, 200, "text/plain", "hello")
	w := web1(t, "none", server.URL, AllowPrivate())
	if _, err := w.Search(t.Context(), "x", 3); !errors.Is(err, ErrOff) {
		t.Error(err)
	}
	if _, err := w.Read(t.Context(), server.URL, 100); !errors.Is(err, ErrOff) {
		t.Error(err)
	}
	if asked.Load() != 0 {
		t.Error("the server was asked")
	}
}

func TestDuckDuckGoGivesTheRealAddressesAndLeavesOutAdvertisements(t *testing.T) {
	server, _ := site(t, 200, "text/html; charset=UTF-8", file(t, "duckduckgo_html.html"))
	got, err := web1(t, "duckduckgo", server.URL).Search(t.Context(), `go "context" timeout`, 10)
	want := []Result{
		{"context package - context - Go Packages", "https://pkg.go.dev/context?tab=doc&v=1#WithTimeout",
			"Package context defines the Context type, which carries deadlines & cancellation signals. It's used everywhere."},
		{"Go Concurrency Patterns: Context", "https://go.dev/blog/context", ""},
		{"Goのタイムアウト", "https://ja.example/%E3%82%BF%E3%82%A4%E3%83%A0%E3%82%A2%E3%82%A6%E3%83%88", "コンテキストで時間制限をかける。"},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%v\ngot  %q\nwant %q", err, got, want)
	}
}

func TestTheLitePageIsAskedWhenTheFirstOneFails(t *testing.T) {
	want := []Result{{"context package", "https://pkg.go.dev/context", "Package context defines the Context type."}, {"The Go Language", "https://go.dev/", ""}}
	for name, first := range map[string]struct {
		status int
		body   string
	}{"an error": {500, "oops"}, "a page of another form": {200, "<html><p>We have a new design!</p></html>"}} {
		t.Run(name, func(t *testing.T) {
			lite := file(t, "duckduckgo_lite.html")
			server := serve(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/lite/" {
					fmt.Fprint(w, lite)
					return
				}
				w.WriteHeader(first.status)
				fmt.Fprint(w, first.body)
			})
			got, err := web1(t, "duckduckgo", server.URL).Search(t.Context(), "go context", 10)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("%v %q", err, got)
			}
		})
	}
}

func TestLinksOfDuckDuckGo(t *testing.T) {
	at, _ := url.Parse("https://html.duckduckgo.com/html/?q=x")
	for _, c := range []struct{ name, href, want string }{
		{"protocol-relative redirect", "//duckduckgo.com/l/?uddg=https%3A%2F%2Fa.example%2F%3Fq%3Da%2520b&rut=1", "https://a.example/?q=a%20b"},
		{"relative redirect", "/l/?kh=-1&uddg=http%3A%2F%2Fa.example%2F", "http://a.example/"},
		{"direct link", "https://a.example/x", "https://a.example/x"},
		{"protocol-relative direct link", "//a.example/x", "https://a.example/x"},
		{"the same path elsewhere is a page like any other", "https://a.example/l/?uddg=b", "https://a.example/l/?uddg=b"},
		{"advertisement", "https://duckduckgo.com/y.js?ad_domain=a", ""},
		{"redirect to nowhere", "//duckduckgo.com/l/?rut=1", ""},
		{"redirect to a file", "//duckduckgo.com/l/?uddg=file%3A%2F%2F%2Fetc%2Fpasswd", ""},
		{"script", "javascript:alert(1)", ""},
		{"no address at all", "http://[::1", ""},
	} {
		if got := duckTarget(c.href, at); got != c.want {
			t.Errorf("%s: %q, not %q", c.name, got, c.want)
		}
	}
}

func TestOnlyTheQueryIsSent(t *testing.T) {
	// all that the other side gets to see, for both providers and for a page
	const query = `naïve "exact phrase" & 日本語 C++`
	var seen []*http.Request
	server := serve(t, func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r)
		http.SetCookie(w, &http.Cookie{Name: "id", Value: "42"})
		if r.URL.Path == "/start" {
			http.Redirect(w, r, "/end", http.StatusFound)
			return
		}
		if r.URL.Query().Get("format") == "json" {
			fmt.Fprint(w, `{"results":[]}`)
			return
		}
		fmt.Fprint(w, "<p>No results.</p>")
	})
	for _, provider := range []string{"duckduckgo", "searxng"} {
		w := web1(t, provider, server.URL, AllowPrivate(), Version("1.2.3"))
		for range 2 { // the second time a cookie would come back
			if _, err := w.Search(t.Context(), " naïve \"exact phrase\"\n & 日本語 C++ ", 3); err != nil {
				t.Fatal(err)
			}
			if got := seen[len(seen)-1].URL.Query().Get("q"); got != query {
				t.Errorf("%s was asked for %q", provider, got)
			}
		}
	}
	if _, err := reader(t, Version("1.2.3")).Read(t.Context(), server.URL+"/start", 100); err != nil {
		t.Fatal(err)
	}
	for _, r := range seen {
		for name := range r.Header {
			if name != "User-Agent" && name != "Accept-Encoding" && name != "Connection" {
				t.Errorf("%s has the header %s: %q", r.URL, name, r.Header[name])
			}
		}
		if got := r.UserAgent(); got != "untildone/1.2.3 (+https://github.com/KakkoiDev/untildone)" {
			t.Error(got)
		}
	}
}

func TestSearXNGGivesItsResults(t *testing.T) {
	server := serve(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sub/search" || r.URL.Query().Get("format") != "json" {
			t.Errorf("asked for %s", r.URL)
		}
		fmt.Fprint(w, `{"query":"x","number_of_results":0,"results":[
			{"url":"https://a.example/","title":"A &\u001b[31m B","content":"one\n two","engine":"brave","score":1.5},
			{"url":"https://a.example/","title":"the same page again","content":""},
			{"url":"magnet:?xt=1","title":"no web page","content":""},
			{"url":"https://b.example/","title":"","content":null}],"unresponsive_engines":[["google","CAPTCHA"]]}`)
	})
	got, err := web1(t, "searxng", server.URL+"/sub/").Search(t.Context(), "x", 10)
	want := []Result{{"A & [31m B", "https://a.example/", "one two"}, {"b.example", "https://b.example/", ""}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%v %q", err, got)
	}
}

func TestWhatASearchEngineSaysInsteadOfResults(t *testing.T) {
	puzzle := file(t, "duckduckgo_blocked.html")
	for _, c := range []struct {
		name, provider string
		status         int
		body, query    string
		blocked        bool
		words          []string // none: an empty list, and no error
	}{
		{"a puzzle with 200", "", 200, puzzle, "x", true, []string{"DuckDuckGo", "robot", "SearXNG"}},
		{"a puzzle with 202", "", 202, puzzle, "x", true, []string{"HTTP 202"}},
		{"a puzzle for someone who searches for one", "", 200, puzzle, "captcha anomaly", true, nil},
		{"403", "", 403, "", "x", true, []string{"HTTP 403"}},
		{"429", "", 429, "", "x", true, []string{"HTTP 429"}},
		{"nothing found", "", 200, `<div class="no-results">No results.</div>`, "x", false, nil},
		{"nothing found for a word of the puzzle", "", 200, `<input value="captcha"><p>No results.</p>`, "Captcha", false, nil},
		{"a new form of the page", "", 200, "<p>hello</p>", "x", false, []string{"does not understand"}},
		{"broken", "", 503, "", "x", false, []string{"HTTP 503", "later"}},
		{"SearXNG found nothing", "searxng", 200, `{"results":[]}`, "x", false, nil},
		{"SearXNG without JSON", "searxng", 403, "", "x", true, []string{"formats: [html, json]"}},
		{"SearXNG with its limiter", "searxng", 429, "", "x", true, []string{"limiter"}},
		{"something else at that address", "searxng", 200, "<html>router</html>", "x", false, []string{"not answer in JSON", "address"}},
		{"other JSON at that address", "searxng", 200, `{"error":"no"}`, "x", false, []string{"not answer in JSON"}},
		{"no search at that address", "searxng", 404, "", "x", false, []string{"HTTP 404", "address"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			server, asked := site(t, c.status, "text/html", c.body)
			got, err := web1(t, cmp.Or(c.provider, "duckduckgo"), server.URL).Search(t.Context(), c.query, 3)
			if errors.Is(err, ErrBlocked) != c.blocked {
				t.Errorf("blocked: %v", err)
			}
			if c.blocked || c.words != nil {
				says(t, err, c.words...)
			} else if err != nil || got == nil || len(got) != 0 {
				t.Errorf("%q, %v", got, err)
			}
			if c.blocked && asked.Load() != 1 {
				t.Errorf("asked %d times after a refusal", asked.Load())
			}
		})
	}
}

func TestTheNumberOfResultsHasALimit(t *testing.T) {
	var page strings.Builder
	for i := range 100 {
		fmt.Fprintf(&page, `<a class=result__a href="https://a.example/%d">%s</a><a class=result__snippet>%s</a>`, i, strings.Repeat("t ", 500), strings.Repeat("s ", 5000))
	}
	server, _ := site(t, 200, "text/html", page.String())
	for ask, want := range map[int]int{3: 3, 0: fewest, -1: fewest, 1000: most} {
		got, err := web1(t, "duckduckgo", server.URL).Search(t.Context(), "x", ask)
		if err != nil || len(got) != want {
			t.Fatalf("asked for %d, got %d, %v", ask, len(got), err)
		}
		if len(got[0].Title) > titleChars || len(got[0].Snippet) > snipChars {
			t.Error("title or snippet too long")
		}
	}
}

func TestAnEmptyQueryIsNotSentAndALongOneIsCut(t *testing.T) {
	var sent string
	server := serve(t, func(w http.ResponseWriter, r *http.Request) {
		sent = r.URL.Query().Get("q")
		fmt.Fprint(w, "No results.")
	})
	w := web1(t, "duckduckgo", server.URL)
	_, err := w.Search(t.Context(), " \n", 3)
	says(t, err, "nothing to search for")
	if sent != "" {
		t.Error("sent")
	}
	if _, err := w.Search(t.Context(), strings.Repeat("word ", 1000), 3); err != nil || len(sent) == 0 || len(sent) > queryChars {
		t.Error(len(sent), err)
	}
}

func TestAPageBecomesPlainText(t *testing.T) {
	server, _ := site(t, 200, "text/html", file(t, "article.html"))
	got, err := reader(t).Read(t.Context(), server.URL, 0)
	want := `Reading PDFs — a guide
Reading PDFs
Use pdftotext. It is small & fast, and 1 < 2.
- First
- Second
poppler GPL
brew install poppler
pdftotext in.pdf
日本語の文章。`
	if err != nil || got != want {
		t.Errorf("%v\n%s", err, got)
	}
}

func TestHTMLThatIsNotAsItShouldBe(t *testing.T) {
	for _, c := range []struct{ name, page, want string }{
		{"a navigation that never ends does not take the page with it", "<nav>Menu<p>Text", "Menu\nText"},
		{"nor do two", "<nav>A<nav>B</nav><p>Text", "A B\nText"},
		{"a script that never ends does", "<p>Text<script>x = '<p>no'", "Text"},
		{"a title that never ends", "<title>T<p>Text", "T\nText"},
		{"a > inside an attribute", `<p title="a > b" class='>'>Text`, "Text"},
		{"capital letters, and an end tag with a space", "<SCRIPT>no</Script ><P>Text</P>", "Text"},
		{"a tag cut off at the end", `Text <a href="x`, "Text"},
		{"a comment cut off at the end", "Text <!-- no", "Text"},
		{"attributes without anything", "<p = == a= / b>Text", "Text"},
		{"a < that is no tag", "a <3 b << c <", "a <3 b << c <"},
		{"entities, also unknown ones", "&lt;b&gt; &nope; &#x65E5; a&nbsp;b", "<b> &nope; 日 a b"},
		{"what cannot be seen, and could steer a terminal", "a\u202eb\u200bc \x1b[2J &#27;d\x00", "abc [2J d"},
		{"an icon in one tag", "<svg/>Text", "Text"},
	} {
		if got := pageText(c.page); got != c.want {
			t.Errorf("%s: %q, not %q", c.name, got, c.want)
		}
	}
}

func TestAPageMadeToKeepUsBusyDoesNot(t *testing.T) {
	for _, piece := range []string{"<title>", "<nav>", "<a ", `<a b="`, "<", "</", "<!--", "<script></", "<textarea>", "<nav><header><footer><svg>", "<li>", "&", "<a class=result__a href=//a>"} {
		page := strings.Repeat(piece, largest/len(piece))
		start := time.Now()
		pageText(page)
		at, _ := url.Parse("https://duckduckgo.com/html/")
		duckResults(page, at)
		took := time.Since(start)
		t.Logf("%q: %v", piece, took)
		if took > 30*time.Second { // well below a second; a loop inside a loop would take minutes
			t.Errorf("%q took %v", piece, took)
		}
	}
}

func TestWhatIsReadAndWhatIsNot(t *testing.T) {
	latin := "<p>caf\xe9 \x93x\x94</p>"
	for _, c := range []struct {
		name       string
		status     int
		kind, body string
		want       string
		words      []string
	}{
		{"plain text keeps its lines", 200, "text/plain", "a  b\r\n\r\n\r\n<c>", "a b\n<c>", nil},
		{"JSON", 200, "application/json", `{"a": 1}`, `{"a": 1}`, nil},
		{"no kind given", 200, "", "<!doctype html><p>Text", "Text", nil},
		{"a page called a file", 200, "application/octet-stream", "<html><p>Text", "Text", nil},
		{"PDF", 200, "application/pdf", "%PDF-1.7", "", []string{"application/pdf", "Only web pages and text"}},
		{"PDF called a web page", 200, "text/html", "%PDF-1.7\n", "", []string{"application/pdf"}},
		{"image", 200, "image/png", "\x89PNG\r\n\x1a\n", "", []string{"image/png"}},
		{"zip", 200, "application/octet-stream", "PK\x03\x04", "", []string{"zip"}},
		{"data", 200, "application/octet-stream", "\x00\x01\x02", "", []string{"file of data"}},
		{"only scripts", 200, "text/html", "<title>App</title><div id=root></div><script>go()</script>", "", []string{"no text without its scripts"}},
		{"nothing", 200, "text/html", "", "", []string{"no text"}},
		{"not found", 404, "text/html", "<p>Sorry", "", []string{"HTTP 404 Not Found"}},
		{"bad UTF-8", 200, "text/html; charset=utf-8", "<p>a\xffb 日本\xe6", "a\uFFFDb 日本\uFFFD", nil},
		{"old Western set in the header", 200, "text/html; charset=ISO-8859-1", latin, "café “x”", nil},
		{"old Western set in the page", 200, "text/html", `<meta http-equiv="Content-Type" content="text/html; charset=windows-1252">` + latin, "café “x”", nil},
		{"wrongly called Western", 200, "text/html; charset=iso-8859-1", "<p>日本", "日本", nil},
		{"Shift_JIS", 200, "text/html; charset=Shift_JIS", "<p>\x93\xfa\x96\x7b", "", []string{"shift_jis", "another page"}},
		{"ISO-2022-JP looks like ASCII", 200, "text/html; charset=iso-2022-jp", "<p>\x1b$BF|\x1b(B", "", []string{"iso-2022-jp"}},
		{"UTF-16", 200, "text/html", "\xff\xfe<\x00p\x00", "", []string{"utf-16"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			server, _ := site(t, c.status, c.kind, c.body)
			got, err := reader(t).Read(t.Context(), server.URL, 1000)
			if c.words != nil {
				says(t, err, append(c.words, server.URL)...)
			} else if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("%q, not %q", got, c.want)
			}
		})
	}
}

func TestAPageThatRefusesProgramsIsBlocked(t *testing.T) {
	for _, status := range []int{202, 403, 429} {
		server, _ := site(t, status, "text/html", "<p>Just a moment...")
		if _, err := reader(t).Read(t.Context(), server.URL, 100); !errors.Is(err, ErrBlocked) {
			t.Errorf("%d: %v", status, err)
		}
	}
}

func TestTextIsCutBetweenWords(t *testing.T) {
	for _, c := range []struct {
		text string
		max  int
		want string
	}{
		{"one two three", 100, "one two three"},
		{"one two three", 9, "one two"},
		{"one two three", 7, "one two"},
		{"endless", 3, "end"},
		{"日本語の文章", 4, "日本語の"}, // characters, not bytes, and no spaces to look for
		{"日本語 word", 6, "日本語"},
	} {
		if got := cut(c.text, c.max); got != c.want {
			t.Errorf("cut(%q, %d) = %q, not %q", c.text, c.max, got, c.want)
		}
	}
}

func TestOfAHugePageOnlyTheFirstPartIsRead(t *testing.T) {
	sent := 0
	server := serve(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		chunk := []byte(strings.Repeat("日本 ", 10000))
		for sent < 200<<20 {
			n, err := w.Write(chunk)
			if sent += n; err != nil {
				return
			}
		}
	})
	got, err := reader(t).Read(t.Context(), server.URL, 1<<30)
	if err != nil || len(got) > largest || len(got) < largest/2 || !utf8.ValidString(got) || strings.Contains(got, "\uFFFD") {
		t.Errorf("%d bytes, %v", len(got), err)
	}
	server.Close() // waits for the handler, so that sent can be read
	if sent > 100<<20 {
		t.Errorf("the server could send %d MB", sent>>20)
	}
}

func TestNoServerCanKeepUsWaiting(t *testing.T) {
	stop := make(chan struct{})
	silent := serve(t, func(http.ResponseWriter, *http.Request) { <-stop })
	drip := serve(t, func(w http.ResponseWriter, _ *http.Request) { // something always comes, and it never ends
		for {
			select {
			case <-stop:
				return
			case <-time.After(10 * time.Millisecond):
				fmt.Fprint(w, "a ")
				w.(http.Flusher).Flush()
			}
		}
	})
	t.Cleanup(func() { close(stop) }) // before the servers close, which wait for their handlers
	for name, server := range map[string]*httptest.Server{"silent": silent, "drip": drip} {
		w := web1(t, "duckduckgo", server.URL, AllowPrivate(), Limit(200*time.Millisecond))
		for what, call := range map[string]func(context.Context) error{
			"search": func(ctx context.Context) error { _, err := w.Search(ctx, "x", 1); return err },
			"read":   func(ctx context.Context) error { _, err := w.Read(ctx, server.URL, 1); return err },
		} {
			start := time.Now()
			err := call(t.Context())
			if says(t, err, "did not answer within 200ms"); !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("%s %s: %v", name, what, err)
			}
			if took := time.Since(start); took > 5*time.Second {
				t.Errorf("%s %s took %v", name, what, took)
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if err := call(ctx); !errors.Is(err, context.Canceled) {
				t.Errorf("%s %s, stopped by the caller: %v", name, what, err)
			}
		}
	}
	if w := web1(t, "duckduckgo", "").(*duckDuckGo); w.limit != 15*time.Second {
		t.Error("the usual limit is", w.limit)
	}
}

func TestNoNetworkIsSaidInPlainWords(t *testing.T) {
	server, _ := site(t, 200, "", "")
	server.Close()
	_, err := web1(t, "duckduckgo", server.URL).Search(t.Context(), "my secret plan", 1)
	says(t, err, "could not reach DuckDuckGo", "connected to the internet?")
	if strings.Contains(err.Error(), "secret") {
		t.Error("the query is in the error:", err)
	}
}

func TestRedirectsAreFollowedFiveTimesAndOnlyToWebPages(t *testing.T) {
	server := serve(t, func(w http.ResponseWriter, r *http.Request) {
		var left int
		switch n, _ := fmt.Sscanf(r.URL.Path, "/%d", &left); {
		case r.URL.Path == "/file":
			w.Header().Set("Location", "file:///etc/passwd")
			w.WriteHeader(302)
		case n == 1 && left > 0:
			http.Redirect(w, r, fmt.Sprintf("/%d", left-1), 302)
		default:
			fmt.Fprint(w, "arrived")
		}
	})
	if got, err := reader(t).Read(t.Context(), server.URL+"/5", 100); err != nil || got != "arrived" {
		t.Error(got, err)
	}
	_, err := reader(t).Read(t.Context(), server.URL+"/6", 100)
	says(t, err, "more than 5 times")
	_, err = reader(t).Read(t.Context(), server.URL+"/file", 100)
	says(t, err, "only http and https")
}

func TestOnlyFullWebAddressesAreRead(t *testing.T) {
	for _, address := range []string{"", "page.html", "//a.example/", "file:///etc/passwd", "ftp://a.example/", "javascript:1", "http://", "http://[::1", "data:text/plain,x"} {
		_, err := reader(t).Read(t.Context(), address, 100)
		says(t, err, "cannot be read", "http://")
	}
}

func TestReadDoesNotOpenThisComputerOrItsNetwork(t *testing.T) {
	inside, asked := site(t, 200, "text/plain", "secret")
	port := inside.URL[strings.LastIndex(inside.URL, ":"):]
	outside := serve(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, inside.URL, 302) })
	// The search engine may be here, because the user chose it. Pages may not, not even below its address, and nor may what it leads to.
	w := web1(t, "searxng", outside.URL)
	for _, address := range []string{inside.URL, "http://localhost" + port, "http://2130706433" + port, "http://[::ffff:127.0.0.1]" + port, "http://0.0.0.0" + port, outside.URL} {
		if text, err := w.Read(t.Context(), address, 100); err == nil {
			t.Errorf("%s gave %q", address, text)
		}
	}
	_, err := w.Read(t.Context(), inside.URL, 100)
	says(t, err, "address of this computer or its network")
	_, err = w.Search(t.Context(), "x", 1)
	says(t, err, "address of this computer or its network")
	if asked.Load() != 0 {
		t.Error("the server inside was asked")
	}
	if text, err := reader(t).Read(t.Context(), inside.URL, 100); err != nil || text != "secret" {
		t.Error("not even when it is allowed:", err)
	}
}

func TestWhichAddressesAreOnTheInternet(t *testing.T) {
	for address, want := range map[string]bool{
		"1.1.1.1": true, "2606:4700::1111": true, "::ffff:1.1.1.1": true, "64:ff9b::101:101": true,
		"127.0.0.1": false, "::1": false, "0.0.0.0": false, "::": false, "10.1.2.3": false, "172.16.0.1": false, "192.168.1.1": false,
		"169.254.169.254": false, "fe80::1": false, "fd00::1": false, "100.100.1.1": false, "224.0.0.1": false, "255.255.255.255": false,
		"::ffff:10.0.0.1": false, "64:ff9b::a00:1": false, "2002:a00:1::": false, "::127.0.0.1": false,
	} {
		if got := public(netip.MustParseAddr(address)); got != want {
			t.Errorf("%s: %v", address, got)
		}
	}
}

// through gives a Web whose requests all go through a proxy made for the test, and what that proxy was asked for. Go itself never uses
// a proxy for 127.0.0.1, where the servers of a test are, so the choice of the proxy is put in.
func through(t *testing.T, names map[string]string, answer http.HandlerFunc) (*duckDuckGo, *[]string) {
	t.Helper()
	asked := &[]string{}
	proxy := serve(t, func(w http.ResponseWriter, r *http.Request) {
		*asked = append(*asked, r.Method+" "+r.RequestURI)
		answer(w, r)
	})
	at, _ := url.Parse(proxy.URL)
	w := web1(t, "duckduckgo", "").(*duckDuckGo)
	w.proxy = http.ProxyURL(at)
	w.lookup = func(_ context.Context, host string) ([]netip.Addr, error) {
		var found []netip.Addr
		for _, address := range strings.Fields(names[host]) {
			found = append(found, netip.MustParseAddr(address))
		}
		if found == nil {
			return nil, errors.New("no such host")
		}
		return found, nil
	}
	return w, asked
}

func TestThroughAProxyOnlyTheInternetIsRead(t *testing.T) {
	names := map[string]string{"public.example": "1.1.1.1", "router.example": "192.168.1.1 fe80::1", "both.example": "10.0.0.1 1.1.1.1", "xn--wgv71a.example": "10.0.0.1"}
	for address, open := range map[string]bool{
		"http://public.example/": true, "http://1.1.1.1/": true, "http://both.example/": true,
		"http://only-the-proxy-knows.example/": true,
		"http://router.example/":               false, "http://日本.example/": false,
		"http://127.0.0.1/": false, "http://[::1]/": false, "http://169.254.169.254/": false, "http://[::ffff:10.0.0.1]/": false,
		"http://localhost/": false, "http://LOCALHOST./": false, "http://a.localhost/": false,
		// other ways to write 127.0.0.1, which the proxy may understand
		"http://2130706433/": false, "http://127.1/": false, "http://0x7f.0.0.0x1/": false, "http://127.0.0.1./": false,
	} {
		w, asked := through(t, names, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "text") })
		got, err := w.Read(t.Context(), address, 100)
		if open && (err != nil || got != "text" || len(*asked) != 1 || (*asked)[0] != "GET "+address) {
			t.Errorf("%s: %q, %v, the proxy was asked for %q", address, got, err, *asked)
		}
		if !open && (!errors.Is(err, errPrivate) || len(*asked) != 0) {
			t.Errorf("%s: %q, %v, the proxy was asked for %q", address, got, err, *asked)
		}
	}
}

func TestARedirectThroughAProxyDoesNotLeadInside(t *testing.T) {
	for _, target := range []string{"http://192.168.1.1/admin", "http://router.example/"} {
		w, asked := through(t, map[string]string{"router.example": "10.0.0.1"}, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target, 302) })
		_, err := w.Read(t.Context(), "http://pages.example/", 100)
		if says(t, err, "address of this computer or its network"); len(*asked) != 1 {
			t.Errorf("the proxy was asked for %q", *asked)
		}
	}
}

func TestTheAddressOfTheProxyIsNoPageToRead(t *testing.T) {
	// Go opens 127.0.0.1 directly even when there is a proxy; that the proxy is there does not make it a site.
	server, asked := site(t, 200, "text/plain", "status of the proxy")
	at, _ := url.Parse(server.URL)
	w := web1(t, "duckduckgo", "").(*duckDuckGo)
	w.proxy = func(r *http.Request) (*url.URL, error) {
		if r.URL.Host == at.Host {
			return nil, nil
		}
		return at, nil
	}
	if _, err := w.Read(t.Context(), server.URL, 100); !errors.Is(err, errPrivate) || asked.Load() != 0 {
		t.Error(err)
	}
}

func TestTheSearchGoesThroughTheProxyAndSaysWhenThatRefuses(t *testing.T) {
	w, asked := through(t, nil, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) })
	_, err := w.Search(t.Context(), "x", 1)
	says(t, err, "could not reach DuckDuckGo", "through the proxy 127.0.0.1:")
	if want := []string{"CONNECT html.duckduckgo.com:443", "CONNECT lite.duckduckgo.com:443"}; !reflect.DeepEqual(*asked, want) {
		t.Errorf("%q", *asked)
	}
}

func TestALookupThatHangsBehindAProxyDoesNotTakeAllTheTime(t *testing.T) {
	w, _ := through(t, nil, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "text") })
	w.lookup = func(ctx context.Context, _ string) ([]netip.Addr, error) { <-ctx.Done(); return nil, ctx.Err() }
	if got, err := w.Read(t.Context(), "http://pages.example/", 100); got != "text" {
		t.Error(got, err)
	}
}

// Go reads the variables once in the life of a program, so each case is a program of its own: this test again.
func TestTheProxyOfTheEnvironmentIsUsed(t *testing.T) {
	const page = "http://pages.invalid/" // a name that exists nowhere: only a proxy can answer
	if os.Getenv("SEARCH_TEST_CHILD") != "" {
		got, err := web1(t, "duckduckgo", "").Read(t.Context(), page, 100)
		fmt.Printf("got %q, %v\n", got, err)
		return
	}
	proxy, asked := site(t, 200, "text/plain", "from the proxy")
	for _, c := range []struct {
		name  string
		env   []string
		want  string
		asked int32
	}{
		{"HTTP_PROXY", []string{"HTTP_PROXY=" + proxy.URL}, "from the proxy", 1},
		{"NO_PROXY", []string{"HTTP_PROXY=" + proxy.URL, "NO_PROXY=pages.invalid"}, "could not reach", 0},
	} {
		asked.Store(0)
		child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$")
		for _, v := range os.Environ() {
			if name, _, _ := strings.Cut(v, "="); !strings.HasSuffix(strings.ToUpper(name), "_PROXY") && name != "REQUEST_METHOD" {
				child.Env = append(child.Env, v)
			}
		}
		child.Env = append(append(child.Env, "SEARCH_TEST_CHILD=yes"), c.env...)
		out, err := child.CombinedOutput()
		if err != nil || !strings.Contains(string(out), c.want) || asked.Load() != c.asked {
			t.Errorf("%s: %v, the proxy was asked %d times\n%s", c.name, err, asked.Load(), out)
		}
	}
}

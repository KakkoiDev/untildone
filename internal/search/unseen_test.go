package search

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// A README of 256 KB is the longest that is read. Each "![" that is never closed made the whole rest be read once more, with no limit of time.
func TestAReadmeMadeToKeepUsBusyDoesNot(t *testing.T) {
	for _, piece := range []string{"![`a`", "<!--`a`", "x<!--`a`", "![](`a`", "![x][`a`", "[](`a`", "<b `a` "} {
		for _, end := range []string{"", "]x", "](x"} {
			done := make(chan bool)
			go func() {
				markdown(strings.Repeat(piece, readmeBytes/len(piece)-1) + end)
				close(done)
			}()
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Errorf("%q and %q at the end: not ready after 5 s", piece, end)
			}
		}
	}
}

// A comment ends at its mark and nowhere else: a block of code in it does not show it (P714).
func TestACommentOfAReadmeIsNotReadWhateverIsInIt(t *testing.T) {
	for text, want := range map[string]string{
		"a\n<!--\n```\nsecret\n```\n-->\nb":                                        "a\n\nb",
		"a\n<!-- old:\n\n~~~sh\nsecret\n~~~\n--> b <!--\n```\nsecret\n```\n-->\nc": "a\n b\nc",
		"a\n<!-- secret\n```\nsecret\n```\n":                                       "a",
		"a\n```html\n<!-- shown\n```\nb\n-->":                                      "a\n```html\n<!-- shown\n```\nb\n-->",
		"a `<!--` b\n```\nshown\n```\nc --> d":                                     "a `<!--` b\n```\nshown\n```\nc --> d",
		"a <!-- secret --> b ![`x`](y) `![x](y)` ![c] [d][]":                       "a  b  `![x](y)` ![c] [d][]",
	} {
		if got := markdown(text); got != want {
			t.Errorf("%q: %q, not %q", text, got, want)
		}
	}
}

// HTML lets a <p> end without a mark, and a "/" at the end of <div hidden/> means nothing (P714).
func TestWhatIsHiddenIsNotReadWhereverItEnds(t *testing.T) {
	for page, want := range map[string]string{
		"<p hidden>secret<p>seen</p>":                                      "seen",
		"<div>a<p hidden>secret</div>b":                                    "a\nb",
		"a<p hidden>secret <b>too</b><br>secret<ul><li>b</ul>":             "a\n- b",
		"a<p hidden>secret</i></div>secret</p>b":                           "a\nb",
		"a<div hidden/>secret</div>b":                                      "a\nb",
		"<div hidden>a<div hidden>secret</div>b":                           "a\nb",
		`<p>a <i class="icon" aria-hidden="true"/> b</p><p><i>c</i> d</p>`: "a b\nc d",
		"a<hr hidden/>b":                                                   "a\nb",
	} {
		if got := pageText(page); got != want {
			t.Errorf("%q: %q, not %q", page, got, want)
		}
	}
}

func TestTheAnswersAndThePageOfAQuestionHaveOneLimitTogether(t *testing.T) {
	silent := serve(t, func(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	web := web1(t, "auto", silent.URL, AllowPrivate(), Limit(time.Second))
	start := time.Now()
	_, err := web.Read(t.Context(), silent.URL+"/questions/123/x", 1000)
	if took := time.Since(start); took > 1400*time.Millisecond {
		t.Errorf("it took %v", took)
	}
	says(t, err, "did not answer within 1s")
}

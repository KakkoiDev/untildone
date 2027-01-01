package search

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// A page of 2 MB is the largest that is read, and reading its text is not bounded by the time of the call: it has to be quick by itself.
func TestHiddenTagsThatAreNeverClosedDoNotTakeForever(t *testing.T) {
	var b strings.Builder
	b.WriteString("<p>seen</p>")
	for i := range 20000 {
		fmt.Fprintf(&b, "<x%d hidden>", i)
	}
	start := time.Now()
	if got := pageText(b.String()); got != "seen" {
		t.Errorf("%q", got)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("it took %v", took)
	}
}

// A tag ends where the one of its depth does, and a tag that closes itself opens nothing.
func TestWhatIsHiddenAndClosedIsNotRead(t *testing.T) {
	for page, want := range map[string]string{
		"a<div hidden><div>secret</div>more</div>b": "a\nb",
		"a<div hidden>shown b":                      "a\nshown b",
		"a<div hidden><br><div/>secret</div>b":      "a\nb",
	} {
		if got := pageText(page); got != want {
			t.Errorf("%q: %q, not %q", page, got, want)
		}
	}
}

// The first letters of a text can be those of a kind of file: BM is how a bitmap begins, ID3 how a song does.
func TestATextThatBeginsAsAFileDoesIsRead(t *testing.T) {
	body := ""
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte(body))
	}))
	defer server.Close()
	web, _ := New("duckduckgo", "", AllowPrivate())
	for _, body = range []string{"BM25 is a ranking function.", "ID3 tags in Python", "GIF89a is a format"} {
		if got, err := web.Read(context.Background(), server.URL, 100); got != body || err != nil {
			t.Errorf("%q: %q %v", body, got, err)
		}
	}
	for _, body = range []string{"GIF89a\x01\x00\x01\x00\x00\x00", "BM\x36\x00\x0c\x00\x00\x00", "%PDF-1.7 all in ASCII"} {
		if got, err := web.Read(context.Background(), server.URL, 100); err == nil {
			t.Errorf("%q is no text: %q", body, got)
		}
	}
}

func TestNoOthersAreSaidToBeAskedWhenAllRefused(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }))
	defer server.Close()
	web, _ := New("auto", server.URL, AllowPrivate())
	web.Search(context.Background(), "ocr python", 5)
	if note := web.(Noter).Note(); note == "" || strings.Contains(note, "others are asked") {
		t.Errorf("%q", note)
	}
}

package search

import (
	"os"
	"testing"
	"time"
)

// TestLive asks the real engines: UNTILDONE_LIVE=1 go test ./internal/search -run Live -v
func TestLive(t *testing.T) {
	if os.Getenv("UNTILDONE_LIVE") == "" {
		t.Skip("UNTILDONE_LIVE is not set")
	}
	w := web1(t, "auto", "", Version("test"))
	for _, query := range []string{"ocr python", "csv parser python", "weather cli", "static site generator", "invoice generator", "sqlite todo app"} {
		start := time.Now()
		found, err := w.Search(t.Context(), query, 6)
		t.Logf("== %s: %d in %v, %v, %s", query, len(found), time.Since(start).Round(time.Millisecond), err, w.(Noter).Note())
		for _, r := range found {
			t.Logf("   %s | %s | %.110s", r.Title, r.URL, r.Snippet)
		}
	}
	text, err := w.Read(t.Context(), "https://stackoverflow.com/questions/9845681/does-python-csv-writer", 300)
	t.Log(text, err)
}

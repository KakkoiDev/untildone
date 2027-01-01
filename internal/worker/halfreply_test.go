package worker

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/llm"
)

// A half reply that the server answers with 503 each time, while the smallest request works, is not kept for ever: 503 does not count as a
// try to go on, and the next question of the same words would begin with it again.
func TestAHalfReplyThatIsRefusedForEverIsDropped(t *testing.T) {
	w, _ := idle(t, nil, func(_ int, q *asked) answer { return answer{} })
	w.second = 1
	server := httptest.NewServer(http.HandlerFunc(func(out http.ResponseWriter, in *http.Request) {
		if text, _ := io.ReadAll(in.Body); in.Method == "POST" && !strings.Contains(string(text), `"max_tokens": 1,`) {
			out.WriteHeader(503)
		}
		io.WriteString(out, `{"data": [{"id": "bad"}]}`)
	}))
	defer server.Close()
	w.client = llm.New(server.URL, "bad", "", 0)
	q := request{messages: dialog("s", "write it", "")}
	w.kept.Grow(llm.Key(q.messages), "half of it", true)
	if reply, err := w.ask(q); err != nil || reply.Cut != "server" {
		t.Fatal(reply, err)
	}
	if kept, _ := os.ReadFile(filepath.Join(w.store.Dir, "replies.json")); strings.Contains(string(kept), "half of it") {
		t.Error(string(kept))
	}
}

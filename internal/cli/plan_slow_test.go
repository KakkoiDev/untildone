package cli

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/llm"
)

// `plan` waited 180 s for the first word, asked nothing again and ended: a person with a slow machine, where `run` doubles the wait
// (P21), could never get a plan, and `plan` takes no --first-token-seconds.
func TestPlanAsksASlowServerAgainWithMoreTime(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/props" {
			io.WriteString(w, `{"default_generation_settings": {"n_ctx": 8192}}`)
			return
		}
		io.Copy(io.Discard, r.Body)
		select {
		case <-time.After(500 * time.Millisecond): // every time: a slow machine, not a hang
		case <-r.Context().Done():
			return
		}
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"{}"},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	client := llm.New(server.URL+"/v1", "m", "", 0)
	client.FirstTokenS = 0.3
	tools := planTools(&Args{Search: "none", URL: server.URL + "/v1"}, t.TempDir(), client)
	if said, err := tools.Ask(context.Background(), "x", nil, 0); err != nil || said != "{}" {
		t.Errorf("%q, %v", said, err)
	}
}

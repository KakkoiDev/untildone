package llm

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The end of a thought is pulled only while the model thinks for an answer in a form, at a server that names the token, and the token
// is never part of the answer.
func TestTheEndOfAThoughtIsPulled(t *testing.T) {
	var bodies []string
	tokens := `{"tokens":[150007]}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/tokenize" {
			io.WriteString(w, tokens)
			return
		}
		bodies = append(bodies, string(body))
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"{\"thought\": \"done.</think>\", \"tool\": \"run\"}"},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
	}))
	defer server.Close()
	schema := py.NewObject("type", "object")
	ask := func(c *Client, schema any) string {
		t.Helper()
		bodies = nil
		reply, err := c.Chat([]Message{{Role: "user", Content: "hi"}}, schema, 100, 0.2, 1, nil, "", nil)
		if err != nil || len(bodies) != 1 {
			t.Fatal(err, bodies)
		}
		if strings.Contains(bodies[0], "logit_bias") && strings.Contains(reply.Text, "</think>") {
			t.Errorf("the token is in the answer: %q", reply.Text)
		}
		return bodies[0]
	}
	c := New(server.URL+"/v1", "m", "", ThinkOn)
	c.Pull = 8
	if body := ask(c, schema); !strings.Contains(body, `"logit_bias": [[150007, 8`) {
		t.Errorf("no pull while it thinks: %s", body)
	}
	if body := ask(c, nil); strings.Contains(body, "logit_bias") {
		t.Errorf("a pull in free text: %s", body)
	}
	c.Quiet = true
	if body := ask(c, schema); strings.Contains(body, "logit_bias") {
		t.Errorf("a pull without a thought: %s", body)
	}
	c.Quiet, c.Pull = false, 0
	if body := ask(c, schema); strings.Contains(body, "logit_bias") {
		t.Errorf("a pull that was not asked for: %s", body)
	}
	tokens = `{"tokens":[60,47,1]}` // a server whose model has no such token
	other := New(server.URL+"/v1", "m", "", ThinkOn)
	other.Pull = 8
	if body := ask(other, schema); strings.Contains(body, "logit_bias") {
		t.Errorf("a pull without the token: %s", body)
	}
}

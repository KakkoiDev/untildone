package llm

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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

// Whatever a server says to the question for the token, a request follows, at once or after the few seconds of a small question, and
// only a server that names one token gets a pull.
func TestEveryAnswerToTheQuestionForTheToken(t *testing.T) {
	for name, c := range map[string]struct {
		answer func(w http.ResponseWriter)
		pulled bool
		most   time.Duration
	}{
		"llama.cpp":           {func(w http.ResponseWriter) { io.WriteString(w, `{"tokens":[248069]}`) }, true, time.Second},
		"a number as text":    {func(w http.ResponseWriter) { io.WriteString(w, `{"tokens":["7"]}`) }, true, time.Second},
		"no such question":    {func(w http.ResponseWriter) { http.NotFound(w, nil) }, false, time.Second},
		"a page":              {func(w http.ResponseWriter) { io.WriteString(w, "<html><body>It works!</body></html>") }, false, time.Second},
		"nothing":             {func(w http.ResponseWriter) {}, false, time.Second},
		"no token":            {func(w http.ResponseWriter) { io.WriteString(w, `{"tokens":[]}`) }, false, time.Second},
		"several tokens":      {func(w http.ResponseWriter) { io.WriteString(w, `{"tokens":[60,47,1]}`) }, false, time.Second},
		"tokens with pieces":  {func(w http.ResponseWriter) { io.WriteString(w, `{"tokens":[{"id":5,"piece":"</think>"}]}`) }, false, time.Second},
		"the token 0":         {func(w http.ResponseWriter) { io.WriteString(w, `{"tokens":[0]}`) }, false, time.Second},
		"a negative token":    {func(w http.ResponseWriter) { io.WriteString(w, `{"tokens":[-1]}`) }, false, time.Second},
		"a list":              {func(w http.ResponseWriter) { io.WriteString(w, `[150007]`) }, false, time.Second},
		"tokens are no list":  {func(w http.ResponseWriter) { io.WriteString(w, `{"tokens":150007}`) }, false, time.Second},
		"an error in a 200":   {func(w http.ResponseWriter) { io.WriteString(w, `{"error":"no"}`) }, false, time.Second},
		"wrong with a status": {func(w http.ResponseWriter) { w.WriteHeader(500); io.WriteString(w, `{"tokens":[5]}`) }, false, time.Second},
		"half an answer":      {func(w http.ResponseWriter) { io.WriteString(w, `{"tokens":[15`) }, false, time.Second},
		"megabytes":           {func(w http.ResponseWriter) { io.WriteString(w, `{"tokens":[`+strings.Repeat("1,", 4<<20)+`1]}`) }, false, 3 * time.Second},
		"the connection is closed": {func(w http.ResponseWriter) {
			conn, _, _ := w.(http.Hijacker).Hijack()
			conn.Close()
		}, false, time.Second},
		"silence": {func(w http.ResponseWriter) { time.Sleep(8 * time.Second) }, false, quick + 2*time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var bodies []string
			asked := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if r.URL.Path == "/tokenize" {
					asked++
					c.answer(w)
					return
				}
				bodies = append(bodies, string(body))
				io.WriteString(w, word("hello")+"data: [DONE]\n\n")
			}))
			defer server.Close()
			client := New(server.URL+"/v1", "m", "", ThinkOn)
			client.Pull = 8
			for turn := range 3 {
				started := time.Now()
				reply, err := client.Chat([]Message{{Role: "user", Content: "hi"}}, py.NewObject("type", "object"), 100, 0.2, 1, nil, "", nil)
				if err != nil || reply.Text != "hello" {
					t.Fatal(reply, err)
				}
				if took := time.Since(started); took > c.most || turn > 0 && took > time.Second {
					t.Errorf("turn %d took %v", turn, took)
				}
			}
			if want := map[bool]int{false: 1, true: 3}[name == "the connection is closed"]; asked != want { // that is no answer: see the next test
				t.Errorf("asked %d times, want %d", asked, want)
			}
			for _, body := range bodies {
				if strings.Contains(body, "logit_bias") != c.pulled {
					t.Errorf("pulled %v: %s", !c.pulled, body)
				}
			}
		})
	}
}

// A server that is still loading its model has not said that it has no such token: the worker that came up with it would never pull.
func TestTheTokenIsAskedForAgainOfAServerThatWasNotReady(t *testing.T) {
	asked, ready := 0, 2
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/tokenize" {
			bodies = append(bodies, string(body))
			io.WriteString(w, word("hello")+"data: [DONE]\n\n")
		} else if asked++; asked < ready {
			w.WriteHeader(http.StatusServiceUnavailable)
			io.WriteString(w, `{"error":{"message":"Loading model","type":"unavailable_error","code":503}}`)
		} else {
			io.WriteString(w, `{"tokens":[150007]}`)
		}
	}))
	defer server.Close()
	chat := func(c *Client) string {
		t.Helper()
		if _, err := c.Chat([]Message{{Role: "user", Content: "hi"}}, py.NewObject("type", "object"), 100, 0.2, 1, nil, "", nil); err != nil {
			t.Fatal(err)
		}
		return bodies[len(bodies)-1]
	}
	client := New(server.URL+"/v1", "m", "", ThinkOn)
	client.Pull = 8
	if first, second := chat(client), chat(client); strings.Contains(first, "logit_bias") || !strings.Contains(second, "logit_bias") {
		t.Errorf("%s\n%s", first, second)
	}
	asked, ready = 0, 100 // one that never gets ready is not asked for ever
	never := New(server.URL+"/v1", "m", "", ThinkOn)
	never.Pull = 8
	for range 10 {
		chat(never)
	}
	if asked != 3 {
		t.Errorf("asked %d times", asked)
	}
}

package llm

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
)

// refuser is a server that refuses every request whose text has one of these words in it, as a strict server does with a field that it
// does not know, and answers every other one.
func refuser(t *testing.T, words ...string) (*Client, *[]string) {
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.URL.Path != "/v1/chat/completions" {
			http.NotFound(w, r)
			return
		}
		asked = append(asked, string(body))
		for _, word := range words {
			if strings.Contains(string(body), `"`+word+`"`) {
				w.WriteHeader(http.StatusBadRequest)
				io.WriteString(w, `{"error":{"message":"Extra inputs are not permitted: `+word+`","type":"invalid_request_error"}}`)
				return
			}
		}
		io.WriteString(w, word("hello")+"data: [DONE]\n\n")
	}))
	t.Cleanup(server.Close)
	return New(server.URL+"/v1", "m", "", ThinkOn), &asked
}

var withAThought = []Message{{Role: "system", Content: "s"}, {Role: "user", Content: "before"},
	{Role: "assistant", Content: "{}", Thinking: "It is the sum."}, {Role: "user", Content: "now"}}

// A server that does not take a thought in a message is sent the messages without, and everything else as before: it lost the limit of a
// thought, the seed and the count of the tokens with them, for the rest of the run.
func TestAServerThatRefusesAThoughtInAMessageKeepsTheSwitches(t *testing.T) {
	client, asked := refuser(t, "reasoning_content")
	schema := py.NewObject("type", "object")
	for turn := range 2 {
		*asked = nil
		reply, err := client.Chat(withAThought, schema, 100, 0.2, 7, nil, "", nil)
		if err != nil || reply.Text != "hello" {
			t.Fatal(reply, err)
		}
		last := (*asked)[len(*asked)-1]
		for _, part := range []string{`"seed": 7`, `"reasoning_budget_tokens": 1000`, `"stream_options"`, `"response_format"`, `"role": "system"`} {
			if !strings.Contains(last, part) {
				t.Errorf("turn %d: the request lost %s: %s", turn, part, last)
			}
		}
		if want := []int{2, 1}[turn]; len(*asked) != want { // what it refuses is found once
			t.Errorf("turn %d: %d requests, want %d", turn, len(*asked), want)
		}
	}
	if client.without["switches"] || !client.without["thoughts"] {
		t.Error(client.without)
	}
}

// One that takes neither is still found out, and keeps the form of the answer and the system message.
func TestAServerThatRefusesThoughtsAndSwitches(t *testing.T) {
	client, asked := refuser(t, "reasoning_content", "reasoning_budget_tokens")
	reply, err := client.Chat(withAThought, py.NewObject("type", "object"), 100, 0.2, 7, nil, "", nil)
	if err != nil || reply.Text != "hello" {
		t.Fatal(reply, err)
	}
	last := (*asked)[len(*asked)-1]
	if !strings.Contains(last, `"response_format"`) || !strings.Contains(last, `"role": "system"`) || strings.Contains(last, "reasoning") {
		t.Error(last)
	}
}

// Without a thought in the messages there is nothing to leave out, and no request is spent on it.
func TestNoThoughtNoRequestWithoutIt(t *testing.T) {
	client, asked := refuser(t, "seed")
	if _, err := client.Chat([]Message{{Role: "user", Content: "x"}}, nil, 100, 0.2, 7, nil, "", nil); err != nil {
		t.Fatal(err)
	}
	if len(*asked) != 2 || !client.without["switches"] || client.without["thoughts"] {
		t.Error(len(*asked), client.without)
	}
}

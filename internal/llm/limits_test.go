package llm

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const headers = "HTTP/1.1 200 OK\r\nContent-Type: text/event-stream\r\n\r\n"

func word(text string) string {
	return fmt.Sprintf("data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", text)
}

// raw is a server that answers every connection with do, and reports each connection that has ended.
func raw(t *testing.T, do func(conn net.Conn, gone <-chan struct{})) (*Client, <-chan bool) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	ended := make(chan bool, 100)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			gone := make(chan struct{})
			go func() {
				defer conn.Close()
				conn.Read(make([]byte, 64<<10)) // the request, or enough of it
				go func() { io.Copy(io.Discard, conn); close(gone); ended <- true }()
				do(conn, gone)
			}()
		}
	}()
	c := New("http://"+listener.Addr().String()+"/v1", "m", "", 0)
	c.FirstTokenS, c.IdleS, c.TurnS = 0.6, 0.4, 1.0
	return c, ended
}

// forever sends the text again and again, with a pause (0: as fast as it can).
func forever(conn net.Conn, gone <-chan struct{}, pause time.Duration, text func(n int) string) {
	for n := 0; ; n++ {
		if _, err := io.WriteString(conn, text(n)); err != nil {
			return
		}
		select {
		case <-gone:
			return
		case <-time.After(pause):
		}
	}
}

func always(text string) func(int) string { return func(int) string { return text } }

// Whatever the server does, the reply ends when its limit is reached.
func TestNothingGetsAroundTheLimits(t *testing.T) {
	const slow, fast = 20 * time.Millisecond, 0
	unlike := func(n int) string { return word(fmt.Sprintf("w%d ", n*n*7919%99991)) }
	for name, c := range map[string]struct {
		begin string
		pause time.Duration
		more  func(int) string
		cut   string
		least float64
		most  float64
	}{
		"never a word":                         {"", 0, nil, "first-token", 0.6, 0.6},
		"only the headers":                     {headers, 0, nil, "first-token", 0.6, 0.6},
		"headers drop by drop":                 {"HTTP/1.1 200 OK\r\nX: ", slow, always("a"), "first-token", 0.6, 0.6},
		"comments before the first word":       {headers, slow, always(": keep-alive\n\n"), "first-token", 0.6, 0.6},
		"empty rows before the first word":     {headers, slow, always(word("")), "first-token", 0.6, 0.6},
		"a flood of empty rows":                {headers, fast, always(word("")), "first-token", 0.6, 0.6},
		"a flood of broken rows":               {headers, fast, always("data: {\n"), "first-token", 0.6, 0.6},
		"a flood of comments":                  {headers, fast, always(":\n"), "first-token", 0.6, 0.6},
		"an error that never ends":             {"HTTP/1.1 500 X\r\n\r\n", slow, always("a"), "first-token", 0.6, 0.6},
		"a line that never ends":               {headers + "data: ", slow, always("aaaaaaaa"), "first-token", 0.6, 0.6},
		"one word":                             {headers + word("hello"), 0, nil, "stall", 0.4, 0.4},
		"one thought":                          {headers + `data: {"choices":[{"delta":{"reasoning":"hm"}}]}` + "\n\n", 0, nil, "stall", 0.4, 0.4},
		"empty rows after a word":              {headers + word("hello"), slow, always(word("")), "stall", 0.4, 0.4},
		"a flood of empty rows after a word":   {headers + word("hello"), fast, always(word("")), "stall", 0.4, 0.4},
		"a flood of broken rows after a word":  {headers + word("hello"), fast, always("data: x\n"), "stall", 0.4, 0.4},
		"comments after a word":                {headers + word("hello"), slow, always(": ping\n\n"), "stall", 0.4, 0.4},
		"half a row after a word":              {headers + word("hello") + "data: {", slow, always(" "), "stall", 0.4, 0.4},
		"words for ever":                       {headers, slow, unlike, "turn-time", 1.0, 1.0},
		"words just in time":                   {headers, 150 * time.Millisecond, unlike, "turn-time", 1.0, 1.0},
		"the same word for ever":               {headers, fast, always(word("again ")), "repetition", 0, 0.3},
		"the same thought for ever":            {headers, fast, func(n int) string { return strings.Replace(unlike(n), "content", "reasoning_content", 1) }, "thinking", 0, 0.5},
		"whole, but the connection stays open": {headers + word("hello") + `data: {"choices":[{"delta":{},"finish_reason":"stop"}]}` + "\n\n", 0, nil, "", 0.4, 0.4},
		"whole and it says so":                 {headers + word("hello") + "data: [DONE]\n\n", 0, nil, "", 0, 0.1},
	} {
		t.Run(name, func(t *testing.T) {
			if c.more == nil || c.pause != fast { // a flood runs alone: on a Mac, floods side by side hold up every other connection
				t.Parallel()
			}
			client, ended := raw(t, func(conn net.Conn, gone <-chan struct{}) {
				io.WriteString(conn, c.begin)
				if c.more != nil {
					forever(conn, gone, c.pause, c.more)
				}
				<-gone
			})
			started := time.Now()
			reply, err := client.Chat([]Message{{Role: "user", Content: "x"}}, nil, 100, 0, 1, nil, "", nil)
			took := time.Since(started).Seconds()
			if err != nil || reply.Cut != c.cut || took < c.least || took > c.most+0.7 { // 0.7: a busy machine
				t.Errorf("cut %q (want %q) after %.2f s, %v", reply.Cut, c.cut, took, err)
			}
			if reply.Cut == "" && reply.Text != "hello" {
				t.Errorf("%q", reply.Text)
			}
			select { // the server is told to stop
			case <-ended:
			case <-time.After(5 * time.Second):
				t.Error("the connection is still open")
			}
		})
	}
}

func TestAConnectionThatIsNeverMadeEnds(t *testing.T) {
	c := New("http://example.invalid/v1", "m", "", 0)
	c.FirstTokenS = 0.3
	stuck := make(chan struct{})
	defer close(stuck)
	c.http.Transport.(*http.Transport).DialContext = func(context.Context, string, string) (net.Conn, error) {
		<-stuck // does not even listen to the one who gave up
		return nil, errors.New("too late")
	}
	started := time.Now()
	if reply, err := c.Chat(nil, nil, 1, 0, 1, nil, "", nil); reply.Cut != "first-token" || err != nil || time.Since(started) > 3*time.Second {
		t.Error(reply, err, time.Since(started))
	}
}

func TestAServerThatDoesNotReadTheRequest(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0") // nobody accepts
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	c := New("http://"+listener.Addr().String(), "m", "", 0)
	c.FirstTokenS = 0.3
	started := time.Now()
	if reply, err := c.Chat([]Message{{Role: "user", Content: strings.Repeat("a", 30<<20)}}, nil, 1, 0, 1, nil, "", nil); reply.Cut != "first-token" || err != nil || time.Since(started) > 20*time.Second { // 30 MB of text on a busy machine with the race detector took 5.3 s
		t.Error(reply.Cut, err, time.Since(started))
	}
}

// A process that was stopped (or a machine that slept) finds the words that came meanwhile: that is no silence.
func TestHeldUpIsNotSilence(t *testing.T) {
	client, _ := raw(t, func(conn net.Conn, gone <-chan struct{}) {
		io.WriteString(conn, headers+word("one "))
		time.Sleep(200 * time.Millisecond)
		io.WriteString(conn, word("two"))
		time.Sleep(700 * time.Millisecond)
		io.WriteString(conn, word(" three")+"data: [DONE]\n\n")
		<-gone
	})
	client.IdleS, client.TurnS = 0.5, 20
	client.Beat = func(float64, string) { time.Sleep(600 * time.Millisecond) }
	if reply, err := client.Chat(nil, nil, 1, 0, 1, nil, "", nil); err != nil || reply.Cut != "" || reply.Text != "one two three" {
		t.Error(reply, err)
	}
}

func TestHeartbeatWhileWaiting(t *testing.T) {
	client, _ := raw(t, func(conn net.Conn, gone <-chan struct{}) { <-gone })
	client.FirstTokenS = 0.5
	var dues []float64
	client.Beat = func(due float64, note string) {
		if note != "model" {
			t.Error(note)
		}
		dues = append(dues, due)
	}
	if _, err := client.Chat(nil, nil, 1, 0, 1, nil, "", nil); err != nil {
		t.Error(err)
	}
	if len(dues) == 0 || dues[0] < 6 || dues[0] > 6.1 {
		t.Error(dues)
	}
	client.FirstTokenS = 100
	_, why := newStream(client, nil, "", nil).limit()
	if why != "first-token" {
		t.Error(why)
	}
}

func TestWhatFails(t *testing.T) {
	for name, c := range map[string]struct {
		answer string
		error  string // "" for a whole reply
	}{
		"dropped at once":         {"", "EOF"},
		"dropped in the headers":  {"HTTP/1.1 200 OK\r\nX", "broken"},
		"dropped in the middle":   {headers + word("hello"), "the stream ended early"},
		"a chunk that is cut":     {"HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\nfff\r\n" + word("hello"), "unexpected EOF"},
		"cut when it was whole":   {"HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\nfff\r\n" + word("hello") + `data: {"choices":[{"delta":{},"finish_reason":"stop"}]}` + "\n\n", ""},
		"not a stream":            {"HTTP/1.1 200 OK\r\n\r\n" + `{"choices":[{"message":{"content":"hi"}}]}`, "the stream ended early"},
		"another program":         {"SSH-2.0-OpenSSH_9.6\r\n", "malformed HTTP"},
		"a redirect":              {"HTTP/1.1 302 X\r\nLocation: http://127.0.0.1:1/\r\nContent-Length: 0\r\n\r\n", "HTTP 302"},
		"an error in the stream":  {headers + `data: {"error":{"message":"Compute error"}}` + "\n\n", "Compute error"},
		"loading":                 {"HTTP/1.1 503 X\r\nContent-Length: 7\r\n\r\nloading", "HTTP 503: loading"},
		"bytes that are no UTF-8": {headers + "data: {\"choices\":[{\"delta\":{\"content\":\"\xff\"}}]}\n\n" + word("hello") + "data: [DONE]\n\n", ""},
	} {
		t.Run(name, func(t *testing.T) {
			client, _ := raw(t, func(conn net.Conn, gone <-chan struct{}) {
				time.Sleep(50 * time.Millisecond) // the request is read by now: no reset
				io.WriteString(conn, c.answer)
			})
			var last string
			var broken bool
			reply, err := client.Chat(nil, nil, 1, 0, 1, nil, "", func(text string, now bool) { last, broken = text, now })
			if c.error == "" {
				if err != nil || reply.Text != "hello" || reply.Cut != "" {
					t.Error(reply, err)
				}
				return
			}
			var down ServerDown
			if !errors.As(err, &down) || !strings.Contains(err.Error(), c.error) || !broken {
				t.Errorf("%v, kept %v", err, broken)
			}
			if name == "dropped in the middle" && last != "hello" {
				t.Errorf("lost: %q", last)
			}
		})
	}
	_, err := New("http://127.0.0.1:1/v1", "m", "", 0).Chat(nil, nil, 1, 0, 1, nil, "", nil)
	if refused := (ServerDown{}); !errors.As(err, &refused) || !strings.Contains(err.Error(), "refused") {
		t.Error(err)
	}
	for _, address := range []string{"", "::", "http://", "ftp://x/v1", "http://a b/", "http://[::1"} {
		if _, err := New(address, "m", "", 0).Chat(nil, nil, 1, 0, 1, nil, "", nil); err == nil {
			t.Error("no error for", address)
		}
	}
}

// ---- small questions ------------------------------------------------------------------------------------------------

func TestContextSizeOnTheDifferentServers(t *testing.T) {
	ollama := func(models string) map[string]string {
		return map[string]string{"GET /api/ps": `{"models":[` + models + `]}`, "POST /api/generate": `{"done":true}`}
	}
	for name, c := range map[string]struct {
		model   string
		answers map[string]string
		want    int
	}{
		"llama-server":                {"m", map[string]string{"GET /props": `{"default_generation_settings":{"n_ctx":4096,"params":{}},"total_slots":1}`}, 4096},
		"llama-server, number a text": {"m", map[string]string{"GET /props": `{"default_generation_settings":{"n_ctx":"8192"}}`}, 8192},
		"ollama":                      {"qwen3:1.7b", ollama(`{"name":"other:latest","context_length":99},{"name":"qwen3:1.7b","model":"qwen3:1.7b","context_length":4096}`), 4096},
		"ollama without a tag":        {"qwen3", ollama(`{"name":"qwen3:latest","model":"qwen3:latest","context_length":4096}`), 4096},
		"ollama, an old one":          {"qwen3", ollama(`{"name":"qwen3:latest"}`), 4096},
		"ollama, another model":       {"qwen3", ollama(`{"name":"qwen3:8b","context_length":9999}`), 4096},
		"nothing of that":             {"m", nil, 0},
		"LM Studio":                   {"m", map[string]string{"GET /props": `{"error":"Unexpected endpoint"}`, "POST /api/generate": `{"error":"Unexpected endpoint"}`, "GET /api/ps": `{"error":"Unexpected endpoint"}`}, 0},
		"strange":                     {"m", map[string]string{"GET /props": `[3]`, "POST /api/generate": ``, "GET /api/ps": `{"models":[3,null,{"name":"m","context_length":"x"}]}`}, 4096},
		"LM Studio, loaded":           {"m", map[string]string{"GET /api/v0/models": `{"data":[{"id":"x"},{"id":"m","state":"loaded","max_context_length":32768,"loaded_context_length":4000}]}`}, 4000},
		"LM Studio, not loaded":       {"m", map[string]string{"GET /api/v0/models": `{"data":[{"id":"m","state":"not-loaded","max_context_length":32768}]}`}, 8192},
		"LM Studio, a small one":      {"m", map[string]string{"GET /api/v0/models": `{"data":[{"id":"m","max_context_length":2048}]}`}, 2048},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if answer, there := c.answers[r.Method+" "+r.URL.Path]; there {
				io.WriteString(w, answer)
				return
			}
			http.NotFound(w, r)
		}))
		if got := New(server.URL+"/v1", c.model, "", 0).ContextSize(); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
		server.Close()
	}
}

func TestQuestionsAboutTheServer(t *testing.T) {
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		asked = append(asked, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization")+" "+string(body))
		if strings.Contains(string(body), "missing") {
			w.WriteHeader(404)
		}
		io.WriteString(w, `{"object":"list","data":[{"id":"a"},{"id":"b","n":1}]}`)
	}))
	defer server.Close()
	c := New(server.URL+"/v1/", "", "secret", 0)
	if !c.Healthy() || strings.Join(c.Models(), " ") != "a b" || c.FirstModel() != "a" || c.WantsKey() {
		t.Error("wrong answers")
	}
	asked = asked[:1]
	if status, said := c.Trial("missing"); status != 404 || !strings.Contains(said, "list") {
		t.Error(status, said)
	}
	want := `POST /v1/chat/completions Bearer secret {"model": "missing", "max_tokens": 1, "messages": [{"role": "user", "content": "hi"}]}`
	if asked[0] != "GET /v1/models Bearer secret " || asked[1] != want {
		t.Errorf("%q", asked)
	}
	server.Close()
	if c.Healthy() || c.Models() != nil || c.FirstModel() != "" || c.WantsKey() || c.ContextSize() != 0 {
		t.Error("answers without a server")
	}
	if c.http.Transport.(*http.Transport).Proxy != nil {
		t.Error("a proxy could read the prompts")
	}
}

func TestSmallQuestionsEndToo(t *testing.T) {
	t.Parallel()
	client, _ := raw(t, func(conn net.Conn, gone <-chan struct{}) {
		io.WriteString(conn, headers)
		forever(conn, gone, 50*time.Millisecond, always(" ")) // each read is fast, all of them take for ever
	})
	started := time.Now()
	if !client.Healthy() || time.Since(started) > 7*time.Second { // it does answer
		t.Error(time.Since(started))
	}
	started = time.Now()
	if status, said := client.Trial("m"); status != 200 || said != "" || time.Since(started) > 3*time.Second {
		t.Error(status, said, time.Since(started))
	}
	started = time.Now()
	if client.ContextSize() != 0 || time.Since(started) > 20*time.Second {
		t.Error(time.Since(started))
	}
}

func TestWhatCountsAsHealthy(t *testing.T) {
	for status, want := range map[int]bool{200: true, 307: true, 401: true, 404: true, 500: true, 502: false, 503: false, 504: false} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
		if got := New(server.URL, "m", "", 0).Healthy(); got != want {
			t.Error(status, got)
		}
		server.Close()
	}
}

func TestTheFirstModelCanChat(t *testing.T) {
	for list, want := range map[string]string{`"text-embedding-nomic", "BGE-Reranker", "qwen", "other"`: "qwen", `"some-Embed"`: "some-Embed", ``: ""} {
		var rows []string
		for _, name := range strings.Split(list, ", ") {
			rows = append(rows, `{"id":`+cmp.Or(name, "null")+`}`)
		}
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, `{"data":[`+strings.Join(rows, ",")+`]}`)
		}))
		if got := New(server.URL, "", "", 0).FirstModel(); got != want {
			t.Errorf("%s: %q", list, got)
		}
		server.Close()
	}
}

// TestSlowIsGivenMoreTime: a reply that was cut while it grew gets twice the time next, up to half an hour; an endless one does not.
func TestSlowIsGivenMoreTime(t *testing.T) {
	t.Parallel()
	client, _ := raw(t, func(conn net.Conn, gone <-chan struct{}) {
		io.WriteString(conn, headers)
		forever(conn, gone, 20*time.Millisecond, func(n int) string { return word(fmt.Sprint(n*7919%9973, " ")) })
	})
	client.TurnS = 0.3
	for _, c := range []struct {
		room        int
		turn, after float64
	}{{1000, 0.3, 0.6}, {1, 0.3, 0.3}, {1000, 0.6, 1.2}} {
		client.TurnS = c.turn
		reply, err := client.Chat([]Message{{Role: "user", Content: "hi"}}, nil, c.room, 0, 1, nil, "", nil)
		if err != nil || reply.Cut != "turn-time" || client.TurnS != c.after {
			t.Error(c, err, reply.Cut, client.TurnS)
		}
	}
}

// A server that is only out of order for a moment, with an error page that speaks of "more information", was taken for one that knows no
// "format". The same request without the switches worked, so they were left out from then on, and the model was never again told not to think.
func TestAnErrorThatPassesIsNoRefusalOfTheForm(t *testing.T) {
	const page = `<html><body role="main"><h1>Error</h1>More information about this error may be available in the server error log.</body></html>`
	for _, c := range []struct {
		status  int
		said    string
		refused bool
	}{{500, "More information about this error may be in the log.", false}, {502, page, false}, {503, page, false}, {504, page, false},
		{500, "Invalid json_schema", true}, {500, "response_format is unknown", true}, {500, "ChatTemplate failed", true}, {500, "the role system", true}} {
		asked := make(chan bool, 10)
		client, _ := raw(t, func(conn net.Conn, _ <-chan struct{}) {
			time.Sleep(20 * time.Millisecond)
			if asked <- true; len(asked) == 1 {
				fmt.Fprintf(conn, "HTTP/1.1 %d X\r\nContent-Length: %d\r\n\r\n%s", c.status, len(c.said), c.said)
				return
			}
			io.WriteString(conn, headers+word("hello")+"data: [DONE]\n\n")
		})
		_, err := client.Chat([]Message{{Role: "user", Content: "x"}}, nil, 100, 0, 1, nil, "", nil)
		if (err == nil) != c.refused || client.without["switches"] != c.refused {
			t.Errorf("%d %s: error %v, left out from now on: %v", c.status, c.said, err, client.without)
		}
	}
}

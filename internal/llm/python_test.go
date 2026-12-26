package llm

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
)

// replay is a server that sends exactly these bytes, in pieces of any size, and remembers what it was asked.
type replay struct {
	net.Listener
	status string
	raw    string
	asked  string
	times  int

	refuses                []any // parts of a request that it does not take
	refusal, refusalStatus string
}

// takes says whether the request is without the parts that the server refuses. The same as parts in cases.py.
func (r *replay) takes(body string) bool {
	asked := object(body)
	messages := rows(asked.Get("messages"))
	there := map[string]bool{"switches": asked.Has("reasoning_budget_tokens"), "schema": asked.Has("response_format"),
		"system": messages[0].String("role") == "system", "last": messages[len(messages)-1].String("role") == "assistant"}
	return !slices.ContainsFunc(r.refuses, func(part any) bool { return there[part.(string)] })
}

func newReplay(t *testing.T) *replay {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r := &replay{Listener: listener}
	t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			r.answer(conn)
		}
	}()
	return r
}

func (r *replay) answer(conn net.Conn) {
	defer conn.Close()
	req, err := http.ReadRequest(bufio.NewReader(conn))
	if err != nil {
		return
	}
	body, _ := io.ReadAll(req.Body)
	r.asked = string(body)
	r.times++
	raw := "HTTP/1.0 " + r.status + " X\r\n\r\n" + r.raw
	if !r.takes(r.asked) {
		raw = "HTTP/1.0 " + r.refusalStatus + " X\r\n\r\n" + r.refusal
	}
	for raw != "" {
		n := min(len(raw), 1+rand.Intn(4000))
		if _, err := io.WriteString(conn, raw[:n]); err != nil {
			return
		}
		raw = raw[n:]
	}
}

// TestSameAsPython replays streams of every kind and compares with what the Python client made of them. More of them:
// UNTILDONE_SEEDS="2 3 4".
func TestSameAsPython(t *testing.T) {
	packed, err := os.ReadFile("testdata/cases.jsonl.gz")
	if err != nil {
		t.Fatal(err)
	}
	in, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		t.Fatal(err)
	}
	same(t, "1", in)
	for _, seed := range strings.Fields(os.Getenv("UNTILDONE_SEEDS")) {
		out, err := exec.Command("python3", "testdata/cases.py", seed, "3000").Output()
		if err != nil {
			t.Fatal(err)
		}
		same(t, seed, bytes.NewReader(out))
	}
}

func conversation(value any) []Message {
	out := []Message{}
	for _, m := range value.([]any) {
		out = append(out, Message{m.([]any)[0].(string), m.([]any)[1].(string)})
	}
	return out
}

func same(t *testing.T, seed string, in io.Reader) {
	server, lines, count := newReplay(t), bufio.NewReader(in), map[string]int{}
	for {
		line, err := lines.ReadString('\n')
		if err == io.EOF {
			break
		}
		value, err := py.Loads(line)
		if err != nil {
			t.Fatal(err)
		}
		row := value.(*py.Object)
		count[row.String("kind")]++
		switch row.String("kind") {
		case "repetition":
			if got := Repetition(row.String("text")); got != row.String("unit") {
				t.Errorf("seed %s, repetition in %q\n got %q\nwant %q", seed, row.String("text"), got, row.String("unit"))
			}
		case "key":
			if got := Key(conversation(row.Get("messages"))); got != row.String("key") {
				t.Errorf("seed %s, key of %s: %s", seed, line, got)
			}
		case "kept":
			count["steps"] += sameKept(t, row.Get("steps").([]any))
		case "chat":
			client := New("http://"+server.Addr().String()+"/v1/", row.String("model"), "key", int(row.Get("think").(int64)))
			client.Extra = row.Get("extra").(*py.Object)
			client.Window = int(row.Get("window").(int64))
			server.refuses = row.Get("refuses").([]any)
			for _, turn := range row.Get("turns").([]any) {
				count["turns"]++
				if !sameTurn(t, client, server, turn.(*py.Object)) {
					t.Fatalf("seed %s, chat %d", seed, count["chat"])
				}
			}
		}
	}
	t.Log("seed", seed, count)
	if count["turns"] < 100 {
		t.Error("where are the cases?")
	}
}

func sameTurn(t *testing.T, client *Client, server *replay, turn *py.Object) bool {
	t.Helper()
	server.status, server.raw = py.Str(turn.Get("status")), turn.String("raw")
	refusal := turn.Get("refusal").([]any)
	server.refusalStatus, server.refusal, server.times = py.Str(refusal[0]), refusal[1].(string), 0
	var stops []Stop
	for _, stop := range turn.Get("stops").([]any) {
		stop := stop.([]any)
		stops = append(stops, Stop{stop[0].(string), stop[1].(string), int(stop[2].(int64))})
	}
	kept, last, now := 0, "", false
	reply, err := client.Chat(conversation(turn.Get("messages")), turn.Get("schema"), int(turn.Get("max_tokens").(int64)), turn.Get("temperature").(float64),
		turn.Get("seed").(int64), stops, turn.String("so_far"), func(text string, end bool) { kept, last, now = kept+1, text, end })
	var down ServerDown
	var overflow ContextOverflow
	problem := ""
	switch {
	case errors.As(err, &overflow):
		problem = fmt.Sprintf("overflow %d %s", overflow.Window, err)
	case errors.As(err, &down):
		problem = "down "
		if !strings.HasPrefix(err.Error(), "not a chat") {
			problem += err.Error()
		}
	}
	good := true
	check := func(what string, got, want any) {
		if a, b := py.Dumps(got, false), py.Dumps(want, false); a != b {
			t.Errorf("%s\n got %.1500s\nwant %.1500s", what, a, b)
			good = false
		}
	}
	check("error", problem, turn.String("error"))
	var without []string
	for part, is := range client.without {
		if is {
			without = append(without, part)
		}
	}
	slices.Sort(without)
	check("without", append([]string{}, without...), turn.Get("without"))
	check("requests", server.times, turn.Get("times"))
	check("request", server.asked, turn.String("asked"))
	check("patience", client.patience, turn.Get("patience"))
	check("kept", []any{kept, last, now}, []any{turn.Get("kept"), turn.Get("last"), turn.Get("now")})
	if err == nil {
		usage, _ := turn.Get("usage").(*py.Object)
		check("usage", len(reply.Usage), usage.Len())
		for _, name := range usage.Keys() {
			check("usage", reply.Usage.Tokens(name), usage.Get(name))
		}
		check("reply", []any{reply.Text, reply.Thinking, reply.Finish, reply.Cut, reply.FirstTokenS > 0},
			[]any{turn.Get("text"), turn.Get("thinking"), turn.Get("finish"), turn.Get("cut"), turn.Get("began")})
	}
	return good
}

func sameKept(t *testing.T, steps []any) int {
	at := time.Now()
	clock = func() time.Time { return at }
	defer func() { clock = time.Now }()
	path := t.TempDir() + "/replies.json"
	if len(steps) > 0 {
		if text, there := steps[0].(*py.Object).Get("before").(string); there {
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	kept := NewKept(path)
	for n, step := range steps {
		step := step.(*py.Object)
		key, text := step.String("key"), step.String("text")
		var got any
		switch step.String("do") {
		case "new":
			kept = NewKept(path)
		case "whole":
			if reply, there := kept.Whole(key); there {
				got = []string{reply.Text, reply.Finish}
			}
		case "half":
			got = kept.Half(key)
		case "grow":
			kept.Grow(key, text, step.Get("now") == true)
		case "longer":
			got = kept.Longer(key, text)
		case "complete":
			kept.Complete(key, Reply{Text: text, Finish: "stop", Cut: step.String("cut")})
		case "over":
			kept.TurnOver()
		case "wait":
			at = at.Add(1500 * time.Millisecond)
		}
		file, err := os.ReadFile(path)
		if a, b := py.Dumps(got, false), py.Dumps(step.Get("got"), false); a != b || string(file) != step.String("file") || (err == nil) != (step.Get("file") != nil) {
			t.Fatalf("step %d, %s\n got %s\n%s\nwant %s\n%s", n, py.Dumps(step, false), a, file, b, step.String("file"))
		}
	}
	return len(steps)
}

// TestTable runs the table of the contract that every implementation has to pass (tests/cases).
func TestTable(t *testing.T) {
	text, err := os.ReadFile("../../tests/cases/repetition.json")
	if err != nil {
		t.Fatal(err)
	}
	table, err := py.Loads(string(text))
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range table.(*py.Object).Get("cases").([]any) {
		one := one.(*py.Object)
		given, _ := one.Get("in").(string)
		if parts, good := one.Get("in").(*py.Object); good {
			given = parts.String("start") + strings.Repeat(parts.String("again"), int(parts.Get("times").(int64))) + parts.String("end")
		}
		if got := Repetition(given); got != one.String("out") {
			t.Errorf("%s: got %q, want %q", one.String("name"), got, one.String("out"))
		}
	}
}

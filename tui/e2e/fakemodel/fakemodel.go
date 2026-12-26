// Package fakemodel is an OpenAI-compatible server that needs no model: it does what the request's schema asks for, or misbehaves on demand.
package fakemodel

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

type Mode string

const (
	Good Mode = "good"
	Slow Mode = "slow" // good, but a few words per second
	Hold Mode = "hold" // connects and says nothing until the mode changes, then it is good
	Loop Mode = "loop" // the same sentence for ever
	Fail Mode = "fail" // HTTP 500
	Drop Mode = "drop" // hangs up in the middle of a reply
	Talk Mode = "talk" // friendly prose, no action
)

type Model struct {
	Names []string
	// Key is what every request has to bring; "": nothing. To be set before the first one.
	Key string
	// Write gives the content of a file; nil: words that the prompt greps for.
	Write func(path, prompt string) string

	mu      sync.Mutex
	mode    Mode
	changed chan struct{}
	addr    string
	server  *http.Server
	count   int
	last    string
}

func New() *Model {
	return &Model{Names: []string{"fake-small", "fake-large"}, mode: Good, changed: make(chan struct{}), addr: "127.0.0.1:0"}
}

// Start listens; after Stop it comes back at the same address.
func (m *Model) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, err := net.Listen("tcp", m.addr)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /props", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"default_generation_settings": map[string]any{"n_ctx": 8192}})
	})
	mux.HandleFunc("GET /v1/models", func(w http.ResponseWriter, _ *http.Request) {
		rows := []map[string]string{}
		for _, n := range m.Names {
			rows = append(rows, map[string]string{"id": n, "object": "model"})
		}
		reply(w, map[string]any{"object": "list", "data": rows})
	})
	mux.HandleFunc("POST /v1/chat/completions", m.chat)
	m.addr, m.server = l.Addr().String(), &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if m.Key != "" && r.Header.Get("Authorization") != "Bearer "+m.Key {
			http.Error(w, "no key", http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r)
	})}
	go func(s *http.Server) { _ = s.Serve(l) }(m.server)
	return nil
}

// Stop cuts every connection, like a server that was killed.
func (m *Model) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.server != nil {
		_ = m.server.Close()
		m.server = nil
	}
}

func (m *Model) URL() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return "http://" + m.addr + "/v1"
}

func (m *Model) Set(mode Mode) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mode = mode
	close(m.changed)
	m.changed = make(chan struct{})
}

// Requests is how many replies were asked for, and the last prompt.
func (m *Model) Requests() (int, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.count, m.last
}

func (m *Model) now() (Mode, chan struct{}) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.mode, m.changed
}

type message struct{ Role, Content string }

type request struct {
	Messages []message
	Format   struct {
		JSON struct{ Schema map[string]any } `json:"json_schema"`
	} `json:"response_format"`
	Stream bool
}

func reply(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}

var errGone = errors.New("the client is gone")

func (m *Model) chat(w http.ResponseWriter, r *http.Request) {
	var ask request
	if err := json.NewDecoder(r.Body).Decode(&ask); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	prompt := ""
	for _, msg := range ask.Messages {
		prompt += msg.Content + "\n"
	}
	m.mu.Lock()
	m.count++
	m.last = prompt
	m.mu.Unlock()

	mode, changed := m.now()
	for mode == Hold {
		select {
		case <-changed:
		case <-r.Context().Done():
			return
		}
		mode, changed = m.now()
	}
	if mode == Fail {
		http.Error(w, `{"error":"Compute error"}`, http.StatusInternalServerError)
		return
	}
	text := m.answer(ask, prompt)
	if mode == Talk {
		text = "Sure! That is a great idea. Let me know how I can help you with it."
	}
	if !ask.Stream {
		reply(w, map[string]any{"choices": []any{map[string]any{"message": map[string]string{"role": "assistant", "content": text}, "finish_reason": "stop"}}})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	send := func(content, finish string) error {
		choice := map[string]any{"index": 0, "delta": map[string]string{"content": content}, "finish_reason": nil}
		if finish != "" {
			choice["finish_reason"] = finish
		}
		data, _ := json.Marshal(map[string]any{"choices": []any{choice}})
		if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
			return errGone
		}
		w.(http.Flusher).Flush()
		return r.Context().Err()
	}
	pause := time.Duration(0)
	switch mode {
	case Loop:
		for send("I will now think about the file once more. ", "") == nil {
			time.Sleep(time.Millisecond)
		}
		return
	case Drop:
		_ = send(text[:len(text)/2], "")
		panic(http.ErrAbortHandler)
	case Slow:
		pause = 200 * time.Millisecond
	}
	for part := range slices.Chunk([]rune(text), 8) {
		if send(string(part), "") != nil {
			return
		}
		time.Sleep(pause)
	}
	if send("", "stop") == nil {
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}
}

var (
	fileName = regexp.MustCompile(`[\w-]+\.(?:txt|md|py|sh|html|json)\b`)
	wanted   = regexp.MustCompile(`grep -q[a-zA-Z]* (?:-- )?(?:'([^']+)'|"([^"]+)"|([\w.-]+))`)
	content  = regexp.MustCompile(`(?:complete content of|end of) ([\w./-]*\w)`)
	taskPart = regexp.MustCompile(`(?s)TASK\n(.*?)\n\n(?:STEP|FILES NOW)`)
	stepPart = regexp.MustCompile(`(?s)STEP\n(.*?)\n\nFILES NOW`)
)

// answer looks at the shape that is asked for more than at the words of the prompt, so that the engine may change its prompts.
func (m *Model) answer(ask request, prompt string) string {
	schema := ask.Format.JSON.Schema
	if schema == nil {
		path := "file.txt"
		if found := content.FindAllStringSubmatch(prompt, -1); found != nil {
			path = found[len(found)-1][1]
		}
		if m.Write != nil {
			return "```\n" + m.Write(path, prompt) + "```"
		}
		return "```\n" + words(prompt) + "```"
	}
	if options, ok := schema["anyOf"].([]any); ok {
		return action(options, prompt)
	}
	value := map[string]any{}
	props, _ := schema["properties"].(map[string]any)
	for name, one := range props {
		shape, _ := one.(map[string]any)
		enum, _ := shape["enum"].([]any)
		switch {
		case name == "steps":
			value[name] = steps(prompt)
		case name == "contains" && shape["type"] == "array":
			value[name] = []string{"hello"}
		case name == "contains":
			value[name] = "hello"
		case name == "check":
			value[name] = "grep -q hello " + firstFile(prompt)
		case len(enum) > 0:
			value[name] = enum[0]
		case shape["type"] == "integer":
			value[name] = 1
		default:
			value[name] = firstFile(prompt)
		}
	}
	out, _ := json.Marshal(value)
	return string(out)
}

func words(prompt string) string {
	lines := []string{"hello from the fake model"}
	for _, found := range wanted.FindAllStringSubmatch(prompt, -1) {
		if word := found[1] + found[2] + found[3]; !slices.Contains(lines, word) {
			lines = append(lines, word)
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

func firstFile(prompt string) string {
	for _, part := range []*regexp.Regexp{stepPart, taskPart} {
		if found := part.FindStringSubmatch(prompt); found != nil {
			if name := fileName.FindString(found[1]); name != "" {
				return name
			}
		}
	}
	if name := fileName.FindString(prompt); name != "" {
		return name
	}
	return "hello.txt"
}

func steps(prompt string) any {
	if found := taskPart.FindStringSubmatch(prompt); found != nil {
		prompt = found[1]
	}
	names := []string{}
	for _, name := range fileName.FindAllString(prompt, -1) {
		if !slices.Contains(names, name) && len(names) < 6 {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		names = []string{"hello.txt"}
	}
	rows := []map[string]any{}
	for _, name := range names {
		rows = append(rows, map[string]any{"asked": name, "file": name, "do": "Write " + name + " with a greeting that says hello", "contains": []string{"hello"}})
	}
	return rows
}

func action(options []any, prompt string) string {
	tools := map[string]map[string]any{}
	for _, one := range options {
		option, _ := one.(map[string]any)
		props, _ := option["properties"].(map[string]any)
		tool, _ := props["tool"].(map[string]any)
		name, _ := tool["const"].(string)
		tools[name] = props
	}
	out := map[string]any{"thought": "The file is missing, so I write it."}
	for _, name := range []string{"write_file", "append_file", "run", "delete", "read_file", "done"} {
		props, ok := tools[name]
		if !ok {
			continue
		}
		out["tool"] = name
		if _, ok := props["command"]; ok {
			out["command"] = "ls -la"
		}
		if path, ok := props["path"].(map[string]any); ok {
			out["path"] = firstFile(prompt)
			if enum, ok := path["enum"].([]any); ok && len(enum) > 0 {
				out["path"] = enum[0]
			}
		}
		break
	}
	data, _ := json.Marshal(out)
	return string(data)
}

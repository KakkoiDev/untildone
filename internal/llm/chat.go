package llm

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/KakkoiDev/untildone/internal/py"
)

// row is one thing the reading side has to say.
type row struct {
	kind   byte // 'd': a "data:" line, 'h': an HTTP status other than 200, 'e': a failure, '.': the end
	status int
	text   []byte
}

var tooLong = regexp.MustCompile(`(?i)context|too (long|large)|exceed`)

func (c *Client) body(messages []Message, schema any, maxTokens int, temperature float64, seed int64) *py.Object {
	if c.patience > 400 {
		maxTokens += c.patience / 3 // thinking must not use up the answer
	}
	body := py.NewObject("model", c.Model, "messages", messages, "stream", true, "max_tokens", maxTokens,
		"temperature", temperature, "seed", seed, "stream_options", py.NewObject("include_usage", true))
	// llama-server ends the thought itself at this many tokens, and the model goes on to its answer. A cut only ends the turn.
	body.Set("reasoning_budget_tokens", c.thinkChars/5)
	if c.thinkChars == 0 { // each server reads the one it knows and ignores the other
		body.Set("chat_template_kwargs", py.NewObject("enable_thinking", false))
		body.Set("reasoning_effort", "none")
	}
	if schema != nil {
		body.Set("response_format", py.NewObject("type", "json_schema",
			"json_schema", py.NewObject("name", "action", "strict", true, "schema", schema)))
	}
	for _, key := range c.Extra.Keys() {
		body.Set(key, c.Extra.Get(key))
	}
	return body
}

// read sends the request and passes on what comes back until ctx ends. It runs beside Chat, so that nothing it waits for
// (a name, a connection, a line that never ends) can hold up the limits.
func (c *Client) read(ctx context.Context, body string, out chan<- row) {
	say := func(r row) bool {
		select {
		case out <- r:
			return true
		case <-ctx.Done():
			return false
		}
	}
	res, err := c.request(ctx, "POST", c.api("/chat/completions"), body)
	if err != nil {
		say(row{kind: 'e', text: []byte(err.Error())})
		return
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		text, _ := io.ReadAll(io.LimitReader(res.Body, 8000))
		say(row{kind: 'h', status: res.StatusCode, text: text})
		return
	}
	in := bufio.NewReaderSize(res.Body, 64<<10)
	var line []byte
	for {
		part, err := in.ReadSlice('\n')
		line = append(line, part...)
		if len(line) > largest {
			say(row{kind: 'e', text: []byte("a line without an end")})
			return
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if data, found := bytes.CutPrefix(bytes.TrimSpace(line), []byte("data:")); found {
			if !say(row{kind: 'd', text: bytes.Clone(bytes.TrimSpace(data))}) {
				return
			}
		}
		line = line[:0]
		if err == io.EOF {
			say(row{kind: '.'})
			return
		}
		if err != nil {
			say(row{kind: 'e', text: []byte(err.Error())})
			return
		}
	}
}

// Chat asks for one reply. The error is a ServerDown or a ContextOverflow; what the harness stopped is a Reply with a Cut.
//
// schema is nil, or what the reply must look like. stops: the first one in the list that is over its room counts. soFar is
// the beginning of the reply, when the messages already end with it. keep (may be nil) gets the text while it arrives, and
// once more with now=true when the server breaks it off.
func (c *Client) Chat(messages []Message, schema any, maxTokens int, temperature float64, seed int64, stops []Stop,
	soFar string, keep func(text string, now bool)) (Reply, error) {
	if keep == nil {
		keep = func(string, bool) {}
	}
	body := py.Dumps(c.body(messages, schema, maxTokens, temperature, seed), true)
	ctx, cancel := context.WithCancel(context.Background())
	incoming, gone := make(chan row, 64), make(chan struct{})
	s := newStream(c, stops, soFar, keep)
	go func() {
		defer close(gone)
		c.read(ctx, body, incoming)
	}()
	defer func() {
		cancel() // closes the connection, which also makes the server stop generating
		select {
		case <-gone:
		case <-time.After(time.Second):
		}
	}()
	for !s.ended {
		now := time.Now()
		limit, why := s.limit()
		c.Beat(max(1, limit.Sub(now).Seconds())+5, "model")
		timer := time.NewTimer(max(0, min(limit.Sub(now), quick)))
		var got row
		select {
		case got = <-incoming:
		case <-timer.C:
			select {
			case got = <-incoming: // already here: this process was held up, not the server
			default:
			}
		}
		timer.Stop()
		if got.kind != 0 {
			if err := s.take(got); err != nil {
				if _, down := err.(ServerDown); down {
					keep(s.reply.Text, true)
				}
				return Reply{}, err
			}
			limit, why = s.limit()
		}
		if !s.ended && !time.Now().Before(limit) { // also when rows without a word in them keep coming
			s.cut(why)
		}
	}
	s.reply.Seconds = time.Since(s.started).Seconds()
	return s.reply, nil
}

// stream is one reply while it arrives.
type stream struct {
	c       *Client
	stops   []Stop
	keep    func(string, bool)
	started time.Time

	reply    Reply
	text     strings.Builder // reply.Text shares its memory
	thinking strings.Builder
	chars    int       // of the text
	thought  int       // characters of thinking
	found    []int     // where each stop begins, in characters; -1: not yet
	searched int       // bytes of the text already searched for stops
	last     time.Time // of the last word
	seen     bool
	checked  int
	ended    bool
}

func newStream(c *Client, stops []Stop, soFar string, keep func(string, bool)) *stream {
	s := &stream{c: c, stops: stops, keep: keep, started: time.Now(), reply: Reply{Usage: Usage{}}}
	s.setText(soFar)
	return s
}

func (s *stream) setText(text string) {
	s.text = strings.Builder{}
	s.text.WriteString(text)
	s.reply.Text, s.chars, s.searched = text, utf8.RuneCountInString(text), 0
	s.found = make([]int, len(s.stops))
	for i := range s.found {
		s.found[i] = -1
	}
}

func (s *stream) cut(why string) { s.reply.Cut, s.ended = why, true }

// limit is when to stop if nothing more is said, and what that is called.
func (s *stream) limit() (time.Time, string) {
	if !s.seen {
		return s.started.Add(seconds(s.c.FirstTokenS)), "first-token"
	}
	silence := s.last.Add(seconds(s.c.IdleS))
	if turn := s.started.Add(seconds(s.reply.FirstTokenS + s.c.TurnS)); turn.Before(silence) {
		return turn, "turn-time"
	}
	if s.reply.Finish != "" {
		return silence, "" // it is whole, only the connection stays open
	}
	return silence, "stall"
}

func down(format string, args ...any) error { return ServerDown{fmt.Sprintf(format, args...)} }

func (s *stream) take(got row) error {
	switch got.kind {
	case 'h':
		text := py.Head(strings.ToValidUTF8(string(got.text), "\uFFFD"), 2000)
		if (got.status == 400 || got.status == 413) && tooLong.MatchString(text) {
			return ContextOverflow{text}
		}
		return down("HTTP %d: %s", got.status, py.Head(text, 300))
	case 'e', '.':
		if s.reply.Finish != "" {
			s.ended = true // the reply is whole, however the connection ended
			return nil
		}
		if got.kind == 'e' {
			return down("%s", got.text)
		}
		return down("the stream ended early")
	}
	if string(got.text) == "[DONE]" {
		s.ended = true
		return nil
	}
	if !utf8.Valid(got.text) {
		return nil
	}
	value, err := py.Loads(string(got.text))
	if err != nil {
		return nil
	}
	return s.chunk(value)
}

func strange(what any) error {
	return down("not a chat reply: %s", py.Head(py.Dumps(what, false), 200))
}

func (s *stream) chunk(value any) error {
	chunk, good := value.(*py.Object)
	if !good {
		return strange(value)
	}
	choices, good := chunk.Get("choices").([]any)
	if !good && py.Truthy(chunk.Get("choices")) {
		return strange(value)
	}
	for _, choice := range choices {
		choice, good := choice.(*py.Object)
		if !good {
			return strange(value)
		}
		if _, good := choice.Get("delta").(*py.Object); !good && py.Truthy(choice.Get("delta")) {
			return strange(value)
		}
	}
	if problem := chunk.Get("error"); py.Truthy(problem) {
		return down("%s", py.Head(py.Dumps(problem, false), 300))
	}
	if usage, good := chunk.Get("usage").(*py.Object); good && usage.Len() > 0 {
		s.reply.Usage = Usage{}
		for _, key := range usage.Keys() {
			if n, good := usage.Get(key).(int64); good {
				s.reply.Usage[key] = int(n)
			}
		}
	}
	for _, choice := range choices {
		choice := choice.(*py.Object)
		delta, _ := choice.Get("delta").(*py.Object)
		text, good := words(delta.Get("content"))
		thinking, too := words(delta.Get("reasoning_content"))
		if too && thinking == "" {
			thinking, too = words(delta.Get("reasoning"))
		}
		if !good || !too {
			return strange(delta)
		}
		if text != "" || thinking != "" {
			s.last = time.Now()
			if !s.seen {
				s.seen, s.reply.FirstTokenS = true, s.last.Sub(s.started).Seconds()
			}
		}
		s.text.WriteString(text)
		s.thinking.WriteString(thinking)
		s.chars += utf8.RuneCountInString(text)
		s.thought += utf8.RuneCountInString(thinking)
		if finish := choice.String("finish_reason"); finish != "" {
			s.reply.Finish = finish
		}
	}
	s.reply.Text, s.reply.Thinking = s.text.String(), s.thinking.String()
	s.judge()
	return nil
}

// judge looks at the reply as it is now and cuts it when it should not go on.
func (s *stream) judge() {
	const open, shut = "<think>", "</think>"
	inline := strings.HasPrefix(py.Lstrip(s.reply.Text), open) // a server that does not separate the two
	if inside, after, ended := strings.Cut(s.reply.Text, shut); inline && ended {
		s.thinking = strings.Builder{}
		s.thinking.WriteString(inside)
		s.reply.Thinking, s.thought = inside, utf8.RuneCountInString(inside)
		s.setText(after)
		inline = strings.HasPrefix(py.Lstrip(after), open)
	}
	inside := s.thought
	if inside == 0 && inline {
		inside = s.chars
	}
	if why := s.over(); why != "" {
		s.cut(why)
		return
	}
	s.keep(s.reply.Text, false)
	if size := s.chars + s.thought; size-s.checked >= 120 {
		s.checked = size
		text := s.reply.Text
		if text == "" {
			text = s.reply.Thinking
		}
		if Repetition(text) != "" {
			s.cut("repetition")
			return
		}
	}
	if inside > s.c.patience && (py.Strip(s.reply.Text) == "" || s.thought == 0) {
		s.cut("thinking")
		s.c.patience = min(16000, s.c.patience*2) // endless thinking stays cut; long thinking gets to its answer
	}
}

// over is the cut of the first stop that has used up its room.
func (s *stream) over() string {
	text := s.reply.Text
	for i, stop := range s.stops {
		if s.found[i] < 0 {
			from := max(0, s.searched-len(stop.Text))
			if at := strings.Index(text[from:], stop.Text); at >= 0 {
				s.found[i] = utf8.RuneCountInString(text[:from+at])
			}
		}
	}
	s.searched = len(text)
	for i, stop := range s.stops {
		if s.found[i] >= 0 && s.chars-s.found[i] > stop.Room+utf8.RuneCountInString(stop.Text) {
			return stop.Cut
		}
	}
	return ""
}

// words is the text of a part of a reply; false when it is something else than text.
func words(value any) (string, bool) {
	text, good := value.(string)
	return text, good || !py.Truthy(value)
}

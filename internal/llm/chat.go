package llm

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/KakkoiDev/untildone/internal/guard"
	"github.com/KakkoiDev/untildone/internal/py"
)

// row is one thing the reading side has to say.
type row struct {
	kind   byte // 'd': a "data:" line, 'h': an error the server sent (status 0: inside the stream), 'e': a failure, '.': the end
	status int
	text   []byte
	away   bool // 'e': no connection was made
}

// plainText takes the power out of what looks like the mark of another speaker. The server reads such marks also in the middle of a text,
// so a file of the project or a page with "<|system|>" in it could speak to the model as if it were us.
func plainText(messages []Message) []Message {
	out := make([]Message, len(messages))
	for i, m := range messages {
		out[i] = Message{m.Role, guard.Unmark(m.Content), m.Thinking}
	}
	return out
}

func (c *Client) body(messages []Message, schema any, maxTokens int, temperature float64, seed int64) *py.Object {
	// A question asked without thinking has no thought to make room for. It got the room all the same, 5,000 tokens on top of 80 for one
	// line, and a 40B model that wrote the line went on for 30,000 characters: 580 seconds of six runs of ten minutes.
	if c.patience > 400 && (!c.Quiet || c.deaf) {
		maxTokens += c.patience / 3 // thinking must not use up the answer
	}
	if half := c.Window / 2; half > 0 {
		maxTokens = min(maxTokens, half) // vLLM refuses more than the window holds
	}
	body := py.NewObject("model", c.Model, "messages", plainText(messages), "stream", true, "max_tokens", maxTokens,
		"temperature", temperature, "seed", seed, "stream_options", py.NewObject("include_usage", true))
	// llama-server ends the thought itself at this many tokens, and the model goes on to its answer. A cut only ends the turn.
	think := c.thinkChars
	if c.Quiet {
		think = 0
	} else if c.Brief && (think == ThinkOn || think > briefThought) {
		think = briefThought
	} else if think == ThinkOn {
		think = fullThought
	}
	body.Set("reasoning_budget_tokens", think/5)
	if think > 0 {
		body.Set("reasoning_budget_message", enough)
		// only where a form holds the answer: in free text the pulled token would be written into the answer itself
		if id := c.endOfThought(); c.Pull > 0 && id > 0 && schema != nil {
			body.Set("logit_bias", []any{[]any{id, c.Pull}})
		}
	}
	if think == 0 { // each server reads the one it knows and ignores the other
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
		var call *net.OpError
		say(row{kind: 'e', text: []byte(err.Error()), away: errors.As(err, &call) && call.Op == "dial"})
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
		line = bytes.TrimSpace(line)
		var found row
		if data, isData := bytes.CutPrefix(line, []byte("data:")); isData {
			found = row{kind: 'd', text: data}
		} else if problem, isError := bytes.CutPrefix(line, []byte("error:")); isError { // older llama-server
			found = row{kind: 'h', text: problem}
		} else if bytes.HasPrefix(line, []byte("{")) { // not a stream: an error with status 200, or the whole reply at once
			found = row{kind: 'd', text: line}
		}
		if found.kind != 0 {
			found.text = bytes.Clone(bytes.TrimSpace(found.text))
			if !say(found) {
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
	soFar string, keep func(text string, now bool)) (reply Reply, err error) {
	if keep == nil {
		keep = func(string, bool) {}
	}
	if !c.AsShown {
		// A mark that went out with a space comes back without it, also in what is kept of a reply that is not finished.
		var all, written []string
		for _, m := range messages {
			all = append(all, m.Content)
			if m.Role != "assistant" {
				written = append(written, m.Content)
			}
		}
		back, store := guard.Back(all, written), keep
		keep = func(text string, now bool) { store(back(text), now) }
		defer func() { reply.Text = back(reply.Text) }()
	}
	body := c.body(messages, schema, maxTokens, temperature, seed)
	if body.Get("logit_bias") != nil {
		// The pull goes on after the thought has ended, and where a sentence of the answer ends the token comes once more, as text in a
		// string of the form (1 of 4 answers of a 40B model). It is never part of an answer.
		defer func() { reply.Text = strings.ReplaceAll(reply.Text, "</think>", "") }()
	}
	var first error
	for _, more := range forms {
		without, isNew := maps.Clone(c.without), more == nil
		for _, part := range more {
			isNew = isNew || !without[part]
			without[part] = true
		}
		// what is not in the request cannot be what the server refuses
		if !isNew || schema == nil && slices.Equal(more, []string{"schema"}) || (!thoughtful(messages) || c.without["switches"]) && slices.Equal(more, []string{"thoughts"}) {
			continue
		}
		reply, err := c.stream(simpler(body, without), stops, soFar, keep)
		var no refused
		if errors.As(err, &no) {
			if first == nil {
				first = ServerDown{Reason: no.reason}
			}
			continue
		}
		if err == nil {
			without["schema"] = false // tried again every time: it may be only this one
			c.without = without
		}
		return reply, err
	}
	return Reply{}, first
}

// stream sends one request and follows the reply to its end.
func (c *Client) stream(asked *py.Object, stops []Stop, soFar string, keep func(string, bool)) (Reply, error) {
	body, room := py.Dumps(asked, true), whole(asked.Get("max_tokens"))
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
		limit, why := s.end()
		c.Beat(max(1, limit.Sub(now).Seconds())+5, "model")
		if !s.seen && c.Silent != nil {
			c.Silent(now.Sub(s.started).Seconds())
		}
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
				if _, tooLong := err.(ContextOverflow); !tooLong {
					keep(s.reply.Text, true)
				}
				return Reply{}, err
			}
			limit, why = s.end()
		}
		if !s.ended && !time.Now().Before(limit) { // also when rows without a word in them keep coming
			s.cut(why)
		}
	}
	if s.reply.Cut == "turn-time" && s.chars < 8*room { // slow, not endless: it may need longer to get to the end
		c.TurnS = max(c.TurnS, min(1800, c.TurnS*2))
	}
	s.reply.Text, s.reply.Thinking = s.reply.Text+lone(s.half), s.reply.Thinking+lone(s.halfThought)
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
	finished time.Time // when the server said so
	seen     bool
	checked  int
	ended    bool

	half, halfThought string // the first half of an emoji whose other half is still to come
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

// end is the limit, or the end of the whole run if that comes first.
func (s *stream) end() (time.Time, string) {
	limit, why := s.limit()
	if over := time.Now().Add(seconds(s.c.Left())); over.Before(limit) {
		return over, "over"
	}
	return limit, why
}

// limit is when to stop if nothing more is said, and what that is called.
func (s *stream) limit() (time.Time, string) {
	if s.reply.Finish != "" { // it is whole, only the token counts can still come
		end := s.finished.Add(quick)
		if silence := s.last.Add(seconds(s.c.IdleS)); s.seen && silence.Before(end) {
			end = silence
		}
		return end, ""
	}
	if !s.seen {
		return s.started.Add(seconds(s.c.FirstTokenS)), "first-token"
	}
	silence := s.last.Add(seconds(s.c.IdleS))
	if turn := s.started.Add(seconds(s.reply.FirstTokenS + s.c.TurnS)); turn.Before(silence) {
		return turn, "turn-time"
	}
	return silence, "stall"
}

func down(format string, args ...any) error { return ServerDown{Reason: fmt.Sprintf(format, args...)} }

func (s *stream) take(got row) error {
	switch got.kind {
	case 'h':
		return failed(got.status, py.Head(strings.ToValidUTF8(s.c.hide(string(got.text)), "\uFFFD"), 2000))
	case 'e', '.':
		if s.reply.Finish != "" {
			s.ended = true // the reply is whole, however the connection ended
			return nil
		}
		if got.kind == 'e' {
			return ServerDown{string(got.text), got.away}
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
	value, err := py.LoadsHalves(string(got.text))
	if err != nil {
		return nil
	}
	return s.chunk(value)
}

func strange(what any) error {
	return down("not a chat reply: %s", py.Head(joined(py.Dumps(what, false)), 200))
}

func joined(text string) string {
	text, half := py.JoinHalves(text)
	return text + lone(half)
}

func lone(half string) string {
	if half == "" {
		return ""
	}
	return "\uFFFD"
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
		for _, name := range []string{"delta", "message"} {
			if _, good := choice.Get(name).(*py.Object); !good && py.Truthy(choice.Get(name)) {
				return strange(value)
			}
		}
	}
	if problem := chunk.Get("error"); py.Truthy(problem) {
		return failed(0, s.c.hide(joined(py.Dumps(problem, false))))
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
		if delta.Len() == 0 {
			delta, _ = choice.Get("message").(*py.Object)
		}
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
		text, s.half = py.JoinHalves(s.half + text)
		thinking, s.halfThought = py.JoinHalves(s.halfThought + thinking)
		s.text.WriteString(text)
		s.thinking.WriteString(thinking)
		s.chars += utf8.RuneCountInString(text)
		s.thought += utf8.RuneCountInString(thinking)
		if finish := choice.String("finish_reason"); finish != "" {
			if s.reply.Finish == "" {
				s.finished = time.Now()
			}
			s.reply.Finish = finish
		}
	}
	s.reply.Text, s.reply.Thinking = s.text.String(), s.thinking.String()
	if s.reply.Finish == "error" || s.reply.Finish == "abort" { // vLLM and SGLang: it could not finish. What came is kept, as of a lost connection
		return down("the server gave up the reply (finish_reason %s)", s.reply.Finish)
	}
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
	if s.c.Quiet && inside > 400 {
		s.c.deaf = true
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
		if repetition(text, max(fewest, s.c.Rows)) != "" {
			s.cut("repetition")
			return
		}
	}
	if inside > s.c.patience && (py.Strip(s.reply.Text) == "" || s.thought == 0) {
		s.cut("thinking")
		s.c.patience = max(s.c.patience, min(mostThought, s.c.patience*2)) // endless thinking stays cut; long thinking gets to its answer
	}
}

// over is the cut of the first stop that has used up its room.
func (s *stream) over() string {
	text := s.reply.Text
	for i, stop := range s.stops {
		if s.found[i] < 0 {
			from := max(0, s.searched-len(stop.Text))
			if at := strings.Index(text[from:], stop.Text); at >= 0 && (stop.Unless == "" || !strings.Contains(text[:from+at], stop.Unless)) {
				s.found[i] = utf8.RuneCountInString(text[:from+at])
			}
		}
	}
	s.searched = len(text)
	thinks := strings.HasPrefix(py.Lstrip(text), "<think>") // still open: what is closed is no longer in the text
	for i, stop := range s.stops {
		if stop.Text == "" && thinks { // the room is for the answer; thinking has its own limit, which grows (patience)
			continue
		}
		if s.found[i] >= 0 && s.chars-s.found[i] > stop.Room+utf8.RuneCountInString(stop.Text) && (stop.Not == nil || !stop.Not.MatchString(text)) {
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

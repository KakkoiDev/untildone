// Package llm asks an OpenAI-compatible server (llama-server, Ollama, LM Studio) for one streamed reply at a time, with
// every way it can hang or ramble bounded, and keeps replies that outlive the process that asked for them.
package llm

import (
	"regexp"

	"github.com/KakkoiDev/untildone/internal/py"
)

// Message is one entry of a conversation. Thinking is what the assistant thought before it: most are sent without.
type Message struct{ Role, Content, Thinking string }

// JSONValue keeps the order of the keys: kept replies are found by the hash of this text.
func (m Message) JSONValue() any {
	out := py.NewObject("role", m.Role, "content", m.Content)
	if m.Thinking != "" {
		out.Set("reasoning_content", m.Thinking)
	}
	return out
}

// Usage is what the server counted: "prompt_tokens", "completion_tokens". A server may leave out either.
type Usage map[string]int

// Tokens is nil when the server did not say, for the journal.
func (u Usage) Tokens(name string) any {
	if n, there := u[name]; there {
		return n
	}
	return nil
}

// Reply is what came back. Cut says why the harness stopped it: first-token, stall, turn-time, over, thinking, repetition, or
// the Cut of a Stop. "" when it ended by itself.
type Reply struct {
	Text, Thinking string
	Finish         string
	Cut            string
	Usage          Usage
	Seconds        float64
	FirstTokenS    float64
}

// Stop ends a reply, with this Cut, once it has gone on for Room characters after the first place where Text is.
// Text "": after the beginning of the answer, so Room is the most that the answer may have; thinking written into the answer
// (<think>) is not counted while it is open.
type Stop struct {
	Text, Cut string
	Room      int
	Unless    string         // it does not count when this stands before it
	Not       *regexp.Regexp // it does not count for a reply that has this anywhere; may be nil
}

// ServerDown: nothing usable came back. Connection refused or dropped, HTTP 5xx, model not loaded. Away: it never took the request,
// because nobody was there or the model was still loading.
type ServerDown struct {
	Reason string
	Away   bool
}

func (e ServerDown) Error() string { return e.Reason }

// ContextOverflow: the server refused the prompt because it does not fit. Window: how much would fit, 0 if it did not say.
type ContextOverflow struct {
	Reason string
	Window int
}

func (e ContextOverflow) Error() string { return e.Reason }

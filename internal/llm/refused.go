package llm

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"

	"github.com/KakkoiDev/untildone/internal/py"
)

// refused: the server is well, but does not take this form of the request: an unknown field, a schema, a role.
type refused struct{ reason string }

func (e refused) Error() string { return e.reason }

// Each server says it in its own words, some of them inside the stream or as a 500: llama-server, vLLM, Ollama, LM Studio,
// llama-cpp-python, TGI.
var (
	tooLong = regexp.MustCompile(`(?i)context (length|size|window)|context_length|maximum model length|(prompt|input)\w*\b.{0,60}(too (long|large)|exceed)|must (have less than|be <=) \d{3}`)
	form    = regexp.MustCompile(`(?i)grammar|schema|format(?:[^i]|i[^ov]|i?$)|template|jinja|\broles?\b`) // not "for more information"
	named   = regexp.MustCompile(`\bn_ctx"?:\s*(\d+)`)
	fits    = py.Compile(`(?:context|model) (?:length|size|window)(?! by)\D{0,20}(\d{3,})|must (?:have less than|be <=) (\d{3,})`, py.I)
)

func overflow(text string) ContextOverflow {
	window := 0
	if found := named.FindStringSubmatch(text); found != nil { // LM Studio names the size of the prompt before it: "context length (n_keep: 5173>= n_ctx: 4096)"
		window, _ = strconv.Atoi(found[1])
	} else if found := fits.Search(text); found != nil {
		window, _ = strconv.Atoi(found.Group(1) + found.Group(2))
	}
	return ContextOverflow{text, window}
}

// away: the server was not there, or still loads the model. What stands before a server says it with a page of its own, whose words
// are not about the request.
func away(status int) bool {
	return status == http.StatusBadGateway || status == http.StatusServiceUnavailable || status == http.StatusGatewayTimeout
}

// failed is the error for what a server sent, as an HTTP status or inside the stream (status 0).
func failed(status int, text string) error {
	other := slices.Contains([]int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusTooManyRequests}, status)
	if status == http.StatusRequestEntityTooLarge || !other && tooLong.MatchString(text) {
		return overflow(text)
	}
	said := py.Head(text, 300)
	if status != 0 {
		said = fmt.Sprintf("HTTP %d: %s", status, said)
	}
	if status == http.StatusBadRequest || status == http.StatusUnprocessableEntity || !other && !away(status) && form.MatchString(text) {
		return refused{said}
	}
	return ServerDown{said, away(status)}
}

// forms are tried in this order when the server refuses the request: which parts to leave out. A refusal comes at once, so it costs
// little to find out which part it was.
//
// The thoughts in the messages come first and alone. They went with the switches, and a server that only knows no thought in a message
// lost the limit of a thought, the seed and the count of its tokens with them, for the rest of the run.
var forms = [][]string{nil, {"thoughts"}, {"switches"}, {"schema"}, {"roles"}, {"switches", "schema", "roles"}}

// good to have
var switches = []string{"reasoning_budget_tokens", "reasoning_budget_message", "chat_template_kwargs", "reasoning_effort", "stream_options", "seed", "logit_bias"}

// simpler is the same request for a server that does not take all of it.
func simpler(body *py.Object, without map[string]bool) *py.Object {
	out := py.NewObject()
	for _, key := range body.Keys() {
		if without["switches"] && slices.Contains(switches, key) || without["schema"] && key == "response_format" {
			continue
		}
		value := body.Get(key)
		if messages, good := value.([]Message); good && without["roles"] {
			value = onlyUser(messages)
		}
		if messages, good := value.([]Message); good && (without["thoughts"] || without["switches"]) {
			value = noThoughts(messages)
		}
		out.Set(key, value)
	}
	return out
}

// thoughtful: is there a thought in the messages that a server could refuse?
func thoughtful(messages []Message) bool {
	return slices.ContainsFunc(messages, func(m Message) bool { return m.Thinking != "" })
}

// noThoughts: a server may refuse a field that it does not know.
func noThoughts(messages []Message) []Message {
	out := slices.Clone(messages)
	for i := range out {
		out[i].Thinking = ""
	}
	return out
}

// onlyUser: some chat templates know no system message, or want the user to speak last.
func onlyUser(messages []Message) []Message {
	out := slices.Clone(messages)
	if len(out) > 1 && out[0].Role == "system" {
		out[1].Content = out[0].Content + "\n\n" + out[1].Content
		out = out[1:]
	}
	if last := len(out) - 1; last > 0 && out[last].Role == "assistant" {
		out[last-1].Content += "\n\nYour reply begins like this. Go on right after it, without repeating it:\n" + out[last].Content
		out = out[:last]
	}
	return out
}

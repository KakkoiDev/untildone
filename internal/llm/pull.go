package llm

import (
	"net/http"

	"github.com/KakkoiDev/untildone/internal/py"
)

// A thought has no price in the model: it was trained on right answers and never charged for length. Pull gives the end of the thought
// a small price at every token, so that a thought which has its answer ends, and the limit is only for those that have none. A 40B model's
// thoughts had a median of 894 tokens at a limit of 1,000, and 297 with a pull of 8 at temperature 0.4, with as many useful actions.
//
// The server adds it before the temperature, so the same number pulls harder in a cold request.

// endOfThought is the number of the token "</think>" at a llama.cpp server, asked once. Other servers have no such question: no pull.
func (c *Client) endOfThought() int {
	if c.Pull <= 0 || c.endThought != 0 {
		return max(c.endThought, 0)
	}
	c.endThought = -1
	status, body, err := c.ask("POST", "/tokenize", py.Dumps(py.NewObject("content", "</think>", "parse_special", true), true), quick)
	if tokens, isList := object(body).Get("tokens").([]any); err == nil && status == http.StatusOK && isList && len(tokens) == 1 {
		if id := whole(tokens[0]); id > 0 {
			c.endThought = id
		}
	}
	return max(c.endThought, 0)
}

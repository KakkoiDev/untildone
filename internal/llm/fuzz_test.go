package llm

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// FuzzStream: whatever a server sends, line by line, the reply is followed or the server is called down, and the text stays a text.
func FuzzStream(f *testing.F) {
	for _, lines := range []string{
		`{"choices":[{"delta":{"content":"a"}}]}` + "\n" + `{"choices":[{"delta":{},"finish_reason":"stop"}]}` + "\n[DONE]",
		`{"choices":[{"delta":{"content":"<think>x"}}]}` + "\n" + `{"choices":[{"delta":{"content":"</think><think>"}}]}` + "\n" + `{"choices":[{"message":{"content":"y\ud83d","reasoning":"z"}}]}`,
		`{"error":{"message":"x"}}`, `{"choices":5}`, `{"choices":[{"delta":[1]}]}`, `{"usage":{"completion_tokens":1e400},"choices":null}`, "[]\n\"\"\nnull",
		`{"choices":[{"delta":{"content":"\udc00"}}]}` + "\n" + `{"choices":[{"delta":{"content":"aaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}]}`,
	} {
		f.Add(lines, "", false)
		f.Add(lines, "```python\n", true)
	}
	f.Fuzz(func(t *testing.T, lines, soFar string, quiet bool) {
		c := &Client{Quiet: quiet, IdleS: 1, TurnS: 1, FirstTokenS: 1, Left: func() float64 { return 100 }}
		c.patience, c.Rows = 50, fewest
		s := newStream(c, []Stop{{Text: "```", Room: 10, Cut: "a"}, {Text: "", Room: 100, Cut: "b"}}, soFar, func(string, bool) {})
		for _, line := range strings.Split(lines, "\n") {
			if err := s.take(row{kind: 'd', text: []byte(line)}); err != nil || s.ended {
				break
			}
		}
		if utf8.ValidString(soFar) && (!utf8.ValidString(s.reply.Text) || !utf8.ValidString(s.reply.Thinking)) {
			t.Errorf("no text any more: %q %q", s.reply.Text, s.reply.Thinking)
		}
	})
}

package llm

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/KakkoiDev/untildone/internal/py"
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

// FuzzPieces: a reply is the same text in whatever pieces it comes, and a thought before the answer is no part of it.
func FuzzPieces(f *testing.F) {
	for _, text := range []string{"ab", "<think>x</think>y", " <think>\n</think>\n<think>z</think>{}", "a</think>b", "\U0001f600 é\n```\n", "<think>never"} {
		f.Add(text, uint8(1), uint8(2))
		f.Add(text, uint8(9), uint8(3))
	}
	f.Fuzz(func(t *testing.T, text string, first, size uint8) {
		if len(text) > 300 || !utf8.ValidString(text) {
			return
		}
		read := func(pieces []string) Reply {
			c := &Client{Left: func() float64 { return 100 }, IdleS: 1, TurnS: 1, FirstTokenS: 1}
			c.patience = 1000
			s := newStream(c, nil, "", func(string, bool) {})
			for _, piece := range pieces {
				if err := s.take(row{kind: 'd', text: []byte(`{"choices":[{"delta":{"content":` + piece + `}}]}`)}); err != nil {
					t.Fatal(err)
				}
			}
			return s.reply
		}
		quoted := py.Dumps(text, true) // cut also between the halves of an emoji
		var units []string
		for at := 1; at < len(quoted)-1; {
			n := 1
			if quoted[at] == '\\' {
				if n = 2; quoted[at+1] == 'u' {
					n = 6
				}
			}
			units, at = append(units, quoted[at:at+n]), at+n
		}
		var pieces []string
		for at, n := 0, int(first%16)+1; at < len(units); at, n = at+n, int(size%16)+1 {
			pieces = append(pieces, `"`+strings.Join(units[at:min(len(units), at+n)], "")+`"`)
		}
		whole, parts := read([]string{quoted}), read(pieces)
		if whole.Text != parts.Text && strings.Count(text, "</think>") < 2 {
			t.Errorf("%q in pieces %q is %q, at once %q", text, pieces, parts.Text, whole.Text)
		}
	})
}

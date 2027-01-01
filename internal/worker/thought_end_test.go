package worker

import (
	"testing"

	"github.com/KakkoiDev/untildone/internal/llm"
)

func TestAfterThought(t *testing.T) {
	for reply, want := range map[string]string{
		"I could run it.\n</think>\n\nok":              "ok",
		"</think>\r\n\r\nok":                           "ok",
		"<think>\na\n</think>\n\nok":                   "<think>\na\n</think>\n\nok", // Parse and Body know this one
		`{"tool":"run","command":"grep '</think>' a"}`: `{"tool":"run","command":"grep '</think>' a"}`,
		"Q\n</think>\n\nA\n```":                        "Q\n</think>\n\nA\n```", // in the block that was opened for the file
		"```text\nQ\n</think>\n\nA\n```\nDone.":        "```text\nQ\n</think>\n\nA\n```\nDone.",
		"Like ```\n</think>\n\n```text\nok\n```":       "```text\nok\n```",
		"a = 1\n</think>\nb = 2\n":                     "a = 1\n</think>\nb = 2\n",
	} {
		if got := afterThought(llm.Reply{Text: reply}); got != want {
			t.Errorf("%q: got %q, want %q", reply, got, want)
		}
	}
}

func TestAfterThoughtOfAReplyThatWasCut(t *testing.T) {
	if got := afterThought(llm.Reply{Text: "I write it.\n</think>\n\nHere:\n```\na = 1\n", Cut: "length"}); got != "Here:\n```\na = 1\n" {
		t.Errorf("%q", got)
	}
}

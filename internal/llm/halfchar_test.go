package llm

import (
	"io"
	"net"
	"testing"
)

// A server that cuts a character in two sends two rows that are no UTF-8. Both were left out with all their text, and the reply, which
// said that it was whole, was taken as whole: a file with a hole in it where an é or a 字 stood.
func TestARowWithHalfACharacterKeepsItsText(t *testing.T) {
	row := func(text string) string {
		return "data: {\"choices\":[{\"delta\":{\"content\":\"" + text + "\"}}]}\n\n"
	}
	for sent, want := range map[string]string{
		word("a ") + row("caf\xc3") + row("\xa9 au lait") + word(" b"): "a caf\uFFFD\uFFFD au lait b",
		row("\xff") + word("hello"):                                    "\uFFFDhello", // was a case of TestWhatFails, which wanted "hello"
	} {
		client, _ := raw(t, func(conn net.Conn, gone <-chan struct{}) {
			io.WriteString(conn, headers+sent+`data: {"choices":[{"delta":{},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
		})
		reply, err := client.Chat([]Message{{Role: "user", Content: "x"}}, nil, 100, 0, 1, nil, "", nil)
		if err != nil || reply.Text != want || reply.Finish != "stop" {
			t.Errorf("%q, want %q: %v", reply.Text, want, err)
		}
	}
}

package llm

import (
	"errors"
	"fmt"
	"net"
	"testing"
	"time"
)

// vLLM and SGLang end a reply that they had to give up with "abort" or "error". What had come of a file was taken for the whole file.
func TestAReplyThatTheServerGaveUpIsNotWhole(t *testing.T) {
	for _, why := range []string{"error", "abort"} {
		client, _ := raw(t, func(conn net.Conn, _ <-chan struct{}) {
			time.Sleep(20 * time.Millisecond)
			fmt.Fprintf(conn, "%s%sdata: {\"choices\":[{\"delta\":{\"content\":\"lo\"},\"finish_reason\":%q}]}\n\ndata: [DONE]\n\n", headers, word("hel"), why)
		})
		last, broken := "", false
		reply, err := client.Chat([]Message{{Role: "user", Content: "x"}}, nil, 100, 0, 1, nil, "", func(text string, now bool) { last, broken = text, now })
		if !errors.As(err, new(ServerDown)) || last != "hello" || !broken {
			t.Errorf("%s: %q taken for whole, %v; kept %q", why, reply.Text, err, last)
		}
	}
}

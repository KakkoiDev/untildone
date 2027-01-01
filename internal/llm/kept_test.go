package llm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAReplyWithTheKeyIsNotKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "replies.json")
	kept := NewKept(path)
	kept.Secret = func(text string) bool { return strings.Contains(text, "sk-SECRET123456") }
	read := func() string { data, _ := os.ReadFile(path); return string(data) }
	kept.Grow("a", "echo sk-SEC", true)
	if !strings.Contains(read(), "sk-SEC") {
		t.Fatal("nothing was kept:", read())
	}
	kept.Grow("a", "echo sk-SECRET123456 and more", true)
	if strings.Contains(read(), "sk-SEC") {
		t.Error("half a reply:", read())
	}
	kept.Complete("b", Reply{Text: "echo sk-SECRET123456"})
	kept.Complete("c", Reply{Text: "echo fine"})
	if strings.Contains(read(), "sk-SEC") || !strings.Contains(read(), "echo fine") {
		t.Error("a whole one:", read())
	}
}

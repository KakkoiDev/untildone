package llm

import "testing"

func TestAQuestionWithoutAThoughtGetsNoRoomForOne(t *testing.T) {
	c := New("http://example.invalid/v1", "m", "", ThinkOn)
	room := func() int { return whole(c.body(nil, nil, 80, 0, 1).Get("max_tokens")) }
	if room() < 4000 {
		t.Error("a thought needs room", room())
	}
	c.Quiet = true
	if room() != 80 {
		t.Error("80 tokens were asked for", room())
	}
	s := newStream(c, nil, "", func(string, bool) {})
	s.thought = 40 // the words with which the server ends a thought
	if s.judge(); room() != 80 {
		t.Error("that is no thought", room())
	}
	s.thought = 401
	if s.judge(); room() < 4000 {
		t.Error("a model that thinks all the same never gets to its answer", room())
	}
}

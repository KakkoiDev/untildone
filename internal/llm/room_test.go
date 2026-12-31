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

// The size of the prompt was taken for the window: the next prompt fitted, but left no room for the reply.
func TestTheWindowIsTheOneThatIsNamed(t *testing.T) {
	for text, want := range map[string]int{
		"The number of tokens to keep from the initial prompt is greater than the context length (n_keep: 5173>= n_ctx: 4096). Try to load the model with a larger context length": 4096,
		`{"message": "request (9012 tokens) exceeds the available context size", "n_prompt_tokens": 9012, "n_ctx": 8192}`:                                                          8192,
		"This model's maximum context length is 4096 tokens. However, you requested 5000 tokens":                                                                                   4096,
	} {
		if got, is := failed(400, text).(ContextOverflow); !is || got.Window != want {
			t.Errorf("%s: %d", text, got.Window)
		}
	}
}

package worker

import (
	"fmt"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/actions"
)

// A 4B model once began a command, closed nothing, and talked on inside it: "Wait, the task says ... But wait ... Or maybe ..."
// It was 6700 characters and five minutes long when the time of the turn ended it, and then it was continued.

// touches is a scene whose check wants the file ok, and no file bad.
func touches(script func(int, *asked) answer) scene {
	return oneStep("Do what is needed", "test -f ok && ! test -f bad", 1, 3, script)
}

// talk never says the same thing twice: what repeats itself is ended as a repetition, long before.
func talk(n int) string {
	var out strings.Builder
	words := strings.Fields("the check runs by itself after a change so perhaps script output file test command needs another look before anything else happens here")
	for i := 0; i < n; i++ {
		fmt.Fprintf(&out, "But wait, %s %s %d %s. ", words[i%len(words)], words[(i*7+3)%len(words)], i*i, words[(i*5+1)%len(words)])
	}
	return out.String()
}

// TestAnActionThatGoesOnAndOnIsEnded: a server that does not hold the model to the format lets it write for as long as it likes.
func TestAnActionThatGoesOnAndOnIsEnded(t *testing.T) {
	got := play(t, touches(func(n int, q *asked) answer {
		if n == 0 {
			return answer{text: `{"thought":"I should","tool":"run","command":"touch bad\"} to create the file. Wait, ` + talk(200)}
		}
		return answer{text: `{"thought":"","tool":"run","command":"touch ok"}`}
	}), 1)
	journal := strings.Join(got.journal, "\n")
	if got.status != "done" || !strings.Contains(journal, `"cut": "long"`) || !strings.Contains(journal, "the action was longer than an action can be") {
		t.Errorf("%s\n%s", got.status, journal)
	}
	if len(got.requests) < 2 || !strings.Contains(read(got.requests[1]).last, "Take one small action now") {
		t.Errorf("the model was not told:\n%s", strings.Join(got.requests, "\n"))
	}
	if strings.Contains(strings.Join(got.requests[1:], "\n"), "But wait, ") { // a small model copies what it sees itself say
		t.Error("the talk is shown to the model again")
	}
}

// TestACommandThatFillsItsRoomIsNotRun: the format ended it, so its end is missing. It may be half a command, or talk.
func TestACommandThatFillsItsRoomIsNotRun(t *testing.T) {
	full := ("touch bad; echo " + talk(60))[:actions.MaxCommand]
	got := play(t, touches(func(n int, q *asked) answer {
		if n == 0 {
			return answer{text: `{"thought":"","tool":"run","command":"` + full + `"}`}
		}
		return answer{text: `{"thought":"","tool":"run","command":"touch ok"}`}
	}), 1)
	if journal := strings.Join(got.journal, "\n"); got.status != "done" || strings.Contains(journal, `"call": "run touch bad`) || !strings.Contains(journal, `"cut": "long"`) {
		t.Errorf("%s\n%s", got.status, journal)
	}
	if schema := read(got.requests[0]).schema; !strings.Contains(schema, `"command": {"type": "string", "maxLength": 1000}`) {
		t.Errorf("the format does not say how long a command may be:\n%s", schema)
	}
}

// TestWithoutTheRuleAnActionHasNoLargestSize, as before the rule, so that it can be measured.
func TestWithoutTheRuleAnActionHasNoLargestSize(t *testing.T) {
	t.Setenv("UNTILDONE_WITHOUT", "short-action")
	full := ("touch bad; echo " + talk(60))[:actions.MaxCommand+16]
	got := play(t, touches(func(n int, q *asked) answer {
		if n == 0 {
			return answer{text: `{"thought":"","tool":"run","command":"` + full + `"}`}
		}
		return answer{text: `{"thought":"","tool":"run","command":"touch ok"}`}
	}), 1)
	if journal := strings.Join(got.journal, "\n"); !strings.Contains(journal, `"call": "run touch bad`) || strings.Contains(read(got.requests[0]).schema, `"maxLength": 1000`) {
		t.Errorf("%s\n%s", journal, read(got.requests[0]).schema)
	}
}

// TestThinkingWrittenIntoTheAnswerIsNotTheAction: a server that does not separate the two sends the thinking as text. That
// has a limit of its own, which grows; it is not the action that is long.
func TestThinkingWrittenIntoTheAnswerIsNotTheAction(t *testing.T) {
	thinking := talk(60)
	got := play(t, oneStep("Do what is needed", "test -f ok", 1, 8, func(n int, q *asked) answer {
		return answer{text: "<think>" + thinking + "</think>" + `{"thought":"","tool":"run","command":"touch ok"}`}
	}), 1)
	if journal := strings.Join(got.journal, "\n"); got.status != "done" || strings.Contains(journal, `"cut": "long"`) || len(thinking) <= longestAction+actions.MaxCommand {
		t.Errorf("%s, %d characters of thinking\n%s", got.status, len(thinking), journal)
	}
}

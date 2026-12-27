package worker

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/task"
)

// oneStep is a scene with this step alone, in which nothing but the turns asks for a file.
func oneStep(text, check string, attempts, turns int, script func(int, *asked) answer) scene {
	s := scene{goal: "x", cfg: settings(), window: 8192, files: map[string]string{}, steps: []task.Item{{Text: text, Check: check}}, script: script}
	s.cfg.MaxAttempts, s.cfg.AttemptTurns, s.cfg.Versions = attempts, turns, 0
	return s
}

// questions says of each request what it asks for: an action, the content of a file, or something else.
func questions(got played) (out []string) {
	for _, request := range got.requests {
		switch q := read(request); {
		case strings.HasPrefix(q.system, "You write one file"):
			out = append(out, "file")
		case strings.HasPrefix(q.system, "You are a worker") && q.schema != "":
			out = append(out, "action")
		default:
			out = append(out, "other")
		}
	}
	return out
}

// chosen are the journal's lines about actions that the harness chose.
func chosen(got played) []string {
	return keepIf(got.journal, func(line string) bool { return strings.Contains(line, `"event": "straight_to_file"`) })
}

func hello() scene {
	return oneStep("Write hello.py that prints hello", "python3 hello.py | grep -qx hello", 2, 8,
		turnsAndTexts(func(int) string { return "hello.py" }, func(int) string { return "print('hello')" }))
}

// TestAStepThatMakesOneFileBeginsWithTheContentOfThatFile: which action comes first has one right answer, so the model is not asked.
func TestAStepThatMakesOneFileBeginsWithTheContentOfThatFile(t *testing.T) {
	got := play(t, hello(), 1)
	if asked := questions(got); !slices.Equal(asked, []string{"file"}) || got.status != "done" {
		t.Errorf("%s, asked for %q", got.status, asked)
	}
	if !strings.Contains(read(got.requests[0]).last, "content of hello.py") {
		t.Errorf("the first request is not about hello.py:\n%s", got.requests[0])
	}
	if want := []string{`{"event": "straight_to_file", "step": 1, "attempt": 1, "turn": 1, "path": "hello.py"}`}; !slices.Equal(chosen(got), want) {
		t.Errorf("the journal does not say that the harness chose the action: %q", chosen(got))
	}
	if journal := strings.Join(got.journal, "\n"); !strings.Contains(journal, `"tool": "write_file", "call": "write_file hello.py", "ok": true, "changed": true, "check": true`) ||
		!strings.Contains(journal, `"how": "check", "attempts": 1, "turns": 1`) {
		t.Errorf("it is not a turn like the others:\n%s", journal)
	}
	if len(got.history) != 1 || strings.Contains(got.history[0], `\"tool\"`) {
		t.Errorf("the transcript has a reply that the model never gave:\n%s", strings.Join(got.history, "\n"))
	}
}

// TestWithoutTheRuleTheModelIsAskedForAnActionFirst, as before the rule, so that it can be measured.
func TestWithoutTheRuleTheModelIsAskedForAnActionFirst(t *testing.T) {
	t.Setenv("UNTILDONE_WITHOUT", "straight-to-file")
	got := play(t, hello(), 1)
	if asked := questions(got); !slices.Equal(asked, []string{"action", "file"}) || got.status != "done" || len(chosen(got)) > 0 {
		t.Errorf("%s, asked for %q, chosen %q", got.status, asked, chosen(got))
	}
}

// TestTheModelIsAskedWhenTheStepDoesNotMakeExactlyOneFile: then there is something to choose.
func TestTheModelIsAskedWhenTheStepDoesNotMakeExactlyOneFile(t *testing.T) {
	files := map[string]string{"tool.sh": "echo hi\n", "story.txt": "once upon a time\n", "a.txt": "a\n"}
	for text, check := range map[string]string{
		"Write one.txt and two.txt":                     "test -s one.txt && test -s two.txt",
		"Make tool.sh executable":                       "test -x tool.sh", // it names one file, but does not make it
		"Count the words in story.txt":                  "false",
		"Delete a.txt":                                  "test ! -e a.txt",
		"Copy a.txt to b.txt":                           "test -s b.txt",
		"Copy a.txt to b.txt and add the line: buy tea": "grep -q 'buy tea' b.txt", // the old text has to arrive first
		"Think about it":                                "false",
	} {
		s := oneStep(text, check, 1, 1, func(int, *asked) answer { return answer{text: `{"thought":"","tool":"run","command":"true"}`} })
		s.files = files
		got := play(t, s, 1)
		if asked := questions(got); len(asked) == 0 || asked[0] != "action" || len(chosen(got)) > 0 {
			t.Errorf("%s: asked for %q, chosen %q", text, asked, chosen(got))
		}
	}
}

// TestOnlyTheFirstTurnOfAnAttemptGoesStraightToTheFile: after it there is a result, and the model decides what follows from it.
func TestOnlyTheFirstTurnOfAnAttemptGoesStraightToTheFile(t *testing.T) {
	for name, first := range map[string]string{"a wrong file": "wrong", "no content": ""} {
		s := oneStep("Write out.txt", "grep -q ok out.txt", 1, 3, turnsAndTexts(func(int) string { return "out.txt" },
			func(n int) string { return []string{"", first, "still wrong", "ok"}[n] }))
		got := play(t, s, 1)
		if asked := questions(got); !slices.Equal(asked, []string{"file", "action", "file", "action", "file"}) || len(chosen(got)) != 1 {
			t.Errorf("%s: asked for %q, chosen %q\n%s", name, asked, chosen(got), strings.Join(got.journal, "\n"))
		}
	}
}

// TestOnlyTheAttemptsThatWriteTheNamedFilesGoStraightToTheFile: the third may only run commands, and the fourth may do anything. The
// second begins with what is wrong with the first file, and the request for the content holds it.
func TestOnlyTheAttemptsThatWriteTheNamedFilesGoStraightToTheFile(t *testing.T) {
	s := oneStep("Write out.txt", "grep -q ok out.txt", 4, 1, turnsAndTexts(func(int) string { return "echo hi" }, func(n int) string { return strings.Repeat("wrong ", n) }))
	got := play(t, s, 1)
	want := []string{`{"event": "straight_to_file", "step": 1, "attempt": 1, "turn": 1, "path": "out.txt"}`, `{"event": "straight_to_file", "step": 1, "attempt": 2, "turn": 1, "path": "out.txt"}`}
	if !slices.Equal(chosen(got), want) {
		t.Errorf("chosen %q\n%s", chosen(got), strings.Join(got.journal, "\n"))
	}
	if asked := questions(got); !slices.Equal(asked, []string{"file", "file", "action", "action"}) {
		t.Errorf("asked for %q", asked)
	} else if !strings.Contains(read(got.requests[1]).last, "THE CHANGE TO MAKE: The file out.txt does not contain the text ok.") {
		t.Errorf("the second file is asked for without what is wrong with the first:\n%s", got.requests[1])
	}
}

// TestAFileThatNeverCameIsNoTurn: the time was over before the first word of it, so the next run begins as if it had not been asked for.
func TestAFileThatNeverCameIsNoTurn(t *testing.T) {
	s := hello()
	s.cfg.Deadline = task.Now() + 3
	s.script = func(int, *asked) answer { time.Sleep(3600 * time.Millisecond); return answer{text: "too late"} }
	got := play(t, s, 1)
	if asked := questions(got); !slices.Equal(asked, []string{"file"}) || got.status != "incomplete" || strings.Contains(got.state, `"turns"`) || strings.Contains(got.state, `"attempts"`) {
		t.Errorf("%s, asked for %q\n%s", got.status, asked, got.state)
	}
}

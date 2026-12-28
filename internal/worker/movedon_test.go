package worker

import (
	"strings"
	"testing"
)

// TestATurnThatGotTheLanguageFartherIsNotTakenFromTheAttempt: four lines to repair and three turns. Each repair moves the place
// where the language stops down the file, so the attempt goes on; a repair that leaves it where it was does not.
func TestATurnThatGotTheLanguageFartherIsNotTakenFromTheAttempt(t *testing.T) {
	fakeBloodScript(t, "#!/bin/sh\n"+
		"if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"+
		"if [ \"$1\" = run ]; then\n"+
		"  [ -f \"$2\" ] || exit 2\n"+
		"  at=$(grep -n 'bad' \"$2\" | head -1 | cut -d: -f1)\n"+
		"  if [ -n \"$at\" ]; then echo \"[check] rejected type_mismatch: expected \\`u64\\` ($2) at $2:$at:1\" >&2; exit 1; fi\n"+
		"  echo hi\n"+
		"fi\n")
	mends := func(with string) func(int, *asked) answer {
		return func(n int, q *asked) answer {
			if strings.Contains(strings.Join(texts(q), "\n"), "Write line ") {
				return answer{text: "```\n" + with + "\n```"}
			}
			return answer{text: "```\n# bad 1\n# bad 2\n# bad 3\n# bad 4\n```"}
		}
	}
	scene := func(with string) scene {
		return oneStep("Write tool.blood that prints hi", "blood run tool.blood | grep -q hi", 1, 3, mends(with))
	}
	got := play(t, scene("# good"), 1)
	journal := strings.Join(got.journal, "\n")
	if got.status != "done" || strings.Count(journal, `"event": "spared"`) != 3 || !strings.Contains(got.files, "# good\n# good\n# good\n# good\n") {
		t.Fatalf("%s\n%s\n%s", got.status, got.files, journal)
	}
	if !strings.Contains(journal, `"event": "spared", "step": 1, "attempt": 1, "turn": 2, "from": 1, "to": 2`) || !strings.Contains(journal, `"from": 3, "to": 4`) {
		t.Errorf("the journal does not say from where to where:\n%s", journal)
	}
	// a repair after which the language stops at the same line is a turn like any other
	if got = play(t, scene("# bad again"), 1); got.status == "done" || strings.Contains(strings.Join(got.journal, "\n"), `"spared"`) ||
		!strings.Contains(strings.Join(got.journal, "\n"), "3 turns were not enough") {
		t.Errorf("going in a circle: %s\n%s", got.status, strings.Join(got.journal, "\n"))
	}
	t.Setenv("UNTILDONE_WITHOUT", "moved-on")
	if got = play(t, scene("# good"), 1); got.status == "done" || !strings.Contains(strings.Join(got.journal, "\n"), "3 turns were not enough") {
		t.Errorf("without the rule: %s\n%s", got.status, strings.Join(got.journal, "\n"))
	}
}

// TestAnAttemptStillEnds: at most twice its turns are given back.
func TestAnAttemptStillEnds(t *testing.T) {
	fakeBloodScript(t, "#!/bin/sh\n"+
		"if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"+
		"if [ \"$1\" = run ]; then\n"+
		"  [ -f \"$2\" ] || exit 2\n"+
		"  at=$(grep -n 'bad' \"$2\" | head -1 | cut -d: -f1)\n"+
		"  if [ -n \"$at\" ]; then echo \"[check] rejected type_mismatch: expected \\`u64\\` ($2) at $2:$at:1\" >&2; exit 1; fi\n"+
		"  echo hi\n"+
		"fi\n")
	long := strings.Repeat("# bad\n", 30)
	got := play(t, oneStep("Write tool.blood that prints hi", "blood run tool.blood | grep -q hi", 1, 2, func(n int, q *asked) answer {
		if strings.Contains(strings.Join(texts(q), "\n"), "Write line ") {
			return answer{text: "```\n# good\n```"}
		}
		return answer{text: "```\n" + long + "```"}
	}), 1)
	journal := strings.Join(got.journal, "\n")
	if got.status == "done" || strings.Count(journal, `"event": "spared"`) != 4 || !strings.Contains(journal, "2 turns were not enough") {
		t.Errorf("%s, spared %d\n%s", got.status, strings.Count(journal, `"event": "spared"`), journal)
	}
}

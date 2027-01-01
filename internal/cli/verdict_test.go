package cli

import (
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func TestTheVerdictSaysThatTheDiskWasFull(t *testing.T) {
	state := &task.State{Status: "incomplete", Trouble: "the disk is full: .untildone cannot be written", Steps: []*task.Step{{ID: 1}}}
	if word, why := verdict(state); word != "FAILED" || !strings.HasSuffix(why, "and the disk was full") {
		t.Errorf("%s: %s", word, why)
	}
}

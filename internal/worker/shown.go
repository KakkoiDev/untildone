package worker

import (
	_ "embed"
	"encoding/json"
	"os"
	"strconv"

	"github.com/KakkoiDev/untildone/internal/llm"
)

// shown.json is a short piece of other work, done as a sure programmer does it: a program is written, one is repaired whose fault the
// check names, and one whose fault cannot be seen by reading, so that one command shows it. The programs and outputs in it are real.
//
// A model that thinks was told to think briefly, to be sure of itself, to use three sentences: it thought until the limit all the same.
// Shown three short thoughts as its own, it thought 80 words where it had thought 1,500, and its programs worked as often.
//
//go:embed shown.json
var shownText []byte

var shownTurns = func() (out []llm.Message) {
	if err := json.Unmarshal(shownText, &out); err != nil {
		panic(err)
	}
	return out
}()

// roomToShow is the least window in which the turns leave enough for the work.
const roomToShow = 16384

// showHow puts those turns before the work, for a model that thinks.
func (w *Worker) showHow(c *conversation) {
	if w.cfg.Think != 0 && w.cfg.Ctx >= roomToShow && !w.onlyBlood() && !ruleOff("shown-thoughts") {
		c.shown = shownTurns
	}
}

// thinksWhenStuck (the rule thinks-when-stuck): the next action is chosen without thinking while the work gets on, and with a thought
// when the turn before brought nothing new. The action has a thought of its own, one line, and that is the decision.
//
// In six runs of one project a 40B model thought 35,664 tokens before choosing actions, which are one line each, and 393 before the
// 19,106 tokens of its files. The quickest run of that project was the one in which it was asked least: three thoughts, 2.1 minutes.
// To let it think while it writes the file instead was worse: 13 of 15 thoughts went to the limit, 5.2 minutes.
func (a *attempt) thinksWhenStuck() bool { return a.cfg.Think != 0 && !ruleOff("thinks-when-stuck") }

// The rule thinks-after-a-miss: the first try of an attempt is free, and after a change that left the check failing the model thinks again,
// also when the failure is a new one. Without a thought it wrote the files of a hard step five times in a row, each with another
// failure, which counted as getting on (3 of 3 runs lost that attempt); with a thought at every choice the same step took 4 to 6 turns.

// pull (the rule thought-pull): how hard the end of a thought is pulled while the model thinks. See llm.Client.Pull.
func (w *Worker) pull() float64 {
	if ruleOff("thought-pull") || w.cfg.Think == 0 {
		return 0
	}
	if n, err := strconv.ParseFloat(os.Getenv("UNTILDONE_PULL"), 64); err == nil { // for the measurement of 3 January 2027; goes when the number is chosen
		return n
	}
	return 8
}

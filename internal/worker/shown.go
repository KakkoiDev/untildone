package worker

import (
	_ "embed"
	"encoding/json"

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

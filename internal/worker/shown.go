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

// written.json is the same for the content of a file: a file is written that another one will use, then the one that uses it, then
// one is repaired. Each has a thought of a few sentences before its code block.
//
// A model that thinks spent its thoughts where nothing is written: 35,664 tokens of thought before choosing an action, which is one
// line, and 393 before the 19,106 tokens of the files, in six runs of one project. What it had designed in such a thought was thrown
// away, and the file was written by a request that knew none of it: the second file of a program repeated the first.
//
//go:embed written.json
var writtenText []byte

var writtenTurns = func() (out []llm.Message) {
	if err := json.Unmarshal(writtenText, &out); err != nil {
		panic(err)
	}
	return out
}()

// thinksToWrite (the rule thinks-to-write): the thought is for the file. The action is chosen with a short one.
func (w *Worker) thinksToWrite() bool {
	return w.cfg.Think != 0 && w.cfg.Ctx >= roomToShow && !w.onlyBlood() && !ruleOff("thinks-to-write")
}

// askToWrite is the request for the content of one file.
func (w *Worker) askToWrite(prompt, start string) []llm.Message {
	if !w.thinksToWrite() {
		return dialog(writer, prompt, start)
	}
	out := append([]llm.Message{{Role: "system", Content: writer}}, writtenTurns...)
	return append(out, llm.Message{Role: "user", Content: prompt})
}

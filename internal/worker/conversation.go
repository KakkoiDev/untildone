package worker

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/llm"
	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// briefing writes the first message from the state as it is now, plus the actions of this attempt that are no longer shown.
type briefing func(ledger []string, budget int) string

// conversation holds messages that only grow (the server's prompt cache stays valid), then are rebuilt from facts in one step.
//
// Rebuilding calls no model, so it costs milliseconds, cannot invent anything and cannot fail. The window is fixed, so the
// server's memory use is too.
type conversation struct {
	system     string
	shown      []llm.Message // turns of other work, which show how to think: see shown.go
	brief      briefing
	ctx, reply int
	ratio      float64    // characters per token; corrected by what the server reports
	ledger     []string   // one line per action of this attempt
	turns      [][]string // each: assistant, user, (assistant, user)
	head       string     // the brief as it was sent, while built is true
	built      bool
}

func newConversation(system string, brief briefing, ctx, reply int) *conversation {
	return &conversation{system: system, brief: brief, ctx: ctx, reply: reply, ratio: 3}
}

// conversation begins one, with what the refusals of the server have taught about the text.
func (w *Worker) conversation(system string, brief briefing) *conversation {
	c := newConversation(system, brief, w.cfg.Ctx, w.cfg.ReplyTokens)
	c.ratio = max(1.2, w.perToken(c.ratio))
	return c
}

func (c *conversation) messages() []llm.Message {
	if !c.built {
		c.head, c.built = c.fitting(c.ledger[:len(c.ledger)-len(c.turns)]), true
	}
	out := append([]llm.Message{{Role: "system", Content: c.system}}, c.shown...)
	out = append(out, llm.Message{Role: "user", Content: c.head})
	for _, turn := range c.turns {
		out = append(out, alternate(turn)...)
	}
	return out
}

// fitting is the brief, shorter when it does not fit beside the system message and the turns that stay (the rule brief-fits): its parts may
// take all of the room together. What it says in full always (the check, the words of the person) can be too much by itself: then
// nothing is won by cutting the rest, and the server says how much it takes.
func (c *conversation) fitting(ledger []string) string {
	budget := c.budget()
	full, room := c.brief(ledger, budget), budget-py.Len(c.system)-32-sizeOf(c.shown)
	for _, turn := range c.turns {
		for _, text := range turn {
			room -= py.Len(text) + 16
		}
	}
	if ruleOff("brief-fits") {
		return full
	}
	head := full
	for whole, least := budget, budget/4; py.Len(head) > room; {
		if whole <= least {
			return full
		}
		whole = max(least, whole-max(py.Len(head)-room, budget/20))
		head = c.brief(ledger, whole)
	}
	return head
}

// alternate gives texts to the assistant and the user by turns.
func alternate(texts []string) []llm.Message {
	out := make([]llm.Message, len(texts))
	for n, text := range texts {
		out[n] = llm.Message{Role: [2]string{"assistant", "user"}[n%2], Content: text}
	}
	return out
}

// budget is how many characters the prompt may use.
func (c *conversation) budget() int { return int(float64(c.ctx-c.reply-256) * c.ratio) }

func (c *conversation) size() int {
	return sizeOf(c.messages())
}

func sizeOf(messages []llm.Message) int {
	total := 0
	for _, m := range messages {
		total += py.Len(m.Content) + py.Len(m.Thinking) + 16
	}
	return total
}

func (c *conversation) add(turn []string, line string) {
	c.turns = append(c.turns, turn)
	c.ledger = append(c.ledger, line)
}

func (c *conversation) learn(promptTokens int) {
	if promptTokens > 200 {
		// float64(): no fused multiply-add, which some machines round differently
		c.ratio = min(4.5, max(1.2, float64(0.5*c.ratio)+float64(0.5*float64(c.size()))/float64(promptTokens)))
	}
}

// overflowed: the server refused the prompt, so the window is another one, or the estimate was too kind for this text.
func (c *conversation) overflowed(ctx, reply int) *packed {
	c.ctx, c.reply, c.ratio = ctx, reply, max(1.2, c.ratio*0.7)
	if ctx < roomToShow { // the window turned out too small for them: the work comes first
		c.shown = nil
	}
	return c.compact(true)
}

type packed struct {
	before, after, keptTurns int
	ms                       float64
}

func (p *packed) pairs() []any {
	return []any{"before", p.before, "after", p.after, "kept_turns", p.keptTurns, "ms", p.ms}
}

// compact keeps the newest turns that fit in 30% of the window; everything older becomes facts in the brief. nil: there was no need.
func (c *conversation) compact(force bool) *packed {
	started, before := time.Now(), c.size()
	if !force && before <= c.budget() {
		return nil
	}
	share := 0.3
	if force {
		share = 0.12
	}
	room := int(float64(c.budget()) * share)
	var keep [][]string
	for _, turn := range slices.Backward(c.turns) {
		cost := 0
		for _, text := range turn {
			cost += py.Len(text)
		}
		if len(keep) > 0 && cost > room {
			break
		}
		if cost > room {
			short := make([]string, len(turn))
			for n, text := range turn {
				short[n] = workspace.Clip(text, max(400, room/len(turn)), 0.6)
			}
			turn = short
		}
		keep = append(keep, turn)
		room -= cost
	}
	slices.Reverse(keep)
	c.turns, c.built = keep, false
	return &packed{before, c.size(), len(keep), py.Round(float64(time.Since(started).Microseconds())/1000, 2)}
}

// clip keeps the head and the tail of a text, most of it the tail.
func clip(text string, limit int) string { return workspace.Clip(text, limit, 0.6) }

func clipHead(text string, limit int) string { return workspace.Clip(text, limit, 0.3) }

func clipMostHead(text string, limit int) string { return workspace.Clip(text, limit, 0.2) }

func share(whole int, part float64) int { return int(float64(whole) * part) }

func firstLine(text string) string {
	if rows := py.Splitlines(text); len(rows) > 0 {
		return rows[0]
	}
	return ""
}

func lastOf[T any](list []T, n int) []T { return list[max(0, len(list)-n):] }

func firstOf[T any](list []T, n int) []T { return list[:min(len(list), n)] }

// numbered shows lines with their numbers, counted from 1.
func numbered(lines []string) string { return numberedFrom(lines, 1) }

func numberedFrom(lines []string, first int) string {
	rows := make([]string, len(lines))
	for n, line := range lines {
		rows[n] = strconv.Itoa(n+first) + ": " + line
	}
	return strings.Join(rows, "\n")
}

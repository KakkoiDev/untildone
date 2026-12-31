package plan

import (
	"context"
	"fmt"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// What no example shows. A finished program of nine steps had every example right and broke two sentences of the task; twenty minutes
// of looks at the end did not find them. Asked for what an example leaves out, the same 40B model named the first in two answers of three, in
// 45 seconds and before there was any work. Whether the case matters, and what comes out then, says the person.

const mostGaps = 3

// Gap is a case that the words of the person speak of and no example of the step shows.
type Gap struct {
	Words string `json:"words"` // copied from what the person said
	Case  string `json:"case"`
}

func (g Gap) String() string {
	if flat(g.Case) == flat(g.Words) {
		return g.Case
	}
	return fmt.Sprintf("%s\n     (you said: %q)", g.Case, g.Words)
}

func flat(text string) string {
	return strings.ToLower(strings.TrimRight(strings.Join(strings.Fields(strings.ReplaceAll(text, "`", "")), " "), ". "))
}

// findGaps asks once. No answer is no reason to stop: the person is asked for another example as ever.
func (e *Engine) findGaps(ctx context.Context) error {
	step, d := *e.step(), &e.State.Draft
	d.Looked = true
	shown := ""
	for n, test := range step.Tests {
		shown += fmt.Sprintf("EXAMPLE %d, run as `%s`\n", n+1, test.Command)
		if test.Input != "" {
			shown += "What goes in:\n" + clip(e.content(test.Input), 2000) + "\n"
		}
		shown += "What must come out:\n" + clip(e.content(test.Output), 2000) + "\n\n"
	}
	about := e.about() + "STEP\n" + step.Text + "\n\n"
	shape := object("missing", list(object("words", text(300), "case", text(200)), 0, mostGaps))
	_, err := e.ask(ctx, "gaps", shape, func(int) string {
		return about + shown + "A program could print exactly this and still do something else than the person wants, in a case that is in none of the examples. Compare what the " +
			"person said about this step with the examples, part by part. `missing` are at most 3 such cases, the one that is most easily got wrong first: `words` are the words of the " +
			"person that speak of it, copied exactly; `case` says in one plain sentence what happens in it, in the language of the person, and not what must come out. " +
			"Leave out what an example shows already, and what the person did not speak of. An empty list when the examples show everything.\n" +
			"Reply like this:\n" + `{"missing": [{"words": "...", "case": "..."}]}`
	}, func(found *py.Object) bool {
		items, is := found.Get("missing").([]any)
		for _, item := range items {
			if one, ok := item.(*py.Object); ok && len(d.Gaps) < mostGaps {
				g := Gap{oneLine(one.String("words")), oneLine(one.String("case"))}
				if len(flat(g.Words)) > 3 && g.Case != "" && strings.Contains(flat(about), flat(g.Words)) { // what the person never said is no gap
					d.Gaps = append(d.Gaps, g)
				}
			}
		}
		return is
	})
	return err
}

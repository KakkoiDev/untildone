package plan

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/py"
)

// P133: what the web had said is not asked again. The search and the question to the model about the ways were one piece of work that was kept
// only at its end. A small model thinks long about the ways, and that is when a person presses Ctrl-C, or the model server goes away: the same
// words were then sent to the search engines a second time, and the pages read again.
func TestTheWebIsNotSearchedAgainAfterTheTalkWasLeftWhileTheModelThought(t *testing.T) {
	k := begin(t)
	good, kept := k.Ask, ""
	gone := func(ctx context.Context, prompt string, shape *py.Object, try int) (string, error) {
		if kindOf(shape) == "options" {
			data, _ := os.ReadFile(k.path("plan.json"))
			kept = string(data) // what a talk that is killed now finds again
			return "", errors.New("gone")
		}
		return good(ctx, prompt, shape, try)
	}
	k.Engine.Ask = gone
	for _, turn := range toOptions {
		if _, err := k.Next(context.Background()); err != nil {
			t.Fatal(err)
		}
		_, answer, _ := strings.Cut(turn, ": ")
		k.Answer(context.Background(), answer)
	}
	if _, err := k.Next(context.Background()); err == nil {
		t.Fatal("nothing was said")
	}
	searched, asked := slices.Clone(k.web.asked), len(k.prompts)
	if len(searched) == 0 || !strings.Contains(kept, "https://good.example/a") {
		t.Fatalf("searched %q; kept while the model was asked:\n%s", searched, kept)
	}
	k.open()
	if q := k.next(); q.Name != "pick" || !strings.Contains(q.Show, "see https://good.example/a") {
		t.Errorf("%+v", q)
	}
	if !slices.Equal(k.web.asked, searched) {
		t.Errorf("the web was asked again: %q", k.web.asked[len(searched):])
	}
	if len(k.prompts) != asked+1 { // only the ways; the words to search for were not asked for again
		t.Errorf("the model was asked %d times more", len(k.prompts)-asked)
	}
	// `more` searches anew, with the hint
	if k.say("pick: more without python"); len(k.web.asked) <= len(searched) {
		t.Error("`more` did not search")
	}
}

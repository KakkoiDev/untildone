package ui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// Found by using it in a window of 56 columns: the advice under "Address of the model server" was broken inside the address that it
// gives as an example ("http://127.0.0." and "1:11434/v1" on the next line), and in one of 50 columns the advice under the folder had the
// word "yet," on a line of its own. The form library breaks a line twice; now the lines are broken before it gets them, at spaces.
func TestTheAdviceUnderAFieldIsBrokenAtSpaces(t *testing.T) {
	// broken says how the advice stands on the page: as the lines that it needs at this width, or else what is there.
	broken := func(s *sim, advice string, w int) string {
		want := wrap(advice, w-4)
		var page []string
		for _, l := range strings.Split(ansi.Strip(s.a.compose()), "\n") {
			page = append(page, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(l), "┃")))
		}
		at := slices.Index(page, want[0])
		if at < 0 || at+len(want) > len(page) || !slices.Equal(page[at:at+len(want)], want) {
			return strings.Join(page, "\n")
		}
		return ""
	}
	s := newSim(t, fakeAt(), 100, 30)
	s.see("Server up")
	s.press("o")
	s.see("Address of the model server")
	for w := 40; w <= 100; w++ {
		s.send(tea.WindowSizeMsg{Width: w, Height: 30})
		if page := broken(s, "The model runs there. With Ollama: http://127.0.0.1:11434/v1", w); page != "" {
			t.Fatalf("%d columns: the advice about the address is broken in another way than at its spaces\n%s", w, page)
		}
		fits(t, s.a, nil)
	}
	s.press("esc", "n")
	s.see("In which folder?")
	for w := 30; w <= 100; w++ {
		s.send(tea.WindowSizeMsg{Width: w, Height: 30})
		if page := broken(s, "The work happens there. If it is not there yet, it is made.", w); page != "" {
			t.Fatalf("%d columns: the advice about the folder is broken in another way than at its spaces\n%s", w, page)
		}
		fits(t, s.a, nil)
	}
}

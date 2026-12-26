// Tiny is the smallest Bubble Tea program with everything the harness has to see; the harness is tested on it.
package main

import (
	"fmt"
	"os"
	"strings"

	tea "charm.land/bubbletea/v2"
)

type model struct {
	width, height int
	keys          []string
	pasted        int
}

func (m model) Init() tea.Cmd { return nil }

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
	case tea.PasteMsg:
		m.pasted += len(msg.Content)
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		case "ctrl+z":
			return m, tea.Suspend
		case "p":
			panic("asked to")
		case "x":
			os.Exit(7)
		}
		m.keys = append(m.keys, msg.String())
	}
	return m, nil
}

func (m model) View() tea.View {
	v := tea.NewView(fmt.Sprintf("tiny %dx%d\nkeys: %s\npasted: %d ✓ 日本", m.width, m.height, strings.Join(m.keys, " "), m.pasted))
	v.AltScreen, v.MouseMode = true, tea.MouseModeCellMotion
	return v
}

func main() {
	if _, err := tea.NewProgram(model{}).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "tiny:", err)
		os.Exit(1)
	}
	fmt.Println("bye from tiny")
}

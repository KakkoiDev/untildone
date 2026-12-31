package ui

import (
	"image/color"
	"os"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/textarea"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
)

type theme struct {
	plain, bold, dim, accent, good, warn, bad, found lipgloss.Style
	accentColor, dimColor                            color.Color
	help                                             help.Styles
	form                                             *huh.Styles
	dark                                             bool
}

// huh gives forms the theme of this moment: the terminal may tell its background colour after a form was made.
func (t *theme) huh() huh.Theme { return huh.ThemeFunc(func(bool) *huh.Styles { return t.form }) }

func newTheme(dark bool) *theme {
	pick := lipgloss.LightDark(dark)
	shade := func(light, darker string) color.Color { return pick(lipgloss.Color(light), lipgloss.Color(darker)) }
	style := func(c color.Color) lipgloss.Style { return lipgloss.NewStyle().Foreground(c) }
	accent, dim, bad := shade("25", "75"), shade("242", "246"), shade("160", "203")
	t := &theme{
		plain:       lipgloss.NewStyle(),
		bold:        lipgloss.NewStyle().Bold(true),
		dim:         style(dim),
		accent:      style(accent).Bold(true),
		good:        style(shade("28", "78")),
		warn:        style(shade("130", "215")),
		bad:         style(bad),
		found:       lipgloss.NewStyle().Reverse(true),
		accentColor: accent,
		dimColor:    dim,
		dark:        dark,
	}
	t.help = help.Styles{ShortKey: t.bold, ShortDesc: t.dim, ShortSeparator: t.dim, Ellipsis: t.dim, FullKey: t.bold, FullDesc: t.plain, FullSeparator: t.dim}
	f := huh.ThemeBase(dark)
	f.FieldSeparator = lipgloss.NewStyle().SetString("\n\n")
	f.Focused.Base = lipgloss.NewStyle().PaddingLeft(1).BorderStyle(lipgloss.ThickBorder()).BorderLeft(true).BorderForeground(accent)
	f.Focused.Title = t.bold
	f.Focused.Description = t.dim
	f.Focused.ErrorIndicator = t.bad.SetString(" !")
	f.Focused.ErrorMessage = t.bad.SetString("! ")
	f.Focused.SelectSelector = t.accent.SetString("› ")
	f.Focused.SelectedOption = t.accent
	f.Focused.TextInput.Placeholder = t.example()
	f.Focused.TextInput.Prompt = style(accent)
	f.Focused.TextInput.Cursor = style(accent)
	f.Blurred = f.Focused
	f.Blurred.Base = f.Focused.Base.BorderStyle(lipgloss.HiddenBorder())
	f.Blurred.Title = t.plain
	f.Blurred.SelectSelector = t.dim.SetString("› ")
	t.form = f
	return t
}

func (t *theme) editor() textarea.Styles {
	s := textarea.DefaultStyles(t.dark)
	s.Focused.Base, s.Focused.Text = t.plain, t.plain
	s.Focused.CursorLine = t.plain
	s.Focused.LineNumber, s.Focused.CursorLineNumber = t.dim, t.dim
	s.Focused.Placeholder, s.Focused.EndOfBuffer = t.example(), t.dim
	s.Focused.Prompt = lipgloss.NewStyle().Foreground(t.accentColor)
	s.Cursor.Color = t.accentColor
	return s
}

// example is the text that stands in an empty field. Without colours it has to differ from typed text in another way.
func (t *theme) example() lipgloss.Style { return t.dim.Faint(os.Getenv("NO_COLOR") != "") }

// tone is the meaning of a piece of text; the theme gives it a colour.
type tone byte

const (
	plain tone = iota
	bold
	dim
	accent
	good
	warn
	bad
)

func (t *theme) tone(k tone) lipgloss.Style {
	return [...]lipgloss.Style{t.plain, t.bold, t.dim, t.accent, t.good, t.warn, t.bad}[k]
}

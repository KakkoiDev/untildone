package ui

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

var csi = regexp.MustCompile("\x1b\\[[0-?]*[ -/]*[@-~]")

// clean makes text from models, commands and files safe to show. Colour codes go; every other control character is dropped by
// itself, so that nothing after it can be hidden from the reader.
func clean(s string) string {
	if harmless(s) {
		return s
	}
	s = csi.ReplaceAllString(strings.ToValidUTF8(s, "\uFFFD"), "")
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	s = strings.ReplaceAll(s, "\t", "    ")
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n':
			return r
		case r < 0x20, r >= 0x7f && r < 0xa0, r >= 0x202a && r <= 0x202e, r >= 0x2066 && r <= 0x2069, r == 0x2028, r == 0x2029, r == 0xfeff:
			return -1
		}
		return r
	}, s)
}

func harmless(s string) bool {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c < 0x20 && c != '\n' || c >= 0x7f {
			return false
		}
	}
	return true
}

// oneLine is clean text without line breaks and runs of spaces.
func oneLine(s string) string { return strings.Join(strings.Fields(clean(s)), " ") }

// graphemes: the terminal draws joined characters such as 👩‍🍳 as one. Bubble Tea asks it at the start and draws accordingly; what is
// measured here must agree with that, or lines are cut and columns shift.
var graphemes atomic.Bool

func method() ansi.Method {
	if graphemes.Load() {
		return ansi.GraphemeWidth
	}
	return ansi.WcWidth
}

func width(s string) int {
	if len(s) < 256 && harmless(s) {
		return len(s)
	}
	return method().StringWidth(s)
}

// cut shortens to w cells.
func cut(s string, w int) string {
	if w <= 0 {
		return ""
	}
	if len(s) <= w || width(s) <= w {
		return s
	}
	if ansi.StringWidth(s) <= w { // Truncate looks at this width first, whatever the method, and would leave s as it is
		s += strings.Repeat(" ", w+1)
	}
	return method().Truncate(s, w, "…")
}

// fit shortens or pads to exactly w cells.
func fit(s string, w int) string {
	s = cut(s, w)
	return s + strings.Repeat(" ", max(0, w-width(s)))
}

// wrap breaks text into lines of at most w cells.
func wrap(s string, w int) []string {
	w = max(w, 1)
	var out []string
	for part := range strings.SplitSeq(s, "\n") {
		if len(part) <= w { // never more cells than bytes
			out = append(out, part)
			continue
		}
		for _, line := range strings.Split(method().Wrap(part, w, ""), "\n") {
			if width(line) <= w {
				out = append(out, line)
				continue
			}
			// Wrap can be a column or two over where a hyphen stands among wide characters, and the screen cut the end off.
			out = append(out, strings.Split(method().Hardwrap(line, w, true), "\n")...)
		}
	}
	return out
}

// spread puts left and right at the ends of a line of w cells; right gives way first.
func spread(left, right string, w int) string {
	gap := w - width(left) - width(right)
	if gap < 1 {
		return cut(left, w)
	}
	return left + strings.Repeat(" ", gap) + right
}

// span says a duration as a person would.
func span(d time.Duration) string {
	switch {
	case d < time.Second:
		return "0 s"
	case d < time.Minute:
		return fmt.Sprintf("%d s", int(d.Seconds()))
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		if m := int(d.Minutes()) % 60; m > 0 {
			return fmt.Sprintf("%d h %d min", int(d.Hours()), m)
		}
		return fmt.Sprintf("%d h", int(d.Hours()))
	}
	return fmt.Sprintf("%d days", int(d.Hours())/24)
}

// shortPath writes the home folder as ~ and keeps the end of a path that is too long.
func shortPath(path, home string, w int) string {
	path = homely(oneLine(path), home)
	if w <= 0 || width(path) <= w {
		return path
	}
	for path != "" && width(path) >= w { // the end of a path says the most
		_, n := utf8.DecodeRuneInString(path)
		path = path[n:]
	}
	return "…" + strings.TrimLeft(path, "\u200d\ufe0f")
}

// homely writes the home folder as ~ and leaves the name as it is: this is what goes into a field, and is used again. Two spaces,
// or the wide space of Japanese text, are part of a folder's name.
func homely(path, home string) string {
	if home != "" && home != "/" {
		if path == home {
			return "~"
		} else if rest, ok := strings.CutPrefix(path, home+"/"); ok {
			return "~/" + rest
		}
	}
	return path
}

// fullPath is what the person meant: ~ is the home folder, anything else starts at base.
func fullPath(path, home, base string) string {
	path = strings.TrimSpace(path)
	switch {
	case path == "":
		return ""
	case path == "~":
		return home
	case strings.HasPrefix(path, "~/"):
		return filepath.Join(home, path[2:])
	case filepath.IsAbs(path):
		return filepath.Clean(path)
	}
	return filepath.Join(base, path)
}

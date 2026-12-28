package worker

import (
	"slices"
	"strings"

	"github.com/KakkoiDev/untildone/internal/py"
)

// The rule shown-type. A refusal that names a type of the library (`no method .is_dir on std.sys.DirEntry`) was answered with "there is no
// is_dir", and never with what there is. A 40B model tried .is_dir, .is_file, .path and .name() on it, 29 of 152 refusals in four rounds
// of six tasks. `blood show` prints the fields of a type, and the names of an enum.
var (
	libraryType = py.Compile("\\bstd(?:\\.[a-z_]\\w*)+\\.[A-Z]\\w*")
	typeOpens   = py.Compile(`^\s*\d+ \| pub (struct|enum) (\S+?)(?:<.*)? \{$`)
	fieldIs     = py.Compile(`^\s*\d+ \|     (\w+): ([^=]+?)(?: = .*)?,$`)
	oneOfThem   = py.Compile(`^\s*\d+ \|     (\w+)(\(.*\))?,$`)
)

const mostTypes = 3

// shapes says what the types that a refusal names are made of, and the types of their fields.
func shapes(says string) (out []string) {
	if ruleOff("shown-type") {
		return nil
	}
	first, _, _ := strings.Cut(says, "\n")
	names := unique(libraryType.FindAll(first))
	for n := 0; n < len(names) && n < mostTypes; n++ {
		kind, name := "", ""
		var parts []string
		for _, line := range py.Splitlines(inBook("show", names[n])) {
			if m := typeOpens.Search(line); m != nil && name == "" {
				kind, name = m.Group(1), m.Group(2)
			} else if m := fieldIs.Search(line); m != nil && kind == "struct" {
				parts = append(parts, m.Group(1)+": "+m.Group(2))
				for _, inner := range libraryType.FindAll(m.Group(2)) {
					if !slices.Contains(names, inner) {
						names = append(names, inner)
					}
				}
			} else if m := oneOfThem.Search(line); m != nil && kind == "enum" {
				parts = append(parts, name+"."+m.Group(1)+m.Group(2))
			}
		}
		switch {
		case len(parts) == 0: // its fields are private, or it is no type
		case kind == "struct":
			field, _, _ := strings.Cut(parts[0], ":")
			out = append(out, "A `"+name+"` has these fields, written `x."+field+"` without (): "+strings.Join(firstOf(parts, 8), ", "))
		default:
			out = append(out, "A `"+name+"` is one of: "+strings.Join(firstOf(parts, 12), ", "))
		}
	}
	return out
}

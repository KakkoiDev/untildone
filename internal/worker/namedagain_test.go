package worker

import (
	"testing"
)

// P1233: an import alone is no use of a part.
func TestAnImportThatIsNeverNamedAgainIsNoUse(t *testing.T) {
	for text, only := range map[string]bool{
		"from textlib import slug\nprint(slug('a b'))\n":                        false,
		"from textlib import slug\nprint('-'.join('a b'.split()))\n":            true,
		"import textlib\nprint(textlib.slug('a'))\n":                            false,
		"import textlib\nprint('a')\n":                                          true,
		"import textlib as t\nprint(t.slug('a'))\n":                             false,
		"import os, textlib as t\nprint(os.sep)\n":                              true,
		"from textlib import (slug, other)\nprint(other)\n":                     false,
		"from textlib import slug as s, other\nprint(slug)\n":                   true, // slug is no name here
		"from lib.textlib import slug\nx = [slug(w) for w in 'a b'.split()]\n":  false,
		"from lib import textlib\nprint(textlib.slug('a'))\n":                   false,
		"from . import textlib\nprint(1)\n":                                     true,
		"from textlib import *\nprint(1)\n":                                     false,
		"from textlib import slug\n__all__ = ['slug']\n":                        false,
		"def main():\n    from textlib import slug\n    return slug\n":          false,
		"import subprocess\nsubprocess.run(['python3', 'textlib.py'])\n":        false, // no import of it: as before
		"from other import slug\nimport textlibs\nprint(slug, textlibs)\n":      false, // no import of it at all
		"from textlib import slug  # slug is used below\nprint('no')\n":         true,
		"from textlib import slug; print(slug('a'))\n":                          false,
		"import textlib.helpers\nprint(1)\n":                                    false, // another module
		"from textlib import slug\nclass A:\n    slug = 1\n":                    false, // named again: that is all that is asked
		"from textlib import slug\nimport sys\nprint(sys.argv, 'slugs', 'x')\n": true,
	} {
		if got := importedOnly(text, "lib/textlib.py", "main.py"); got != only {
			t.Errorf("%q: %v, want %v", text, got, only)
		}
	}
	if importedOnly("from textlib import slug\n", "textlib.py", "lib/__init__.py") {
		t.Error("an __init__.py hands on what it imports")
	}
	t.Setenv("UNTILDONE_WITHOUT", "named-again")
	if importedOnly("import textlib\n", "textlib.py", "main.py") {
		t.Error("without the rule an import is a use")
	}
}

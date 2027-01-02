package worker

import "testing"

const pagesGoal = "`python3 site.py SOURCE TARGET` reads the texts in the folder SOURCE and writes a page for each into the folder TARGET, which it makes when it is not there.\n\n" +
	"The folder source is an example, and the folder expected has the pages that `python3 site.py source out` writes into the folder out for it."

// Real: a post of the person, in the folder that is the example, was a step of the plan. It was written anew, and the example never came out right again.
func TestATextInTheFolderOfTheExampleIsNoWork(t *testing.T) {
	files := map[string]string{"source/posts/a.md": "one\n", "source/posts/b.md": "two\n", "source/template.html": "<p>X</p>\n", "expected/a.html": "<p>one</p>\n", "expected/b.html": "<p>two</p>\n"}
	program := "import pathlib, sys\nsource, target = map(pathlib.Path, sys.argv[1:])\ntarget.mkdir(exist_ok=True)\n" +
		"for post in (source / 'posts').glob('*.md'):\n    (target / (post.stem + '.html')).write_text((source / 'template.html').read_text().replace('X', post.read_text().strip()))\n"
	plan := []string{"site.py", "source/template.html", "source/posts/a.md"}
	replies := map[string]string{"site.py": program, "source/template.html": "<b>X</b>\n", "source/posts/a.md": "created\n"}
	for off, want := range map[string]int{"": 2, "folder-input": 0} {
		t.Run(off, func(t *testing.T) {
			t.Setenv("UNTILDONE_WITHOUT", off)
			w, _, status := worked(t, pagesGoal, nil, files, plan, "grep -q created STEP", replies)
			if left := len(events(w, "no_work")); left != want {
				t.Errorf("%d steps without work, want %d", left, want)
			}
			if off != "" {
				return
			}
			if status != "done" {
				t.Error(status)
			}
			for name, text := range files {
				if whatIsIn(w, name) != text {
					t.Errorf("%s is now %q", name, whatIsIn(w, name))
				}
			}
		})
	}
}

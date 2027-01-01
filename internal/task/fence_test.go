package task

import "testing"

// "check: ```bash" opens a code block below the line. It was read as the command `bash`, which passes before any work.
func TestAFenceBehindTheWordCheckOpensTheCommand(t *testing.T) {
	for _, text := range []string{
		"- a\n  check: ```bash\n  test -f a\n  ```\n",
		"- a\n  check: ```\n  test -f a\n  ```\n",
		"- a\n  **Check:** ~~~sh\n  test -f a\n  ~~~\n",
		"- a\n  check:\n  - ```bash\n    test -f a\n    ```\n",
	} {
		_, steps := ParseMarkdown("# G\n## Steps\n" + text + "- b\n  check:\n  ```\n  test -f b\n  ```\n")
		if len(steps) != 2 || steps[0].Check != "test -f a" || steps[1].Check != "test -f b" {
			t.Errorf("%q: %+v", text, steps)
		}
	}
	// never closed: the command is on the line below
	if _, steps := ParseMarkdown("## Steps\n- a\n  check: ```bash\n  `test -f a`\n"); steps[0].Check != "test -f a" {
		t.Errorf("never closed: %+v", steps)
	}
}

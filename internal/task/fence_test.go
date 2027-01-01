package task

import (
	"strings"
	"testing"
)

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

// A step that no one saw any more was not worked on, and the run ended with SUCCESS.
func TestNoStepIsSwallowedByWhatOnlyLooksLikeACodeBlock(t *testing.T) {
	last := "- b\n  check:\n  ```\n  test -f b\n  ```\n"
	for _, text := range []string{
		"- a\n  ```npm test``` must pass\n",
		"- a\n```a``` and ```b``` are names\n",
		"- a\n- ```\n  some code\n  ```\n",
		"- a\n1. ```bash\n   some code\n   ```\n",
		"- ```bash\n  some code\n  ```\n",
		"- a\n  - ~~~\n    - no step\n    check: `no`\n    ~~~\n",
	} {
		_, steps := ParseMarkdown("# G\n## Steps\n" + text + last)
		if n := len(steps); n == 0 || steps[n-1].Text != "b" || steps[n-1].Check != "test -f b" || n > 1 && steps[0].Check != "" {
			t.Errorf("%q: %+v", text, steps)
		}
	}
	// and in the goal
	_, steps := ParseMarkdown("# G\n- ```\n  x\n  ```\n## Steps\n- b\n  check: `test -f b`\n```\ny\n```\n")
	if len(steps) != 1 || steps[0].Check != "test -f b" {
		t.Errorf("goal: %+v", steps)
	}
}

// A goal without a list: the person's check counts also on the line below or in a code block, and an example in a code block is none.
func TestTheCheckOfAGoalWithoutAList(t *testing.T) {
	for text, want := range map[string]string{
		"Make it.\ncheck:\n`test -f a`\n":                              "test -f a",
		"Make it.\n\n**Check:**\n\n```bash\ntest -f a\n```\n":          "test -f a",
		"Make it.\ncheck: ```\ntest -f a\n```\n":                       "test -f a",
		"Make it.\n```\ncheck: `true`\n```\ncheck: `test -f a`\n":      "test -f a",
		"Write lines like this:\n```\ncheck: `true`\n```\nin doc.md\n": "",
		"Make it.\ncheck:\nthat the page loads\n":                      "",
		"Check: everything in English\n```\nan example\n```\n":         "",
	} {
		_, steps := ParseMarkdown(text)
		got := ""
		if len(steps) == 1 {
			got = steps[0].Check
		}
		if got != want || len(steps) > 1 || want == "" && len(steps) > 0 {
			t.Errorf("%q: %+v, not %q", text, steps, want)
		}
	}
}

// "---" and "* * *" are lines across the page. They became the steps "- -" and "* *".
func TestALineAcrossThePageIsNoStep(t *testing.T) {
	for _, rule := range []string{"- - -", "* * *", "   -  -  -  -", "---", "***", "___"} {
		_, steps := ParseMarkdown("# G\n## Steps\n- a\n  check: `test -f a`\n\n" + rule + "\n\n- b\n" + rule + "\n")
		if len(steps) != 2 || !strings.HasPrefix(steps[0].Text, "a") || steps[1].Check != "" {
			t.Errorf("%q: %+v", rule, steps)
		}
	}
}

// "$ " is the prompt of a terminal, copied along with the command. No command is called "$", so the check never passed.
func TestTheCopiedPromptIsNoPartOfTheCommand(t *testing.T) {
	for text, want := range map[string]string{
		"check: `$ test -f a`":                            "test -f a",
		"check: $ test -f a":                              "test -f a",
		"check:\n  ```console\n  $ test -f a\n  ```":      "test -f a",
		"check:\n  ```\n  $ true\n\n  $ test -f a\n  ```": "true &&\ntest -f a",
		"check:\n  ```\n  $ cat a\n  the output\n  ```":   "$ cat a &&\nthe output", // not only commands: left as it is
		"check:\n  ```\n  test \"$ x\" = y\n  ```":        "test \"$ x\" = y",
		"check: `$HOME/x`":                                "$HOME/x",
	} {
		if got := onlyCheck(t, "- a\n  "+text+"\n"); got != want {
			t.Errorf("%q: %q, not %q", text, got, want)
		}
	}
}

// A block may be closed with more marks than it was opened with, as Markdown has it. What came after it was read as part of the block.
func TestABlockClosedWithMoreMarks(t *testing.T) {
	_, steps := ParseMarkdown("# T\n\n- [ ] one\n  check:\n  ```bash\n  test -f a\n  ````\n- [ ] two\n  check: test -f b\n")
	if len(steps) != 2 || steps[0].Check != "test -f a" || steps[1].Check != "test -f b" {
		t.Fatalf("%+v", steps)
	}
}

package engine

import (
	"fmt"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// A stopped task waits with its record in the folder. The screen has to know it as that task's own, whatever is in its TASK.md.
func TestStoppedTaskShowsItsRecord(t *testing.T) {
	for name, text := range map[string]string{
		"draft line":      "# Say hello\n\n<!-- untildone draft: the model thought up these checks. -->\n\n## Steps\n- [ ] write hello.txt\n  check: `grep -q hello hello.txt`\n",
		"code block":      "# A sum\n\nIt prints:\n\n```\n# total\n- 3\n```\n\n## Steps\n- [ ] write sum.py\n",
		"empty box":       "# x\n\n## Steps\n- [ ] one\n- [ ]\n",
		"checks listed":   "# x\n\n- write a.txt\n  check: `test -s a.txt`\n- write b.txt\n  check: `test -s b.txt`\n",
		"check below":     "# x\n\n## Steps\n- [ ] one\n  check:\n  - `true`\n",
		"command in text": "# x\n\n## Steps\n- [ ] one\n\nAnd keep it short.\n",
		"byte order mark": "\ufeff# x\n\n## Steps\n- [ ] one\n",
		"added step":      "# x\n\n## Steps\n- [ ] one\n",
	} {
		t.Run(name, func(t *testing.T) {
			l, dir := local(t), t.TempDir()
			file := write(t, dir+"/TASK.md", text)
			goal, steps := task.ParseMarkdown(text)
			store, err := task.Open(dir)
			if name == "byte order mark" {
				goal, steps = task.ParseMarkdown(strings.TrimPrefix(text, "\ufeff"))
			}
			if err == nil {
				err = store.Create(goal, steps, nil, task.Config{})
			}
			if err == nil && name == "added step" {
				store.AddStep(2, "Repair what does not work", "", "")
				store.State.Steps[1].Added = true
				err = store.Save()
			}
			if err != nil {
				t.Fatal(err)
			}
			write(t, l.queue, fmt.Sprintf(`[{"id": 1, "task": %q, "dir": %q, "status": "waiting", "rounds": 1}]`, file, dir))
			got := only(t, l)
			if !got.Project.Exists || len(got.Project.Steps) != len(store.State.Steps) {
				t.Fatalf("the record is not shown: %+v (engine: %q %+v)", got.Project, goal, steps)
			}
		})
	}
}

package bench

import (
	"testing"
)

// Before any work nothing that the model is to write is there, a function neither. That said nothing about the check: the solution passes it.
func TestAFunctionThatIsMissingBeforeTheWork(t *testing.T) {
	b := newBed(t)
	b.put("cases/a/TASK.md", "# Write a function greet in lib.sh\n\n## Steps\n- [ ] Write lib.sh\n  check: `test -s lib.sh`\n")
	b.put("cases/a/hidden-check.txt", "[ -e lib.sh ] && . ./lib.sh; greet Ann | grep -q Ann\n")
	b.put("cases/a/solution/lib.sh", "greet() { echo \"Hello $1\"; }\n")
	b.simple("typo")
	b.put("cases/typo/hidden-check.txt", "gerp -q right out.txt\n")
	b.put("cases/typo/solution/out.txt", "right\n")
	out, _ := b.says(1, "check", "cases")
	b.has(out, "ok      a\n", "BROKEN  typo: line 1 of hidden-check.txt cannot run: gerp: command not found")
}

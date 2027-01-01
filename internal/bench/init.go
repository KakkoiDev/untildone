package bench

import (
	"embed"
	"flag"
	"fmt"
	"github.com/KakkoiDev/untildone/internal/workspace"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed all:examples
var examples embed.FS

func initCommand(argv []string) (int, error) {
	names, err := parse("init", argv, func(*flag.FlagSet) {})
	if err != nil {
		return 2, err
	}
	if len(names) > 1 {
		return 2, &usageError{"init", "give one folder"}
	}
	dir := append(names, "bench")[0]
	cases := filepath.Join(dir, "cases")
	if exists(cases) {
		return 3, fmt.Errorf("%s is there already, and nothing is overwritten. Another place: untildone bench init OTHER", cases)
	}
	if err := os.MkdirAll(dir, 0o777); err != nil {
		return 3, err
	}
	half := filepath.Join(dir, ".cases.new")
	if err := workspace.RemoveAll(half); err != nil {
		return 3, err
	}
	from, _ := fs.Sub(examples, "examples")
	if err := os.CopyFS(half, from); err != nil {
		return 3, err
	}
	if err := os.Rename(half, cases); err != nil {
		return 3, err
	}
	made, _ := fs.ReadDir(from, ".")
	fmt.Printf("Made %s in %s:\n", count(len(made), "case", "cases"), cases)
	for _, e := range made {
		fmt.Printf("  %s\n", e.Name())
	}
	fmt.Fprintf(os.Stderr, "\nTry them:       untildone bench run %s --model qwen3:1.7b\nWrite your own: copy one of the folders; TASK.md is the task, hidden-check.txt what the model never sees\n", dir)
	return 0, nil
}

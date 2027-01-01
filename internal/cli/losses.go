package cli

import (
	"fmt"
	"path/filepath"

	"github.com/KakkoiDev/untildone/internal/py"
	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/worker"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

const mostLosses = 10 // lines

// losses are the files from before the run whose content is nowhere in the folder any more, though no step said so.
func losses(store *task.Store) []workspace.Loss {
	space, original := workspace.New(filepath.Dir(store.Dir), nil, 120), filepath.Join(store.Dir, "original")
	return worker.Unasked(space.Losses(original), store.State, space, original)
}

func lossLines(all []workspace.Loss) []string {
	var out []string
	for n, one := range all {
		if n == mostLosses {
			out = append(out, fmt.Sprintf("  LOST? and %d more, all kept in .untildone/original/files", len(all)-n))
			break
		}
		what := "has another content now, and most of the old one is nowhere else"
		if one.Gone {
			what = "is gone, and most of its content is nowhere else"
		}
		out = append(out, "  LOST? "+lineBreaks.Replace(py.Decode([]byte(fmt.Sprintf("%s %s. No step says to delete it. As it was: %s", one.Name, what, one.Copy)))))
	}
	return out
}

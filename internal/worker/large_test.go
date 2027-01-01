package worker

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/KakkoiDev/untildone/internal/task"
	"github.com/KakkoiDev/untildone/internal/workspace"
)

// Whether a file is text is asked of the inputs of an example, which can be large.
func TestWhetherALargeFileIsTextIsAskedWithLittleMemory(t *testing.T) {
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "data.csv"), []byte(strings.Repeat("1,é\r\n", 5_000_000)), 0o666)
	os.WriteFile(filepath.Join(root, "cut"), []byte("a\xc3"), 0o666)
	w := &Worker{space: workspace.New(root, nil, 10)}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	is := w.isText("data.csv")
	runtime.ReadMemStats(&after)
	if used := after.TotalAlloc - before.TotalAlloc; !is || used > 1_000_000 {
		t.Errorf("text: %v, %d bytes taken", is, used)
	}
	if w.isText("cut") || w.isText("none") {
		t.Error("that is no text")
	}
}

// Whether a file can be changed in places, and whether its writer could be shown it, is asked in every turn of every file of the project.
func TestAFileTooLongToBeShownIsNotReadToLearnThat(t *testing.T) {
	w, _ := idle(t, []task.Item{{Text: "Add the line ok to data.csv", Check: "tail -1 data.csv | grep -qx ok"}}, nil)
	must(os.WriteFile(filepath.Join(w.space.Root, "data.csv"), []byte(strings.Repeat("1,é\r\n", 5_000_000)), 0o666))
	must(os.WriteFile(filepath.Join(w.space.Root, "short.txt"), []byte(strings.Repeat("a line\n", 20)), 0o666))
	step := w.state.Steps[0]
	w.prepare(step)
	w.began(step)
	a := &attempt{Worker: w, step: step}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	can, short, blind := a.canChange("data.csv"), a.canChange("short.txt"), w.blind(step, "data.csv")
	w.sources(step, 4000, "data.csv")
	runtime.ReadMemStats(&after)
	if used := after.TotalAlloc - before.TotalAlloc; can || !short || !blind || used > 2_000_000 {
		t.Errorf("can be changed: %v (the short one: %v), blind: %v, %d bytes taken", can, short, blind, used)
	}
}

// A project with more than 1000 files is not copied, so nothing is spoiled there. What was looked up before that took half a minute without a sign of life.
func TestNoLookForWeakChecksWhereThereIsNoCopy(t *testing.T) {
	steps := []task.Item{}
	for n := range 60 {
		steps = append(steps, task.Item{Text: fmt.Sprintf("Write o%d.txt", n), Check: fmt.Sprintf("grep -q ok o%d.txt", n)})
	}
	w, _ := idle(t, steps, nil)
	rows := make([]string, 100_000)
	for n := range rows {
		rows[n] = fmt.Sprintf(`"data/%d.txt": true`, n)
	}
	for n := range 1001 {
		must(os.WriteFile(filepath.Join(w.space.Root, fmt.Sprintf("o%d.txt", n)), []byte("ok\n"), 0o666))
	}
	original := filepath.Join(w.store.Dir, "original")
	must(os.MkdirAll(original, 0o777))
	must(os.WriteFile(filepath.Join(original, "list.json"), []byte(`{"files": {`+strings.Join(rows, ", ")+`}, "folders": [], "without": {}}`), 0o666))
	for _, step := range w.state.Steps {
		step.Status = "done"
	}
	began := time.Now()
	w.FindWeakChecks()
	if took := time.Since(began); took > 3*time.Second || w.state.Spoiled != 0 {
		t.Errorf("%s, %d", took, w.state.Spoiled)
	}
}

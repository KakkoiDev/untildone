package workspace

import (
	"fmt"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// state is everything that can be seen of a folder: names, kinds, rights, content, times of the files.
func state(root string) string {
	var out strings.Builder
	filepath.WalkDir(root, func(path string, e fs.DirEntry, _ error) error {
		info, err := os.Lstat(path)
		if err != nil {
			return nil
		}
		if e.Name() == ".untildone" {
			return fs.SkipDir
		}
		fmt.Fprint(&out, strings.TrimPrefix(path, root), " ", info.Mode())
		if info.Mode().IsRegular() {
			data, _ := os.ReadFile(path)
			fmt.Fprintf(&out, " %d %q", info.ModTime().UnixNano(), data)
		} else if to, err := os.Readlink(path); err == nil {
			fmt.Fprint(&out, " -> ", to)
		}
		out.WriteByte('\n')
		return nil
	})
	return out.String()
}

func TestATrialLeavesNothing(t *testing.T) {
	const files = `echo mine > a.txt; mkdir -p d/e empty .git node_modules; echo 1 > d/x; echo 2 > d/e/y; echo r > run.sh; echo c > .git/c; echo n > node_modules/n
		ln -s a.txt link; ln -s d folder; ln -s nowhere dangling; chmod 555 d/e; chmod 444 d/x; touch -t 202001020000 a.txt; mkdir ../outside; echo theirs > ../outside/x`
	for _, c := range []struct{ command, undone string }{
		{"cat a.txt", ""},
		{"echo x > stats.txt", "stats.txt"},
		{": > FILES_NOW; mkdir -p new/deep; echo x > new/deep/y", "FILES_NOW new"},
		{"mkdir new; mkfifo new/pipe pipe; echo x > new/y; chmod 000 new", "new pipe"},
		{"echo more >> a.txt", "a.txt"},
		{"echo your > a.txt; touch -t 202001020000 a.txt", "a.txt"}, // same length, same time
		{"touch a.txt", ""},
		{"rm a.txt", "a.txt"},
		{"mv a.txt b.txt", "a.txt b.txt"},
		{"chmod 755 d/e; rm -rf d empty; echo x > d", "d d/e d/e/y d/x empty"},
		{"chmod 755 d/e; rm -rf d; ln -s ../outside d; echo y > d/x", "d d/e d/e/y d/x"},
		{"chmod +x run.sh; chmod 700 d/e; echo z > d/e/z", "d/e d/e/z run.sh"},
		{"chmod 000 run.sh; chmod 000 d", "d run.sh"},
		{"rm link dangling; ln -s d link; ln -s a.txt more; rm folder; mkdir folder", "dangling folder link more"},
		{"chmod 755 d/e; rm -rf *", "a.txt d d/e d/e/y d/x dangling empty folder link node_modules run.sh"},
		{"mkdir .pytest_cache dist target; echo x > dist/x", ".pytest_cache dist target"}, // not in the list of files, but there
		{"mv node_modules other; mkdir -p k; mv d k/", "d d/e d/e/y d/x k node_modules"},
		{"git init -q sub; echo x > .untildone.txt", ".untildone.txt sub"},
	} {
		s := newSpace(t, files)
		before := state(s.Root)
		if strings.Contains(c.command, "rm -rf *") { // what is in node_modules has no copy: that is told
			before = strings.Join(keep(strings.SplitAfter(before, "\n"), func(line string) bool { return !strings.HasPrefix(line, "/node_modules") }), "")
			c.undone = strings.Replace(c.undone, "node_modules ", "", 1)
		}
		trial := must(s.Try())
		bash(t, s.Root, c.command)
		undone, lost := trial.PutBack(filepath.Join(filepath.Dir(s.Root), "aside"))
		trial.End()
		if got := strings.Join(undone, " "); got != c.undone || (len(lost) > 0) != (strings.Contains(c.command, "rm -rf *")) {
			t.Errorf("%s: undone %q, want %q; lost %q", c.command, got, c.undone, lost)
		}
		if after := state(s.Root); after != before {
			t.Errorf("%s: before\n%s\nafter\n%s", c.command, before, after)
		}
		if exists(trial.where) || exists(s.at(".untildone")) {
			t.Errorf("%s: something of ours is left", c.command)
		}
		bash(t, s.Root, "chmod -R u+rwx ..")
	}
}

func keep(lines []string, good func(string) bool) (out []string) {
	for _, line := range lines {
		if good(line) {
			out = append(out, line)
		}
	}
	return out
}

// What was saved by the user in the same moment looks like the work of the command. It is not deleted.
func TestWhatATrialUndoesIsKept(t *testing.T) {
	s := newSpace(t, "echo old > a.txt")
	aside := s.at(".untildone/set-aside/proposal-1")
	trial := must(s.Try())
	defer trial.End()
	bash(t, s.Root, "echo changed > a.txt; echo new > b.txt")
	trial.PutBack(aside)
	if got := read(t, aside+"/a.txt") + read(t, aside+"/b.txt") + read(t, s.at("a.txt")); got != "changed\nnew\nold\n" {
		t.Error(got)
	}
	bash(t, s.Root, "echo later > a.txt")
	if undone, _ := trial.PutBack(aside); len(undone) > 0 || read(t, s.at("a.txt")) != "later\n" {
		t.Error("a trial that is over was put back again")
	}
}

// Many files, and a large one: the limits of the copies for a step (4000 files, 5 MB) do not hold here.
func TestATrialInALargeProject(t *testing.T) {
	s := newSpace(t, "mkdir many; cd many; seq 1 4500 | xargs touch; cd ..; head -c 7000000 /dev/zero > big.bin")
	trial := must(s.Try())
	defer trial.End()
	bash(t, s.Root, "echo x > new.txt; echo x >> many/4400; echo x >> big.bin")
	undone, lost := trial.PutBack(filepath.Join(filepath.Dir(s.Root), "aside"))
	if info, err := os.Stat(s.at("big.bin")); strings.Join(undone, " ") != "big.bin many/4400 new.txt" || len(lost) > 0 || err != nil || info.Size() != 7_000_000 {
		t.Error(undone, lost, err)
	}
}

// A file above all limits has no copy. When it was only moved it comes back, and when it was changed that is told.
func TestATrialWithAFileWithoutACopy(t *testing.T) {
	s := newSpace(t, "echo x > a.txt; mkdir d")
	if err := os.WriteFile(s.at("d/huge"), nil, 0o666); err != nil || os.Truncate(s.at("d/huge"), copyAll+1) != nil {
		t.Fatal(err)
	}
	for command, want := range map[string]string{"mkdir n; mv d/huge n/; rm -r d": "[d d/huge n] []", "echo x >> d/huge; echo y > a.txt": "[a.txt] [d/huge]"} {
		trial := must(s.Try())
		bash(t, s.Root, command)
		undone, lost := trial.PutBack(filepath.Join(filepath.Dir(s.Root), "aside"))
		trial.End()
		if got := fmt.Sprint(undone, " ", lost); got != want || !exists(s.at("d/huge")) || exists(s.at("n")) {
			t.Errorf("%s: %s, want %s", command, got, want)
		}
	}
}

// What a step names in dist/ is part of the work, see LookAt.
func TestATrialLooksIntoFoldersThatAStepNames(t *testing.T) {
	s := newSpace(t, "mkdir -p dist/js; echo 1 > dist/js/app.js; echo 2 > dist/other")
	s.LookAt([]string{"Write dist/js/app.js"})
	before := state(s.Root)
	trial := must(s.Try())
	defer trial.End()
	bash(t, s.Root, "rm -r dist/js")
	if undone, lost := trial.PutBack(filepath.Join(filepath.Dir(s.Root), "aside")); fmt.Sprint(undone, lost) != "[dist/js/app.js] []" || state(s.Root) != before {
		t.Error(undone, lost, state(s.Root))
	}
}

// Whatever a command does: everything is as it was, and nothing outside was touched.
func TestAnyTrialLeavesNothing(t *testing.T) {
	names := []string{"a", "b.txt", "d", "d/a", "d/e", "d/e/f", "d/e/a", "g", "g/h", "g/h/i"}
	for seed := range uint64(150) {
		r := rand.New(rand.NewPCG(seed, 9))
		s := newSpace(t, "mkdir ../outside; echo theirs > ../outside/a")
		content := 0
		change := func(times int) {
			for range times {
				path, other := s.at(names[r.IntN(len(names))]), s.at(names[r.IntN(len(names))])
				if s.block(s.Rel(path)) != "" || s.block(s.Rel(other)) != "" {
					continue
				}
				info, err := os.Lstat(path)
				switch n := r.IntN(10); {
				case n == 0:
					os.RemoveAll(path)
				case n == 1:
					os.RemoveAll(path)
					os.Mkdir(path, 0o777)
				case n == 2:
					os.Rename(path, other)
				case n == 3:
					os.RemoveAll(path)
					os.Symlink([]string{s.at("a"), s.at("../outside"), "nowhere", "../outside/a"}[r.IntN(4)], path)
				case n == 4 && err == nil && info.Mode()&fs.ModeSymlink == 0:
					os.Chmod(path, []fs.FileMode{0o700, 0o500, 0o755, 0o644, 0}[r.IntN(5)])
				case err != nil || info.Mode().IsRegular():
					content++
					os.MkdirAll(filepath.Dir(path), 0o777)
					os.WriteFile(path, fmt.Appendf(nil, "%d", content%10), 0o666)
				}
			}
		}
		change(14)
		filepath.WalkDir(s.Root, func(path string, e fs.DirEntry, _ error) error { // what the owner cannot read has no copy
			if info, err := os.Lstat(path); err == nil && info.Mode()&fs.ModeSymlink == 0 {
				os.Chmod(path, info.Mode()|0o500)
			}
			return nil
		})
		before := state(s.Root)
		trial := must(s.Try())
		change(12)
		undone, lost := trial.PutBack(filepath.Join(filepath.Dir(s.Root), "aside"))
		trial.End()
		if after := state(s.Root); after != before || len(lost) > 0 || read(t, s.Root+"/../outside/a") != "theirs\n" {
			t.Fatalf("seed %d: undone %q, lost %q, before\n%s\nafter\n%s", seed, undone, lost, before, after)
		}
		bash(t, s.Root, "chmod -R u+rwx ..")
	}
}

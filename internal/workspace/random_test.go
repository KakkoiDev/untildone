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

// Whatever a model does to the files: BackTo gives the old state, and everything that was there a moment ago is still somewhere.
func TestNothingIsEverLost(t *testing.T) {
	names := []string{"a", "b.txt", "d", "d/a", "d/e", "d/e/f", "d/e/a", "g", "g/h", "g/h/i"}
	for seed := range uint64(100) {
		r := rand.New(rand.NewPCG(seed, 4))
		s := newSpace(t, "mkdir ../outside; echo theirs > ../outside/a")
		content := 0
		change := func(times int) {
			for range times {
				path, other := s.at(names[r.IntN(len(names))]), s.at(names[r.IntN(len(names))])
				if s.block(s.Rel(path)) != "" || s.block(s.Rel(other)) != "" {
					continue // through a link it would be the test that changes the folder outside
				}
				switch r.IntN(9) {
				case 0:
					os.RemoveAll(path)
				case 1:
					os.RemoveAll(path)
					os.Mkdir(path, 0o777)
				case 2:
					os.Rename(path, other)
				case 3:
					os.RemoveAll(path)
					os.Symlink([]string{s.at("a"), s.at("../outside"), "nowhere", s.at("../outside/a")}[r.IntN(4)], path)
				default:
					if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
						continue
					}
					content++
					os.MkdirAll(filepath.Dir(path), 0o777)
					os.WriteFile(path, []byte(fmt.Sprintf("content %d.%d;", seed, content)), 0o666)
				}
			}
		}
		all := func(root string) string {
			var out strings.Builder
			filepath.WalkDir(root, func(path string, e fs.DirEntry, _ error) error {
				if e != nil && e.Type().IsRegular() && !strings.Contains(path, "/snap/") {
					data, _ := os.ReadFile(path)
					out.Write(data)
				}
				return nil
			})
			return out.String()
		}
		change(12)
		snap := s.at(".untildone/snap")
		if err := s.Save(snap); err != nil {
			t.Fatal(err)
		}
		before, list := s.Fingerprint(), bash(t, s.Root, "ls -lR .")
		for round := range 3 {
			change(8)
			there := all(s.Root)
			newFiles := round < 2
			undone, err := s.BackTo(snap, s.at(".untildone/aside"), newFiles)
			if err != nil {
				t.Fatal(seed, err)
			}
			after := all(s.Root)
			for _, piece := range strings.SplitAfter(there, ";") {
				if !strings.Contains(after, piece) {
					t.Fatalf("seed %d: %s is lost; undone %v", seed, piece, undone)
				}
			}
			// Links are not part of the work, so one that is left makes a difference that is none.
			links := bash(t, s.Root, "find . -name .untildone -prune -o -type l -print") != ""
			if newFiles && !links && s.Fingerprint() != before {
				t.Fatalf("seed %d: not as it was; undone %v\n%s\n%s", seed, undone, list, bash(t, s.Root, "ls -lR ."))
			}
			if changed, _ := s.ChangedSince(snap); len(changed) != 0 {
				t.Fatalf("seed %d: still changed: %v", seed, changed)
			}
		}
		if read(t, s.at("../outside/a")) != "theirs\n" {
			t.Fatalf("seed %d: wrote through a link", seed)
		}
	}
}

package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/actions"
)

func TestMoveAndCopy(t *testing.T) {
	const setup = `mkdir -p in/deep full; printf 1 > a.txt; printf 2 > b.txt; printf 3 > in/x.md; printf 4 > in/deep/y.md; printf 5 > in/z.md; printf 6 > full/a.txt; printf 7 > .hidden.md; chmod 755 a.txt; printf L > LICENSE.txt`
	for _, c := range []struct{ tool, path, to, says, there, gone string }{
		{"move", "a.txt", "c.txt", "moved a.txt to c.txt", "c.txt=1", "a.txt"},
		{"move", "a.txt", "new/deep/c.txt", "moved a.txt to new/deep/c.txt", "new/deep/c.txt=1", "a.txt"},
		{"move", "a.txt", "in", "moved a.txt to in/a.txt (into the folder in)", "in/a.txt=1 in/x.md=3", "a.txt"},
		{"move", "a.txt", "photos", "moved a.txt to photos/a.txt (into the folder photos)", "photos/a.txt=1", "a.txt"}, // it meant a folder
		{"move", "a.txt", "photos/", "moved a.txt to photos/a.txt (into the folder photos)", "photos/a.txt=1", "a.txt"},
		{"move", "LICENSE.txt", "LICENSE", "moved LICENSE.txt to LICENSE", "LICENSE=L", "LICENSE.txt"},
		{"move", "a.txt", "Makefile", "moved a.txt to Makefile", "Makefile=1", "a.txt"},
		{"move", "in/x.md", ".", "moved in/x.md to x.md", "x.md=3", "in/x.md"},
		{"move", "`in/x.md`", "./x.md", "moved in/x.md to x.md", "x.md=3", "in/x.md"},
		{"move", "in", "out", "moved in to out", "out/x.md=3 out/deep/y.md=4", "in"},
		{"move", "in", "full", "moved in to full/in (into the folder full)", "full/in/deep/y.md=4 full/a.txt=6", "in"},
		{"copy", "in", "out", "copied in to out", "out/x.md=3 out/deep/y.md=4 in/x.md=3", ""},
		{"copy", "a.txt", "c.txt", "copied a.txt to c.txt", "a.txt=1 c.txt=1", ""},
		{"move", "in/*.md", "out", "moved in/x.md to out/x.md (into the folder out)\nmoved in/z.md to out/z.md (into the folder out)", "out/x.md=3 out/z.md=5 in/deep/y.md=4", "in/x.md in/z.md"},
		{"move", "a.txt,b.txt", "new", "moved a.txt to new/a.txt (into the folder new)\nmoved b.txt to new/b.txt (into the folder new)", "new/a.txt=1 new/b.txt=2", "a.txt b.txt"},
		{"move", "[\"a.txt\", \"b.txt\"]", "new/", "moved a.txt to new/a.txt (into the folder new)\nmoved b.txt to new/b.txt (into the folder new)", "new/a.txt=1", "a.txt b.txt"},
		{"move", "a.txt,new/a.txt", "new/a.txt", "moved a.txt to new/a.txt", "new/a.txt=1", "a.txt"},
		{"move", "a.txt,full/", "full/", "moved a.txt to full/a.txt (into the folder full)\nThe file full/a.txt that was there before is kept in .untildone/set-aside.", "full/a.txt=1", "a.txt"},
		{"move", "none.txt, gone.txt", "new", "error: none.txt, gone.txt does not exist", "", "new"},
		{"move", "a.txt", "b.txt", "moved a.txt to b.txt\nThe file b.txt that was there before is kept in .untildone/set-aside.", "b.txt=1 .untildone/set-aside/*/b.txt=2", "a.txt"},
		{"copy", "a.txt", "full", "copied a.txt to full/a.txt (into the folder full)\nThe file full/a.txt that was there before is kept in .untildone/set-aside.", "full/a.txt=1 .untildone/set-aside/*/full/a.txt=6", ""},
		{"move", "a.txt", "a.txt", "error: a.txt is already there. Give the new place in \"to\".", "a.txt=1", ""},
		{"move", "in", "in/deep", "error: in cannot go into itself", "in/deep/y.md=4", ""},
		{"copy", "in", "in/new", "error: in cannot go into itself", "in/deep/y.md=4", "in/new"},
		{"move", "in", "a.txt", "error: there is a file a.txt already, and in is a folder", "a.txt=1", ""},
		{"move", "none.txt", "c.txt", "error: none.txt does not exist, so nothing was done. These files are there:", "", "c.txt"},
		{"move", "none.txt", "b.txt", "error: none.txt does not exist, but b.txt does. Nothing was done.", "b.txt=2", ""},
		{"move", "*.png", "b", "error: *.png does not exist", "", "b"},
		{"move", "a.txt", "../c.txt", "error: use a file path inside the workspace", "a.txt=1", "../c.txt"},
		{"move", "../x", "c.txt", "error: use a file path inside the workspace", "", "c.txt"},
		{"move", "a.txt", ".untildone/c.txt", "error: use a file path inside the workspace", "a.txt=1", ""},
		{"move", "a.txt", "b.txt/c.txt", "error: ", "a.txt=1 b.txt=2", ""},
		{"move", "a.txt", "", "error: \"to\" is empty: give the new place", "a.txt=1", ""},
	} {
		s := newSpace(t, setup)
		ok, text := s.Act(act(c.tool, "path", c.path, "to", c.to))
		if ok == strings.HasPrefix(c.says, "error") || !strings.HasPrefix(text, c.says) || ok && text != c.says {
			t.Errorf("%s %s to %q: %v %q, not %q", c.tool, c.path, c.to, ok, text, c.says)
		}
		for _, want := range strings.Fields(c.there) {
			name, content, _ := strings.Cut(want, "=")
			found, _ := filepath.Glob(s.at(name))
			if len(found) != 1 || read(t, found[0]) != content {
				t.Errorf("%s %s to %q: no %s with %s", c.tool, c.path, c.to, name, content)
			}
		}
		for _, name := range strings.Fields(c.gone) {
			if exists(s.at(name)) {
				t.Errorf("%s %s to %q: %s is there", c.tool, c.path, c.to, name)
			}
		}
	}
	s := newSpace(t, setup)
	s.Act(act("copy", "path", "a.txt", "to", "c.txt"))
	if info, err := os.Stat(s.at("c.txt")); err != nil || info.Mode().Perm() != 0o755 {
		t.Error("the copy lost its rights")
	}
}

func TestMoveIsNoWayAroundTheProtection(t *testing.T) {
	s := newSpace(t, `mkdir tests; echo 1 > tests/test_a.py; echo 2 > a.txt; ln -s a.txt link; ln -s /etc/hostname out; mkfifo p; echo theirs > ../theirs; ln -s ../theirs far`)
	s.Protect([]string{"python3 tests/test_a.py"}, nil)
	for _, c := range [][3]string{
		{"move", "tests/test_a.py", "b.py"}, {"move", "tests", "other"}, {"move", "a.txt", "tests/test_a.py"}, {"copy", "a.txt", "tests/test_a.py"},
		{"move", "link", "b"}, {"copy", "link", "b"}, {"move", "out", "b"}, {"copy", "far", "b"}, {"move", "a.txt", "far"}, {"move", "p", "b"}, {"copy", "p", "b"},
	} {
		if ok, text := s.Act(act(c[0], "path", c[1], "to", c[2])); ok {
			t.Error(c, text)
		}
	}
	if read(t, s.at("tests/test_a.py")) != "1\n" || read(t, s.at("a.txt")) != "2\n" || read(t, s.at("../theirs")) != "theirs\n" {
		t.Error("something changed")
	}
	if ok, text := s.Act(act("copy", "path", "tests/test_a.py", "to", "b.py")); !ok || read(t, s.at("b.py")) != "1\n" {
		t.Error(text)
	}
}

func TestHowItWasWhenTheStepBegan(t *testing.T) {
	s := newSpace(t, "mkdir d; echo 1 > a; echo 2 > d/b; truncate -s 5000001 big; truncate -s 5000001 big2")
	must(0, s.SaveOriginal(s.at(".untildone/original")))
	bash(t, s.Root, "echo x >> big2") // not as in the originals
	must(0, s.Save(s.at(".untildone/s")))
	b := s.Began(s.at(".untildone/s"))
	if !b.File("d/b") || b.File("d") || !b.Folder("d") || b.Folder("a") || b.Kept("a") == "" || b.Kept("big") == "" || b.Kept("big2") != "" {
		t.Error("the files are not as they were")
	}
	ok, _ := s.Act(act("delete", "path", "big2"))
	if !ok || b.Kept("big2") == "" {
		t.Error("what was deleted is still there")
	}
	bash(t, s.Root, "rm -r d; echo 3 > d; echo 3 > new; echo 9 > a; rm big; mkdir e; echo 1 > e/a")
	if b.Is("a", "a") || !b.Is("e/a", "a") || b.Is("none", "a") {
		t.Error("Is")
	}
	for _, name := range []string{"a", "d/b", "big", "big2", "new", "none"} {
		if err := b.GiveBack(name, s.at(".untildone/aside")); err != nil {
			t.Error(name, err)
		}
	}
	if read(t, s.at("a")) != "1\n" || read(t, s.at("d/b")) != "2\n" || exists(s.at("new")) || !b.Is("big", "big") || !b.Is("big2", "big2") {
		t.Error("not given back")
	}
	if read(t, s.at(".untildone/aside/a")) != "9\n" || read(t, s.at(".untildone/aside/new")) != "3\n" || read(t, s.at(".untildone/aside/d")) != "3\n" {
		t.Error("what was in the way is lost")
	}
}

// Deleting a link took away the file it leads to, and left the link.
func TestDeleteTakesALinkAndNotItsFile(t *testing.T) {
	s := newSpace(t, `echo mine > real.txt; mkdir d; echo mine > d/a; echo t > test_a.py
		ln -s real.txt link; ln -s d folder; ln -s nowhere dangling; ln -s /etc/hostname out; ln -s ../real.txt d/up; ln -s test_a.py check`)
	s.protected = map[string]frozen{"test_a.py": {}}
	for _, name := range []string{"link", "folder", "dangling", "out", "folder-is-gone/x", "d/up", "check"} {
		ok, text := s.Act(actions.New("delete", "", "path", name))
		_, err := os.Lstat(s.at(name))
		if want := name != "check" && name != "folder-is-gone/x"; ok != want || (err != nil) != (name != "check") {
			t.Errorf("%s: %v %s", name, ok, text)
		}
	}
	if got := bash(t, s.Root, "cat real.txt d/a test_a.py; ls; ls d"); got != "mine\nmine\nt\ncheck\nd\nreal.txt\ntest_a.py\na\n" {
		t.Error(got)
	}
}

package workspace

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestWhatIsLost: files from before the run, a command, and which of them are nowhere any more ("-": deleted, "~": another content).
func TestWhatIsLost(t *testing.T) {
	const start = `printf 'Quarter one\nsales went up by twelve percent\nmore tea than coffee\n' > report.txt; printf 'day,cups\nmon,4\ntue,7\n' > a.csv; printf 5 > count.txt
		head -c 40000 /dev/urandom > app.db; echo x > photo.jpg; mkdir old; echo final > old/final.txt; : > empty.txt; echo some text | gzip > t.gz
		printf 'import os\nimport sys\nHERE = 1\nprint(HERE)\n' > one.py; printf 'import os\nimport sys\nHERE = 1\nos.exit(3)\n' > two.py`
	for _, c := range []struct{ name, command, want string }{
		{"nothing", "true", ""},
		{"deleted", "rm report.txt photo.jpg app.db empty.txt", "-app.db -photo.jpg -report.txt"},
		{"moved", "mkdir new; mv report.txt photo.jpg app.db old new", ""},
		{"a new text in the place", "mkdir photos; echo photo.jpg > photos/photo.jpg; rm photo.jpg", "-photo.jpg"},
		{"one word is no proof", "echo final.txt > final.txt; rm -r old", "-old/final.txt"},
		{"another content", "printf 'Cats are nice\nand they sleep a lot\n' > report.txt; echo png > photo.jpg; echo nothing > app.db", "~app.db ~report.txt"},
		{"emptied", ": > report.txt", "~report.txt"},
		{"edited", "perl -pi -e s/twelve/ten/ report.txt; echo wed,1 >> a.csv; echo 6 > count.txt; printf 'one more row' >> app.db", ""},
		{"every line edited", "perl -pi -e 's/$/ !/; s/^/- /' report.txt a.csv", ""},
		{"moved and changed", "sed 's/^/> /' report.txt > r.md; rm report.txt", ""},
		{"converted", `echo '[{"day":"mon","cups":4},{"day":"tue","cups":7}]' > a.json; rm a.csv`, ""},
		{"split", "head -1 report.txt > 1.txt; tail -2 report.txt > 2.txt; rm report.txt", ""},
		{"merged", "cat report.txt a.csv > all.txt; rm report.txt a.csv", ""},
		{"only what many files have is left", "rm one.py", "-one.py"},
		{"packed", "gzip report.txt", ""},
		{"packed anew", "echo other words | gzip > t.gz", ""},
		{"a text where a packed file was", "echo other words > t.gz", "~t.gz"},
		{"a link to elsewhere", "rm report.txt; ln -s /dev/null report.txt", "~report.txt"},
		{"a folder in its place", "rm report.txt; mkdir report.txt", "~report.txt"},
	} {
		s := newSpace(t, start)
		if err := s.SaveOriginal(s.at(".untildone/original")); err != nil {
			t.Fatal(err)
		}
		bash(t, s.Root, c.command)
		var got []string
		for _, one := range New(s.Root, nil, 0).Losses(s.at(".untildone/original")) {
			mark := "~"
			if one.Gone {
				mark = "-"
			}
			got = append(got, mark+one.Name)
			if one.Copy != filepath.Join(".untildone/original/files", one.Name) || !exists(s.at(one.Copy)) {
				t.Error("no copy at", one.Copy)
			}
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: %v, want %q", c.name, got, c.want)
		}
	}
	if none := newSpace(t, "true").Losses("/nowhere"); none != nil {
		t.Error(none)
	}
}

func TestTheOldTextIsStillInIt(t *testing.T) {
	s := newSpace(t, "true")
	for n, c := range []struct {
		old, now string
		want     bool
	}{
		{"buy milk\ncall Ann at 5\n", "buy milk\ncall Ann at 5\nbuy tea\n", true},
		{"buy milk\ncall Ann at 5", "buy milk\ncall Ann at 5buy tea\n", true}, // echo >>, and there was no line end
		{"buy milk\ncall Ann at 5\n", "buy tea\n", false},
		{"buy milk\ncall Ann at 5\n", "buy milk\nbuy tea\n", false},
		{"def f(x):\n    return x\n", "def f(x: int) -> int:\n    \"\"\"It.\"\"\"\n    return x\n", true},
		{`{"a": 1}`, "{\n  \"a\": 1,\n  \"debug\": true\n}\n", true},
		{"牛乳を買う\n", "- 牛乳を買う\n- お茶\n", true},
		{"牛乳を買う\n", "お茶を買う\n", false},
		{"a\r\nb\r\n", "a\nb\nc\n", true},
		{"", "x\n", true},
		{"\x00\x01", "text", true}, // no text: it cannot be told
	} {
		name := fmt.Sprintf("%d.txt", n)
		if err := os.WriteFile(s.at(name), []byte(c.old), 0o666); err != nil {
			t.Fatal(err)
		}
		if err := s.Save(s.at(".untildone/s")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(s.at("new"), []byte(c.now), 0o666); err != nil {
			t.Fatal(err)
		}
		if got := s.Began(s.at(".untildone/s")).Holds("new", name); got != c.want {
			t.Errorf("%q in %q: %v", c.old, c.now, got)
		}
	}
}

// Each of them was compared with each other one: the report of a step that had moved 1500 files took 45 s, and so did `untildone status`.
func TestThousandsOfMovedFilesAreNoLongLook(t *testing.T) {
	s := New(t.TempDir(), nil, 10)
	os.Mkdir(s.at("in"), 0o777)
	for n := range 1500 {
		os.WriteFile(s.at(fmt.Sprintf("in/%04d.txt", n)), fmt.Appendf(nil, "ann%04d bob%04d cat%04d\n", n, n, n), 0o666)
	}
	original := s.at(".untildone/original")
	if err := s.SaveOriginal(original); err != nil {
		t.Fatal(err)
	}
	os.Rename(s.at("in"), s.at("out"))
	os.Remove(s.at("out/0007.txt"))
	os.WriteFile(s.at("out/0008.txt"), []byte("nothing of it all\n"), 0o666)
	began := time.Now()
	lost := s.Losses(original)
	if took := time.Since(began); took > 10*time.Second || len(lost) != 2 || lost[0].Name != "in/0007.txt" || lost[1].Name != "in/0008.txt" {
		t.Errorf("%s: %v", took, lost)
	}
}

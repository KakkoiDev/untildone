package workspace

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// One line of a long log with lines that come again and again: finding out what changed took minutes, and the worker was ended as frozen.
func TestALineOfALongLog(t *testing.T) {
	s, log := newSpace(t, ""), strings.Builder{}
	const line, kinds = 5000, 150
	was, chance := 0, rand.New(rand.NewPCG(1, 1))
	for n := 1; log.Len() < 9_900_000; n++ {
		kind := chance.IntN(kinds)
		if n == line {
			was = kind
		}
		fmt.Fprintf(&log, "INFO request %d ok\n", kind)
	}
	if err := os.WriteFile(s.at("a.log"), []byte(log.String()), 0o666); err != nil {
		t.Fatal(err)
	}
	said, began := make(chan string, 1), time.Now()
	go func() {
		_, text := s.Act(act("edit_lines", "path", "a.log", "first", fmt.Sprint(line), "last", fmt.Sprint(line), "content", "other\n"))
		said <- text
	}()
	select {
	case text := <-said:
		if want := fmt.Sprintf("replaced lines 5000-5000 of a.log\nLines removed (-) and added (+):\n-INFO request %d ok\n+other", was); text != want {
			t.Errorf("%q", text)
		}
		t.Log(time.Since(began)) // 0.3 s
	case <-time.After(30 * time.Second):
		t.Error("still at it after 30 s")
	}
}

// Reading a large project takes longer than a worker may be silent.
func TestAFingerprintGivesSignsOfLife(t *testing.T) {
	s, signs := newSpace(t, ""), 0
	for n := range 80 {
		path := s.at(fmt.Sprint(n))
		if os.WriteFile(path, nil, 0o666) != nil || os.Truncate(path, 999_999) != nil {
			t.Fatal(path)
		}
	}
	s.Beat = func(float64, string) { signs++ }
	if s.Fingerprint(); signs != 3 {
		t.Error(signs)
	}
}

func TestAChangeAfterThousandsOfFilesIsSeen(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "assets"), 0o777); err != nil {
		t.Fatal(err)
	}
	for n := range mostFiles {
		os.WriteFile(filepath.Join(root, "assets", strconv.Itoa(n)), nil, 0o666)
	}
	os.MkdirAll(filepath.Join(root, "src"), 0o777)
	os.WriteFile(filepath.Join(root, "src", "app.py"), []byte("print(1)\n"), 0o666)
	space := New(root, nil, 10)
	before := space.Fingerprint()
	os.WriteFile(filepath.Join(root, "src", "app.py"), []byte("print(22)\n"), 0o666)
	if space.Fingerprint() == before {
		t.Error("the change was not seen")
	}
}

// With 1 GB of data among the tests the worker and the supervisor held 1 GB each, as long as the run went on.
func TestLargeProtectedFilesAreNotHeldInMemory(t *testing.T) {
	s := newSpace(t, "mkdir tests; head -c 60000000 /dev/zero > tests/data.bin; echo 1 > tests/small.txt; printf '1\\n2\\n' > tests/z.txt")
	used := func() int64 {
		var now runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&now)
		return int64(now.HeapAlloc)
	}
	kept := s.at(".untildone/protected")
	for _, who := range []string{"the first worker", "the next one"} {
		before := used()
		one := New(s.Root, nil, 10)
		if err := one.ProtectFrom(kept, nil, []string{"tests/*"}); err != nil {
			t.Fatal(err)
		}
		if more := used() - before; more > 30_000_000 {
			t.Errorf("%s holds %d bytes", who, more)
		}
		// all of them come back as they were, also when the copies in .untildone are spoiled
		bash(t, s.Root, "printf x | dd of=tests/data.bin bs=1 seek=59999999 conv=notrunc 2> /dev/null; rm tests/small.txt; echo 3 >> tests/z.txt")
		if changed, err := one.RestoreProtected(); err != nil || !slices.Equal(changed, []string{"tests/data.bin", "tests/small.txt", "tests/z.txt"}) {
			t.Errorf("%s: %v %v", who, changed, err)
		}
		if changed, err := one.RestoreProtected(); err != nil || len(changed) > 0 {
			t.Errorf("%s, again: %v %v", who, changed, err)
		}
		for name, text := range map[string]string{"data.bin": strings.Repeat("\x00", 60_000_000), "small.txt": "1\n", "z.txt": "1\n2\n"} {
			if now, _ := os.ReadFile(s.at("tests/" + name)); string(now) != text {
				t.Errorf("%s: %s did not come back as it was", who, name)
			}
		}
	}
	bash(t, s.Root, "echo 3 >> tests/data.bin")
	if undone, _, _ := GiveBack(s.Root, false); !slices.Equal(undone, []string{"tests/data.bin"}) {
		t.Errorf("at the end: %v", undone)
	}
	bash(t, s.Root, "test $(wc -c < tests/data.bin) -eq 60000000; test ! -e .untildone/protected")
}

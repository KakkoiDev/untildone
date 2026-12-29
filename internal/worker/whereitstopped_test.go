package worker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

func TestAMarkStandsOnlyBeforeAWholeStatement(t *testing.T) {
	text := `pub fn main() -> u8 fails { std.sys.IoError } {
    let a = read(
        first()?,
        b)?
    if ready()? { return 1 }
    let c = match a {
        1 => two()?,
        _ => 3
    }
    // is it?
    P { x: one()? }
    if c > 9 { fail std.Malformed { at: 0 } }
}`
	marks := []string{}
	for n, line := range strings.Split(marked("a.blood", text), "\n") {
		if strings.Contains(line, "dbg(") {
			marks = append(marks, string(rune('0'+(n+1)/10))+string(rune('0'+(n+1)%10)))
		}
	}
	if got := strings.Join(marks, " "); got != "05 11 12" {
		t.Errorf("marks before the lines %s\n%s", got, marked("a.blood", text))
	}
}

func TestThePlaceOfAFailureIsTheLastMarkBeforeIt(t *testing.T) {
	for printed, want := range map[string]stop{
		"a.blood:5: @at a.blood:5\na.blood:18: @at a.blood:18\nblood failure: std.sys.IoError":                                                    {"", "a.blood", 18},
		"x: @at a.blood:3\nblood failure: std.Malformed\nx: @at a.blood:9\nblood failure: std.sys.IoError":                                        {"", "a.blood", 9},
		"  fail cases=1: x: @at a.blood:7\nx: @at b.blood:2\nblood failure: test r.n returned error std.Malformed (tag 2), propagated by '?'\n\n": {"r.n", "b.blood", 2},
	} {
		if got := stopsIn(printed); len(got) != 1 || got[0] != want {
			t.Errorf("%q: %v", printed, got)
		}
	}
	if got := stopsIn("blood failure: std.sys.IoError"); len(got) != 0 {
		t.Errorf("no mark, no place: %v", got)
	}
	if saysOnlyWhat("number must be between 1 and 3999\nblood failure: std.Malformed\nrefused : no matching tests") {
		t.Error("a failure that was wanted, before the one that counts")
	}
}

// Two programs of a 40B model, for which Blood said `blood failure: std.sys.IoError` and no more.
func TestWhereARealProgramStopped(t *testing.T) {
	realBlood(t)
	for name, c := range map[string]struct{ text, says string }{
		"a folder is read": {readsAFolder, "\nThe program ended with this failure at line 18 of twins.blood: `let c = std.sys.Fs.read_text(paths[j])?`"},
		"in a function":    {readsItInAnIf, "\nThe program ended with this failure at line 14 of twins.blood: `if std.sys.Fs.read_text(paths[j])? == std.sys.Fs.read_text(path)? {`"},
	} {
		t.Run(name, func(t *testing.T) {
			w := planner(t, "Find the twins")
			store, err := task.Open(w.space.Root)
			must(err)
			w.store, w.cfg = store, &task.Config{CheckTimeout: 30}
			must(os.MkdirAll(filepath.Join(w.space.Root, "box", "deep"), 0o777))
			must(os.WriteFile(filepath.Join(w.space.Root, "box", "a.txt"), []byte("a\n"), 0o666))
			must(os.WriteFile(filepath.Join(w.space.Root, "twins.blood"), []byte(c.text), 0o666))
			check := "blood run twins.blood -- box | grep -q nothing"
			_, printed := w.space.Prove(check, 30, true)
			if got := w.whereItStopped(check, printed); got != c.says {
				t.Errorf("%q after %q", got, printed)
			}
			if text, _ := os.ReadFile(filepath.Join(w.space.Root, "twins.blood")); string(text) != c.text {
				t.Error("the program was changed")
			}
		})
	}
}

const readsAFolder = `pub fn main() -> u8 fails { std.sys.IoError, std.Malformed } {
    provide { std.sys.Host } {
        let args = std.os.args()
        let folder = if args.len() > 0 { args[0] } else { "." }
        let entries = std.sys.Fs.list(folder)?
        let paths: Vec<str> = []
        let i: u64 = 0
        while i < entries.len() {
            let e = entries[i]
            let p = std.text.join([folder.clone(), "/", e.name.clone()], "")
            paths.push(p)
            i = i + 1
        }
        let n = paths.len()
        let contents: Vec<str> = []
        let j: u64 = 0
        while j < n {
            let c = std.sys.Fs.read_text(paths[j])?
            contents.push(c)
            j = j + 1
        }
        let i: u64 = 0
        while i < n {
            let j: u64 = i + 1
            while j < n {
                if contents[i] == contents[j] {
                    let k: u64 = j + 1
                    while k < n {
                        if contents[k] == contents[i] {
                            let a = paths[i]
                            let b = paths[j]
                            let c = paths[k]
                            let out = "${a} ${b} ${c}\n"
                            std.sys.Stdio.write_out(out)?
                        }
                        k = k + 1
                    }
                    j = j + 1
                } else {
                    j = j + 1
                }
            }
            i = i + 1
        }
        0
    }
}
`

const readsItInAnIf = `pub fn main() -> u8 fails { std.sys.IoError, std.Malformed } {
    provide { std.sys.Host } {
        let args = std.os.args()
        let folder = if args.len() > 0 { args[0] } else { "." }
        let paths: Vec<str> = []
        collect_files(folder, mut paths)?
        let groups: Vec<Vec<str>> = []
        let i: u64 = 0
        while i < paths.len() {
            let path = paths[i]
            let group: Vec<str> = []
            let j: u64 = i
            while j < paths.len() {
                if std.sys.Fs.read_text(paths[j])? == std.sys.Fs.read_text(path)? {
                    group.push(paths[j].clone())
                }
                j = j + 1
            }
            if group.len() > 1 {
                group.sort()
                groups.push(group)
            }
            i = i + 1
        }
        let out = ""
        let g: u64 = 0
        while g < groups.len() {
            let group = groups[g]
            let k: u64 = 0
            while k < group.len() {
                out.push(group[k])
                if k + 1 < group.len() { out.push(" ") }
                k = k + 1
            }
            out.push("\n")
            g = g + 1
        }
        std.sys.Stdio.write_out(std.text.into_bytes(out))?
        0
    }
}

fn collect_files(dir: str, mut paths: Vec<str>) needs { std.sys.Fs } fails { std.sys.IoError, std.Malformed } {
    let entries = std.sys.Fs.list(dir)?
    let i: u64 = 0
    while i < entries.len() {
        let e = entries[i]
        let name = e.name
        if name == "." || name == ".." { i = i + 1; continue }
        let full = "${dir}/${name}"
        if std.sys.Fs.exists(full)? {
            paths.push(full)
        } else {
            collect_files(full, mut paths)?
        }
        i = i + 1
    }
}
`

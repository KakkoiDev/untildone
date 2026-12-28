package worker

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// What the hint for a byte says has to be true: it was wrong once, and compiled.
func TestTheHintForAByteIsTrue(t *testing.T) {
	if _, err := exec.LookPath("blood"); err != nil {
		t.Skip("no blood here")
	}
	folder := t.TempDir()
	must(os.WriteFile(filepath.Join(folder, "a.blood"), []byte(`fn number(t: str) -> str { let s = ""; let i: u64 = 0; while i < t.len() { let c = t.byte(i); s.push("${c}"); i = i + 1 }; s }
fn pushed(t: str) -> str { let s = ""; let i: u64 = 0; while i < t.len() { let c = t.byte(i); s.push_byte(c); i = i + 1 }; s }
fn bytes(t: str) -> str fails { std.Malformed } { let s = std.bytes.Bytes.new(); let i: u64 = 0; while i < t.len() { let c = t.byte(i); s.push_byte(c); i = i + 1 }; s.to_str()? }
pub fn main() -> u8 fails { std.sys.IoError, std.Malformed } {
    provide { std.sys.Host } {
        std.sys.Stdio.eprintln("${number("xy")} ${pushed("x, y")} ${bytes("é 蛙")?}")
        0
    }
}
`), 0o666))
	run := exec.Command("blood", "run", "a.blood")
	run.Dir = folder
	if out, err := run.CombinedOutput(); err != nil || string(out) != "120121 x, y é 蛙\n" {
		t.Errorf("%v %s", err, out)
	}
}

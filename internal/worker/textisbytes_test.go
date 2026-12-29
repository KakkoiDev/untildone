package worker

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

const noBytes = "[check] rejected dot_call: no method `.as_bytes` on `str` (script.main) at a.blood:1:37 (expr 141)\nhint: on `str` use `std.bytes.of_str(s)`"

func TestATextIsWrittenAsItIs(t *testing.T) {
	for _, c := range []struct {
		text, fixed string
		count       string
	}{
		{"std.sys.Stdio.write_out(out.as_bytes())?\n", "std.sys.Stdio.write_out(out)?\n", "(1)"},
		{"std.sys.Stdio.write_out(\"é) ${n}\\n\".as_bytes())?\n", "std.sys.Stdio.write_out(\"é) ${n}\\n\")?\n", "(1)"},
		{"if a { write_out(v[0].trim().as_bytes())? } else { write_out(b.as_bytes())? }\n", "if a { write_out(v[0].trim())? } else { write_out(b)? }\n", "(2)"},
		{"std.sys.write_text(\"stats.txt\", out.as_bytes())?\n", "std.sys.write_text(\"stats.txt\", out)?\n", "(1)"},
	} {
		if fixed, what := asTold(c.text, said(1, noBytes)); fixed != c.fixed || !strings.Contains(what, c.count) {
			t.Errorf("%q\n got %q (%s)\nwant %q", c.text, fixed, what, c.fixed)
		}
	}
	for _, text := range []string{ // here the bytes are wanted, or the call is not whole on its line: the model decides
		"let b = line.as_bytes()\n", "std.sys.Fs.write(\"a\", out.as_bytes())?\n", "write_out(f(out.as_bytes()))?\n", "write_out(out.as_bytes(\n",
	} {
		if fixed, what := asTold(text, said(1, noBytes)); what != "" || fixed != text {
			t.Errorf("%q became %q (%s)", text, fixed, what)
		}
	}
	t.Setenv("UNTILDONE_WITHOUT", "text-is-bytes")
	if _, what := asTold("write_out(out.as_bytes())?\n", said(1, noBytes)); what != "" {
		t.Errorf("switched off, and it did: %s", what)
	}
}

// The real compiler refuses the one and prints the other.
func TestTheRealCompilerTakesTheTextAsItIs(t *testing.T) {
	realBlood(t)
	t.Chdir(t.TempDir())
	text := "pub fn main() -> u8 fails { std.sys.IoError } {\n    provide { std.sys.Host } {\n        let out = \"tea\"\n        std.sys.Stdio.write_out(out.as_bytes())?\n        std.sys.Stdio.write_out(\"\\n\".as_bytes())?\n        0\n    }\n}\n"
	for range 2 {
		write("a.blood", text)
		out, err := exec.Command("blood", "run", "a.blood").CombinedOutput()
		at := refusedAt(string(out))
		if err == nil || at == nil {
			t.Fatalf("not refused as expected: %s", out)
		}
		fixed, what := asTold(text, at)
		if what == "" {
			t.Fatalf("nothing done for: %s", out)
		}
		text = fixed
	}
	write("a.blood", text)
	run := exec.Command("blood", "run", "a.blood")
	run.Stderr = os.Stderr
	if out, err := run.Output(); err != nil || string(out) != "tea\n" {
		t.Errorf("printed %q, %v\n%s", out, err, text)
	}
}

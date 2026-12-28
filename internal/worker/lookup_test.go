package worker

import (
	"strings"
	"testing"
)

// bookBlood is a stand-in for `blood` with a library of two functions; it refuses a file that calls `std.mem.repeat` or `.pad_left`.
func bookBlood(t *testing.T) {
	t.Helper()
	fakeBloodScript(t, "#!/bin/sh\n"+
		"if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"+
		"if [ \"$1 $2\" = \"show --sig\" ]; then\n"+
		"  [ -f package.blood ] || { echo 'error: no Blood workspace or package found'; exit 1; }\n"+
		"  shift 2; code=0\n"+
		"  for name in \"$@\"; do case \"$name\" in\n"+
		"    std.text.repeat) echo '1 | pub fn std.text.repeat(s: str, n: u64) -> str';;\n"+
		"    std.num.parse_u64) echo 'pub fn std.num.parse_u64(s: str) -> u64 fails { std.Malformed, std.Overflow }';;\n"+
		"    std.mem.repeat) echo \"error: not found: definition \\`std.mem.repeat\\` — branch main has no such definition; did you mean: std.mem.replace, std.x.y?\"; code=1;;\n"+
		"    std.mem.replace) echo 'pub fn std.mem.replace<T>(mut place: T, move value: T) -> T';;\n"+
		"    std.Gen.repeat) echo 'pub fn std.Gen.repeat<T>(x: T) -> std.Gen<T>';;\n"+
		"    *) echo \"error: not found: definition \\`$name\\` — branch main has no such definition\"; code=1;;\n"+
		"  esac; done; exit $code\n"+
		"fi\n"+
		"if [ \"$1 $2\" = \"map std.text.*pad*\" ]; then\n"+
		"  echo '// std/text/builder.blood — pub struct std.text.Builder'; echo 'pub fn pad(b: std.text.Builder)'; echo\n"+
		"  echo '// std/text/fmt.blood — std.text'; echo 'pub fn push_pad_start(mut s: str, x: str, width: u64)  // Appends `x` after the fill.'; exit 0\n"+
		"fi\n"+
		"if [ \"$1\" = map ]; then exit 0; fi\n"+
		"if [ \"$1\" = run ]; then\n"+
		"  [ -f \"$2\" ] || exit 2\n"+
		"  at=$(grep -n 'std.mem.repeat' \"$2\" | head -1 | cut -d: -f1)\n"+
		"  if [ -n \"$at\" ]; then echo \"[load] rejected unbound_name: std.mem.repeat is not bound; did you mean std.text.repeat or std.Gen.repeat? ($2) at $2:$at:9\" >&2; exit 1; fi\n"+
		"  at=$(grep -n 'pad_left' \"$2\" | head -1 | cut -d: -f1)\n"+
		"  if [ -n \"$at\" ]; then echo \"[check] rejected dot_call: no method \\`.pad_left\\` on \\`str\\` (script.main) at $2:$at:9 (expr 3)\" >&2; exit 1; fi\n"+
		"  echo hi\n"+
		"fi\n")
}

func TestTheNamesOfTheLibraryInARefusalAreFound(t *testing.T) {
	for _, c := range []struct{ says, line, want string }{
		{"[check] rejected type_mismatch: expected `str`, found `u64` (script.main) at a.blood:3:5", `let p = val + std.text.repeat(' ', pad) // std.not.this "std.nor.this"`, "std.text.repeat"},
		{"[check] rejected dot_call: no method `.pad_left` on `str` (script.main) at a.blood:3:5", "let p = val.pad_left(3)", "std.text.pad_left"},
		{"[check] rejected dot_call: no method `.collect` on `std.Vec<str>` (script.main) at a.blood:3:5", "let p = a.collect()", "std.Vec.collect"},
		{"[check] rejected dot_call: no method `.to_u64` on `u8` (script.main) at a.blood:3:5", "let p = a.to_u64()", "std.u8.to_u64"},
		{"[check] rejected dot_call: no method `.go` on `Thing` (script.main) at a.blood:3:5", "let p = a.go()", ""},
		{"[load] rejected unbound_name: std.mem.repeat is not bound; did you mean std.text.repeat or std.Gen.repeat or std.a.b? (a.blood) at a.blood:3:5", "let p = std.mem.repeat(x)", "std.mem.repeat std.text.repeat std.Gen.repeat"},
		{"[check] rejected type_mismatch: expected `u64` (script.main) at a.blood:3:5", "let p = std.sys + a.b.c", ""}, // a namespace alone is no function
	} {
		if got := strings.Join(namesIn(c.says, c.line), " "); got != c.want {
			t.Errorf("%s | %s\n got %q\nwant %q", c.says, c.line, got, c.want)
		}
	}
}

func TestWhatTheLibraryDeclaresIsLookedUp(t *testing.T) {
	bookBlood(t)
	w := &Worker{}
	for _, c := range []struct{ says, line, want string }{
		{"[check] rejected type_mismatch: expected `bool`, found `u64` (script.main) at a.blood:3:5", "let p = std.text.repeat(' ', pad)",
			"The library of Blood declares (`blood show --sig NAME` prints this):\npub fn std.text.repeat(s: str, n: u64) -> str"},
		{"[load] rejected unbound_name: std.mem.repeat is not bound; did you mean std.text.repeat? (a.blood) at a.blood:3:5", "let p = std.mem.repeat(x)",
			"The library of Blood declares (`blood show --sig NAME` prints this):\nThere is no `std.mem.repeat` in Blood.\nWhat there is:\npub fn std.mem.replace<T>(mut place: T, move value: T) -> T\npub fn std.text.repeat(s: str, n: u64) -> str"},
		{"[check] rejected dot_call: no method `.pad_left` on `str` (script.main) at a.blood:3:5", "let p = val.pad_left(3)",
			"The library of Blood declares (`blood show --sig NAME` prints this):\nThere is no `std.text.pad_left` in Blood.\nWhat there is:\npub fn std.text.push_pad_start(mut s: str, x: str, width: u64)  // Appends `x` after the fill."},
		{"[check] rejected dot_call: no method `.zz` on `str` (script.main) at a.blood:3:5", "let p = val.zz()",
			"The library of Blood declares (`blood show --sig NAME` prints this):\nThere is no `std.text.zz` in Blood."},
		{"[check] rejected type_mismatch: expected `u64` (script.main) at a.blood:3:5", "let p = a + b", ""},
		{"[check] rejected type_mismatch: expected `str`, found `u64` (script.main) at a.blood:3:5", "out.push(n)", numberToText},
		{"[check] rejected type_mismatch: expected `str`, found `u8` (script.main) at a.blood:3:5", "out.push(c)", byteToText},
		{"[check] rejected type_mismatch: expected `str`, found `u64` (script.main) at a.blood:3:5", "let p = std.text.repeat(' ', pad) ",
			numberToText + "\n\nThe library of Blood declares (`blood show --sig NAME` prints this):\npub fn std.text.repeat(s: str, n: u64) -> str"},
		{"[check] rejected type_mismatch: expected `u64`, found `str` (script.main) at a.blood:3:5", "let p = a + b",
			textToNumber + "\n\nThe library of Blood declares (`blood show --sig NAME` prints this):\npub fn std.num.parse_u64(s: str) -> u64 fails { std.Malformed, std.Overflow }"},
		{"[check] rejected type_mismatch: expected `str`, found `()` (script.main) at a.blood:3:5", "let p = a", ""},
	} {
		if got := w.lookedUp(&refusal{file: "a.blood", line: 3, says: c.says}, c.line); got != c.want {
			t.Errorf("%s\n got %q\nwant %q", c.says, got, c.want)
		}
	}
	if got := w.lookedUp(&refusal{file: "a.py", line: 3, says: "SyntaxError: std.text.repeat"}, "std.text.repeat()"); got != "" {
		t.Errorf("another language: %q", got)
	}
}

// TestTheModelSeesTheDeclarationWithTheRefusal: in the question for the one line, and in the briefing of the next turn.
func TestTheModelSeesTheDeclarationWithTheRefusal(t *testing.T) {
	bookBlood(t)
	t.Setenv("UNTILDONE_WITHOUT", "shown-program")
	var seen []string
	script := func(n int, q *asked) answer {
		seen = append(seen, strings.Join(texts(q), "\n"))
		if n == 0 {
			return answer{text: "```\n# a\n# std.mem.repeat(x)\n```"}
		}
		return answer{text: "```\n# std.text.repeat(x, 2)\n```"}
	}
	got := play(t, oneStep("Write tool.blood that prints hi", "blood run tool.blood | grep -q hi", 1, 3, script), 1)
	want := "There is no `std.mem.repeat` in Blood.\nWhat there is:\npub fn std.mem.replace<T>(mut place: T, move value: T) -> T\npub fn std.text.repeat(s: str, n: u64) -> str\npub fn std.Gen.repeat<T>(x: T) -> std.Gen<T>"
	if got.status != "done" || len(seen) < 2 || !strings.Contains(seen[1], want) || !strings.Contains(seen[1], "Write line 2 as it must be") {
		t.Fatalf("%s\n%s\n%s", got.status, strings.Join(seen, "\n=====\n"), strings.Join(got.journal, "\n"))
	}
	if !strings.Contains(got.files, "# a\n# std.text.repeat(x, 2)\n") {
		t.Errorf("files:\n%s", got.files)
	}
	seen = nil
	t.Setenv("UNTILDONE_WITHOUT", "shown-program,mend-line")
	play(t, oneStep("Write tool.blood that prints hi", "blood run tool.blood | grep -q hi", 1, 2, script), 1)
	if len(seen) < 2 || !strings.Contains(seen[1], "CHECK STILL FAILS") || !strings.Contains(seen[1], want) {
		t.Errorf("the result of the action lacks it:\n%s", strings.Join(seen, "\n=====\n"))
	}
	seen = nil
	play(t, oneStep("Write tool.blood that prints hi", "blood run tool.blood | grep -q hi", 2, 1, script), 1) // and a new attempt begins with it
	if len(seen) < 2 || !strings.Contains(seen[1], "Now it fails:") || !strings.Contains(seen[1], want) {
		t.Errorf("the briefing of the next attempt lacks it:\n%s", strings.Join(seen, "\n=====\n"))
	}
	seen = nil
	t.Setenv("UNTILDONE_WITHOUT", "shown-program,looked-up")
	play(t, oneStep("Write tool.blood that prints hi", "blood run tool.blood | grep -q hi", 1, 2, script), 1)
	if strings.Contains(strings.Join(seen, "\n"), "The library of Blood declares") {
		t.Errorf("without the rule:\n%s", strings.Join(seen, "\n=====\n"))
	}
}

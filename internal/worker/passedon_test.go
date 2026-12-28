package worker

import (
	"fmt"
	"strings"
	"testing"
)

type told struct {
	text  string
	at    *refusal
	fixed string
	what  string
}

func (c told) try(t *testing.T) {
	t.Helper()
	want := c.fixed
	if c.what == "" {
		want = c.text
	}
	if fixed, what := asTold(c.text, c.at); fixed != want || what != c.what {
		t.Errorf("%q\n got %q (%s)\nwant %q (%s)", c.text, fixed, what, want, c.what)
	}
}

const (
	saysQuotes = "[load] rejected syntax_error: a string takes double quotes, and `${n}` works inside every one (a.blood) at a.blood:"
	saysText   = "[check] rejected type_mismatch: expected `str`, found `u64` (script.main) at a.blood:"
	saysMut    = "[check] rejected convention_mismatch: `std.text.push_u64` takes argument 1 by `mut`, but this argument is `view`; the callee writes it: write `mut` at the call (script.main) at a.blood:"
	saysParam  = "[load] rejected syntax_error: mutability goes before the parameter name: write `mut x: T` instead of `x: mut T` (a.blood) at a.blood:"
	saysKeeps  = "[check] rejected convention_mismatch: takes argument 2 by `move`, but this argument is `view`; the callee keeps this argument: write `move` on it, or `.clone()` it (script.main) at a.blood:"
	saysFails  = "[check] rejected unhandled_failure: `std.Overflow` is not handled here — add `std.Overflow` to this function's `fails { ... }` clause (`fails { std.Overflow }` where it has none), or handle it with `try { ... } catch { std.Overflow { .. } => ... }` (script.double) at a.blood:"
	saysRaises = "[check] rejected unhandled_failure: `script.double` raises `std.Overflow`, which is not handled here — write `try ...`, or handle them with `catch` (script.main) at a.blood:"
	saysCatch  = "[check] rejected non_exhaustive_match: this `catch` does not cover every case of `std.Overflow` — handle the remaining cases, or add `_ => ?` to pass them on (script.main) at a.blood:"
)

// TestMoreOfWhatTheCompilerSaysExactly: each of these was a question to the model of 6 to 50 seconds, with an answer that a
// program can write. The texts are those of Blood 0.0.25, and each case was run through that compiler by hand.
func TestMoreOfWhatTheCompilerSaysExactly(t *testing.T) {
	for _, c := range []told{
		{"a\nout.push('${n} items') // 'x'\n", said(2, saysQuotes+"2:10"), "a\nout.push(\"${n} items\") // 'x'\n", "`\"` for `'` around a text (1)"},
		{"out.push('say \"hi\"')\n", said(1, saysQuotes+"1:10"), "", ""}, // the quotes inside would end it
		{"out.push('never closed)\n", said(1, saysQuotes+"1:10"), "", ""},
		{"for p in t.split(' ') {\n", said(1, saysText+"1:18 (expr 14)"), "for p in t.split(\" \") {\n", "`\"` for `'` around a text (1)"},
		{"let a: str = '\\n'\n", said(1, saysText+"1:14"), "let a: str = \"\\n\"\n", "`\"` for `'` around a text (1)"},
		{"let a: str = n\n", said(1, saysText+"1:14"), "", ""}, // a number where a text is wanted: how it becomes one is a decision
		{"    std.text.push_u64(out, n)\n", said(1, saysMut+"1:23 (expr 19)"), "    std.text.push_u64(mut out, n)\n", "`mut` at the call, on what the callee writes (1)"},
		{"    std.text.push_u64(mut out, n)\n", said(1, saysMut+"1:23"), "", ""},
		{"    std.text.push_u64(\"a\", n)\n", said(1, saysMut+"1:23"), "", ""},
		{"fn keep(all: mut Vec<str>, one: str) {\n", said(1, saysParam+"1:14"), "fn keep(mut all: Vec<str>, one: str) {\n", "`mut x: T` for `x: mut T` (1)"},
		{"fn keep(a: mut Vec<str>, b: mut str) {\n", said(1, saysParam+"1:12"), "", ""}, // which of the two is not looked for
		{"            words.push(part)\n", said(1, saysKeeps+"1:24 (expr 13)"), "            words.push(part.clone())\n", "`.clone()` on what the callee keeps (1)"},
		{"keep(names[i], other(a, b))\n", said(1, saysKeeps+"1:6"), "keep(names[i].clone(), other(a, b))\n", "`.clone()` on what the callee keeps (1)"},
		{"m.insert(key, row.name )\n", said(1, saysKeeps+"1:15"), "m.insert(key, row.name.clone() )\n", "`.clone()` on what the callee keeps (1)"},
		{"words.push(a + b)\n", said(1, saysKeeps+"1:12"), "", ""},
		{"words.push(part.clone())\n", said(1, saysKeeps+"1:12"), "", ""},
		{"words.push(part\n", said(1, saysKeeps+"1:12"), "", ""},
	} {
		c.try(t)
	}
}

// TestAFailureThatNobodyHandlesIsPassedOn: the rule passed-on. The compiler names two ways out, and a program takes the first
// one it names, for every program the same: the failure goes to the caller, and at the top the program ends with an error.
func TestAFailureThatNobodyHandlesIsPassedOn(t *testing.T) {
	double := "// fn old() {\nfn double(s: str) -> u64 {\n    let n = std.num.parse_u64(s)?\n    n * 2\n}\n"
	cases := []told{
		{double, said(3, saysFails+"3:13 (expr 1)"), strings.Replace(double, "u64 {", "u64 fails { std.Overflow } {", 1), "`std.Overflow` added to the `fails` of `fn double` (1)"},
		{"pub fn main() -> u8 fails { std.sys.IoError } { // top\n    x()?\n", said(2, saysFails+"2:5"),
			"pub fn main() -> u8 fails { std.sys.IoError } { // top\n    x()?\n", ""}, // a comment behind the head: not read
		{"pub fn main() -> u8 fails { std.sys.IoError } {\n    x()?\n", said(2, saysFails+"2:5"),
			"pub fn main() -> u8 fails { std.sys.IoError, std.Overflow } {\n    x()?\n", "`std.Overflow` added to the `fails` of `fn main` (1)"},
		{"fn a() fails {} {\n    x()?\n", said(2, saysFails+"2:5"), "fn a() fails { std.Overflow } {\n    x()?\n", "`std.Overflow` added to the `fails` of `fn a` (1)"},
		{"fn a() fails { std.Overflow } {\n    x()?\n", said(2, saysFails+"2:5"), "", ""}, // it is there: the compiler means something else
		{"fn a() needs { std.sys.Host } {\n    x()?\n", said(2, saysFails+"2:5"), "", ""}, // where `fails` goes beside `needs` is not known here
		{"fn a(\n    s: str,\n) -> u64 {\n    x()?\n", said(4, saysFails+"4:5"), "", ""},  // a head over several lines
		{"test \"a\" {\n    x()?\n", said(2, saysFails+"2:5"), "", ""},                    // no function above it
		{"        let d = double(\"2)1\")\n", said(1, saysRaises+"1:17 (expr 3)"), "        let d = double(\"2)1\")?\n", "`?` behind a call that can fail (1)"},
		{"    total = total + a.count(b[0], c) + 1\n", said(1, saysRaises+"1:21"), "    total = total + a.count(b[0], c)? + 1\n", "`?` behind a call that can fail (1)"},
		{"let d = double(\"21\")?\n", said(1, saysRaises+"1:9"), "", ""},
		{"let d = read(a).trim()\n", said(1, saysRaises+"1:9"), "", ""}, // which of the two calls fails is not said
		{"let d = double\n", said(1, saysRaises+"1:9"), "", ""},
		{"let d = double(1\n", said(1, saysRaises+"1:9"), "", ""},
		{"a\n    let n = try { p(\"}\")? } catch { std.Malformed { .. } => 0 }\nb\n", said(2, saysCatch+"2:13 (expr 14)"),
			"a\n    let n = try { p(\"}\")? } catch { std.Malformed { .. } => 0, _ => ? }\nb\n", "`_ => ?` in a `catch` that left cases out (1)"},
		{"let n = try { p()? } catch { A { .. } => 0, }\n", said(1, saysCatch+"1:9"), "let n = try { p()? } catch { A { .. } => 0, _ => ? }\n", "`_ => ?` in a `catch` that left cases out (1)"},
		{"let n = try { p()? } catch {}\n", said(1, saysCatch+"1:9"), "let n = try { p()? } catch { _ => ? }\n", "`_ => ?` in a `catch` that left cases out (1)"},
		{"    let n = try {\n        p()?\n    } catch {\n        A { .. } => 0\n        B { .. } => 1\n    }\n    n\n", said(1, saysCatch+"1:13"),
			"    let n = try {\n        p()?\n    } catch {\n        A { .. } => 0\n        B { .. } => 1\n        _ => ?\n    }\n    n\n", "`_ => ?` in a `catch` that left cases out (1)"},
		{"let n = try { p()? } catch { A { .. } => 0, _ => 1 }\n", said(1, saysCatch+"1:9"), "", ""},
		{"let n = try { p()? } catch { A { .. } => 0\n", said(1, saysCatch+"1:9"), "", ""},
		{"let n = try { p()? }\n", said(1, saysCatch+"1:9"), "", ""},
	}
	for _, c := range cases {
		c.try(t)
	}
	t.Setenv("UNTILDONE_WITHOUT", "passed-on")
	for _, c := range cases {
		told{c.text, c.at, "", ""}.try(t) // without the rule each of them is the model's
	}
	told{"words.push(part)\n", said(1, saysKeeps+"1:12"), "words.push(part.clone())\n", "`.clone()` on what the callee keeps (1)"}.try(t)
}

func TestAMainThatReturnsANumberReturnsAnExitCode(t *testing.T) {
	const says = "[check] rejected type_mismatch: expected `()`, found `u64`; this function's return type is `()` (omitting `-> T` defaults to `()`): add `-> u64` to the signature to return this value, or discard it with `let _ = ...` (a trailing `;` still returns the last expression) (%s) at a.blood:%d:%d (expr 13)"
	text := "namespace a\npub fn main() fails { std.sys.IoError } {\n    if x { return 1 }\n    n\n}\nfn half(n: u64) {\n    2\n}\n"
	for _, c := range []struct {
		name         string
		line, column int
		want         string
	}{
		{"a.main", 3, 19, strings.Replace(text, "main() fails", "main() -> u8 fails", 1)},
		{"script.main", 3, 19, strings.Replace(text, "main() fails", "main() -> u8 fails", 1)},
		{"a.main", 4, 5, text}, // no number: `n` may be left over from a call
		{"a.half", 7, 5, text}, // another function returns what it likes
	} {
		if got, what := asTold(text, said(c.line, fmt.Sprintf(says, c.name, c.line, c.column))); got != c.want {
			t.Errorf("%s:%d: %q (%s)", c.name, c.line, got, what)
		}
	}
	// the whole way, from what the check printed: the message has more than 300 characters, and the place is its end
	long := "namespace csvjson\npub fn main() fails { std.sys.IoError } {\n        if lines.len() == 0 { std.sys.Stdio.eprintln(\"no csv\"); return 1 }\n}\n"
	at := refusedAt("exit 1\n" + strings.ReplaceAll(fmt.Sprintf(says, "csvjson.main", 3, 72), "a.blood", "main.blood") + "\n")
	if got, what := asTold(long, at); !strings.Contains(got, "main() -> u8 fails") {
		t.Errorf("a long message: %q (%s) from %+v", got, what, at)
	}
	typed := strings.Replace(text, "main() fails", "main() -> u64 fails", 1)
	if got, what := asTold(typed, said(3, fmt.Sprintf(says, "a.main", 3, 19))); got != typed {
		t.Errorf("a type that is there stays: %q (%s)", got, what)
	}
}

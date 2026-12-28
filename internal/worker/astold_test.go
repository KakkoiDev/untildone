package worker

import (
	"strings"
	"testing"
)

func said(line int, words string) *refusal { return &refusal{file: "a.blood", line: line, says: words} }

func TestWhatTheCompilerSaysExactlyIsWritten(t *testing.T) {
	for _, c := range []struct {
		text  string
		at    *refusal
		fixed string
		what  string
	}{
		{"let mut a = 1\n    let mut b = \"let mut c\" // let mut d\nlet mutable = 2\n", said(1, "[load] rejected old_syntax: `let mut` was removed; write `let` instead (locals are mutable until borrowed) (a.blood) at a.blood:1:1"),
			"let a = 1\n    let b = \"let mut c\" // let mut d\nlet mutable = 2\n", "`let` for `let mut` (2)"},
		{"let v = Vec::new()\nlet s = std::text::show(\"a::b\")\nlet t = v.collect::<u64>()\n", said(1, "[load] rejected syntax_error: a path uses dots: `Vec.new` (a.blood) at a.blood:1:12"),
			"let v = Vec.new()\nlet s = std.text.show(\"a::b\")\nlet t = v.collect::<u64>()\n", "`.` for `::` (3)"},
		{"let n = v.len() as u64\nlet m = (a + b) as i64 + c[0] as u8 // x as y\nlet has = 1\n", said(1, "[load] rejected syntax_error: Blood has no `as` cast operator; use `.to_u64()` instead (a.blood) at a.blood:1:17"),
			"let n = v.len().to_u64()\nlet m = (a + b).to_i64() + c[0].to_u8() // x as y\nlet has = 1\n", "`.to_TYPE()` for `as TYPE` (3)"},
		{"f(&v)\nif a && b { g(&mut w) }\n", said(2, "[load] rejected syntax_error: Blood has no `&`: pass `w`; a call borrows it unless you write `mut` or `move` (a.blood) at a.blood:2:15"),
			"f(&v)\nif a && b { g(mut w) }\n", "without `&` (1)"},
		{"let a = 1\nlet n = v.len().to_u64() + w.to_u64()\n", said(2, "[check] rejected dot_call: no method `.to_u64` on `u64` (script.main) at a.blood:2:9 (expr 5)\nhint: read a number"),
			"let a = 1\nlet n = v.len() + w.to_u64()\n", "without `.to_u64()` on a `u64` (1)"},
		{"out.push_str(a)\nout.push_str(b) // out.push_str(c)\n", said(2, "[check] rejected dot_call: no method `.push_str` on `str` (script.main) at a.blood:2:5 (expr 3)\nhint: on `str` use `s.push(more)` (mutating `mut s: str`); `b.push_str(more)` is for `std.bytes.Bytes`"),
			"out.push_str(a)\nout.push(b) // out.push_str(c)\n", "`.push(` for `.push_str(` on a text (1)"},
	} {
		if fixed, what := asTold(c.text, c.at); fixed != c.fixed || what != c.what {
			t.Errorf("%q\n got %q (%s)\nwant %q (%s)", c.text, fixed, what, c.fixed, c.what)
		}
	}
	for _, c := range []*refusal{
		said(1, "[check] rejected type_mismatch: expected `u64`, found `str` (script.main) at a.blood:1:5"), // that takes a decision
		said(1, "[load] rejected syntax_error: Blood has no macros: every string interpolates, `\"n is ${n}\"` (a.blood) at a.blood:1:5"),
		said(1, "[load] rejected syntax_error: a path uses dots: `Vec.new` (a.blood) at a.blood:1:5"),   // and there is none in the code
		said(1, "[check] rejected dot_call: no method `.to_u64` on `str` (script.main) at a.blood:1:5"), // a str has to be read as a number: a decision
	} {
		if fixed, what := asTold("let a = \"b::c\" + d\n", c); what != "" || fixed != "let a = \"b::c\" + d\n" {
			t.Errorf("%s: %q (%s)", c.says, fixed, what)
		}
	}
}

// toldBlood is a stand-in for `blood` that refuses `let mut`, then `::`, with the words of the compiler, and else runs the file as a shell script.
func toldBlood(t *testing.T) {
	t.Helper()
	fakeBloodScript(t, "#!/bin/sh\n"+
		"if [ \"$1\" = guide ]; then echo 'Blood guide'; exit 0; fi\n"+
		"if [ \"$1\" = run ]; then\n"+
		"  [ -f \"$2\" ] || exit 2\n"+
		"  at=$(grep -n 'let mut' \"$2\" | head -1 | cut -d: -f1)\n"+
		"  if [ -n \"$at\" ]; then echo \"[load] rejected old_syntax: \\`let mut\\` was removed; write \\`let\\` instead ($2) at $2:$at:1\" >&2; exit 1; fi\n"+
		"  at=$(grep -n '::' \"$2\" | head -1 | cut -d: -f1)\n"+
		"  if [ -n \"$at\" ]; then echo \"[load] rejected syntax_error: a path uses dots: \\`a.b\\` ($2) at $2:$at:1\" >&2; exit 1; fi\n"+
		"  if grep -q 'wrong' \"$2\"; then echo \"[check] rejected type_mismatch: expected \\`u64\\` ($2) at $2:1:1\" >&2; exit 1; fi\n"+
		"  echo hi\n"+
		"fi\n")
}

func TestTheHarnessWritesWhatTheCompilerSaysAndTheModelIsNotAsked(t *testing.T) {
	toldBlood(t)
	t.Setenv("UNTILDONE_WITHOUT", "mend-line")
	got := play(t, oneStep("Write tool.blood that prints hi", "blood run tool.blood | grep -q hi", 1, 4, func(n int, q *asked) answer {
		return answer{text: "```\n# let mut a\n# let mut b = c::d\n# e::f\n```"}
	}), 1)
	journal := strings.Join(got.journal, "\n")
	if got.status != "done" || !strings.Contains(got.files, "# let a\n# let b = c.d\n# e.f\n") || !strings.Contains(got.state, `"turns": 1`) {
		t.Fatalf("status %s\n%s\n%s", got.status, got.files, journal)
	}
	for _, want := range []string{`"event": "as_told"`, "`let` for `let mut` (2)", "`.` for `::` (2)"} {
		if !strings.Contains(journal, want) {
			t.Errorf("the journal lacks %s:\n%s", want, journal)
		}
	}
}

func TestTheModelIsToldWhatWasWrittenForItAndWhatIsLeft(t *testing.T) {
	toldBlood(t)
	t.Setenv("UNTILDONE_WITHOUT", "mend-line")
	var second string
	got := play(t, oneStep("Write tool.blood that prints hi", "blood run tool.blood | grep -q hi", 1, 2, func(n int, q *asked) answer {
		if n == 1 {
			second = strings.Join(texts(q), "\n")
		}
		return answer{text: "```\n# wrong\n# let mut a\n```"}
	}), 1)
	for _, want := range []string{"its compiler said exactly how to write it. That was done: `let` for `let mut` (1)", "rejected type_mismatch"} {
		if !strings.Contains(second, want) {
			t.Errorf("the second request lacks %q:\n%s", want, second)
		}
	}
	if strings.Contains(strings.Join(got.journal, "\n"), `"check": true`) {
		t.Errorf("what takes a decision is not written by the harness:\n%s", strings.Join(got.journal, "\n"))
	}
}

func TestWithoutTheRuleNothingIsWrittenForTheModel(t *testing.T) {
	toldBlood(t)
	t.Setenv("UNTILDONE_WITHOUT", "mend-line,as-told")
	got := play(t, oneStep("Write tool.blood that prints hi", "blood run tool.blood | grep -q hi", 1, 1, func(n int, q *asked) answer {
		return answer{text: "```\n# let mut a\n```"}
	}), 1)
	if got.status == "done" || strings.Contains(strings.Join(got.journal, "\n"), "as_told") {
		t.Errorf("status %s\n%s", got.status, strings.Join(got.journal, "\n"))
	}
}

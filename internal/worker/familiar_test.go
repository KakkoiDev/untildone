package worker

import (
	"strings"
	"testing"
)

func TestCallsOfOtherLanguagesAreWrittenAsBloodDoes(t *testing.T) {
	const slice, three = "[check] rejected dot_call: no method `.slice` on `str` (script.main) at a.blood:1:9", "[check] rejected argument_arity_mismatch: expected 2 arguments, got 3: match the signature (script.main) at a.blood:1:9"
	for _, c := range []struct{ says, line, want string }{
		{slice, "out.push(line.slice(2, line.len()))", "out.push(line[2..line.len()])"},
		{slice, "let name = parts[j].slice(1, parts[j].len())", "let name = parts[j][1..parts[j].len()]"},
		{slice, "let a = x.slice(4..x.len())", "let a = x[4..x.len()]"},
		{slice, "let a = x.slice(m + 2)", "let a = x[m + 2..x.len()]"},
		{slice, "let a = x.slice(-2)", ""},       // from the end: not the same thing
		{slice, "let a = x.trim().slice(2)", ""}, // the length of what?
		{slice, "let a = x.slice(f(1, 2), \"),\".len())", "let a = x[f(1, 2)..\"),\".len()]"},
		{three, `let j = text.find("**", i + 2)`, `let j = text.find_from("**", i + 2)`},
		{three, `if line.starts_with("{{", i) {`, `if line[i..line.len()].starts_with("{{") {`},
		{three, `let j = text.find("a, b")`, ""},
		{three, `s.insert(name, num)`, ""},
	} {
		now, what := inBloodWords("fn main() {}", c.line, c.says)
		if c.want == "" && what != "" || c.want != "" && now != c.want {
			t.Errorf("%s\n got %s (%s)\nwant %s", c.line, now, what, c.want)
		}
	}
	if _, what := inBloodWords("fn find(a: str, b: str)", `x.find("a", 1)`, three); what != "" {
		t.Error("a function of the program itself was changed")
	}
}

func TestTheWaysOfBloodAreShown(t *testing.T) {
	for _, c := range []struct{ says, line, want string }{
		{"[check] rejected dot_call: is_none (script.main) at a.blood:1:9", "if p.is_none() {", optionWay},
		{"[check] rejected dot_call: no method `.is_some` on `u64` (script.main) at a.blood:1:9", "if p.is_some() {", optionWay},
		{"[check] rejected dot_call: no method `.trim_start_matches` on `str` (script.main) at a.blood:1:9", `line.trim_start_matches("set ")`, startWay},
		{"[check] rejected argument_arity_mismatch: expected 1 argument, got 2: match", `line.trim("set ")`, startWay},
		{"[check] rejected type_mismatch: expected `u32`, found `str` (script.main)", `if c == "{" {`, charWay},
		{"[check] rejected type_mismatch: expected `u64`, found `str` (script.main)", `let n = a`, ""},
	} {
		if got := waysOf(c.says, c.line); got != c.want {
			t.Errorf("%s: %q", c.says, got)
		}
	}
}

// TestTheWaysAreRight runs what the model is told, with the real compiler.
func TestTheWaysAreRight(t *testing.T) {
	realBlood(t)
	w := &Worker{}
	for _, c := range []struct{ says, line, want string }{
		{"[check] rejected argument_arity_mismatch: expected 2 arguments, got 3: match (script.main) at a.blood:1:9", "s.insert(name, num)", "std.Set.insert<"},
		{"[check] rejected dot_call: is_none (script.main) at a.blood:1:9", "if p.is_none() {", "no Option"},
	} {
		if got := w.lookedUp(&refusal{file: "a.blood", line: 1, says: c.says}, c.line); !strings.Contains(got, c.want) {
			t.Errorf("%s\n%s", c.line, got)
		}
	}
}

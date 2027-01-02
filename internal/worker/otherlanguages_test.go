package worker

import (
	"testing"

	"github.com/KakkoiDev/untildone/internal/task"
)

// A program in a language that the harness cannot start was proven by being there, or by being compiled.
func TestAProgramOfAnotherLanguageThatIsOnlyThereOrCompiledIsNotProven(t *testing.T) {
	unproven := func(check, from string) bool {
		return Unproven(&task.Step{Text: "Write the program", Check: check, CheckFrom: from, Status: "done"})
	}
	for _, check := range []string{"test -s main.rs", "test -f main.c", "test -s App.java", "test -s app.mjs", "node --check app.cjs",
		"gcc -fsyntax-only main.c", "gcc -Wall -o app main.c", "g++ -c main.cpp", "clang++ -std=c++17 main.cpp", "rustc --emit=metadata main.rs",
		"cargo build", "cargo check --quiet", "go build main.go", "go build ./...", "go vet ./...", "tsc --noEmit app.ts", "npx tsc --noEmit", "javac App.java",
		"shellcheck run.bash", "gofmt -l main.go > /dev/null", "test -f main.c && gcc -c main.c"} {
		for _, from := range []string{"user", "model"} {
			if !unproven(check, from) {
				t.Errorf("proof (%s): %s", from, check)
			}
		}
	}
	for _, check := range []string{"go run main.go", "go run .", "cargo run", "gcc -o app main.c && ./app", "deno run app.ts"} {
		if !unproven(check, "model") {
			t.Errorf("the model's proof: %s", check)
		}
		if unproven(check, "user") {
			t.Errorf("the person's check is no proof: %s", check)
		}
	}
	// A look for words in the text of a program was a proof when the person had written it. In a TASK.md nobody can tell whether a person or `plan` did
	// (P1171), so there it is none any more; given with --check it was typed, and is the person's decision.
	words := &task.Step{Text: "Write the program", Check: "grep -q 'fn main' main.rs", CheckFrom: "user", Status: "done"}
	if !Unproven(words) {
		t.Error("words in the text of a program, in a task file, are a proof")
	}
	if words.Typed = true; Unproven(words) {
		t.Error("the person typed the check, and it is no proof")
	}
	if !unproven(words.Check, "model") {
		t.Error("the model's proof: words in the text of a program")
	}
	for _, check := range []string{"go test ./...", "cargo test", "go build ./... && go test ./...", "gcc -o t test_calc.c calc.c && ./t",
		"go run main.go | grep -q 42", "gcc -o app main.c && ./app | grep -q 42", "make test", "test -s notes.txt"} {
		for _, from := range []string{"user", "model"} {
			if unproven(check, from) {
				t.Errorf("no proof (%s): %s", from, check)
			}
		}
	}
}

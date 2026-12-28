package worker

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// The rule shown-test: what shown-program is for a program, for its tests. The guide of Blood says in one line that there are test
// blocks. A 40B model that had written the right function then wrote six files of tests for it, and none compiled: a call that can
// fail needs its `?` in a test too, and a file can only be read inside a `provide`. So a step whose check runs the tests is shown
// two tests that do both. They are run once before they are shown, as the program is.
const (
	exampleTested = `namespace shop

pub fn count(text: str) -> str fails { std.Malformed } {
    let n: u64 = 0
    for line in text.lines() {
        for part in line.split(" ") { if !part.trim().is_empty() { n = n + 1 } }
    }
    "${n}"
}

pub fn main() -> u8 { 0 }
`
	exampleTests = `namespace shop

test "a small text" {
    assert count("a b\nc")? == "3"
}

test "the files of the example" {
    provide { std.sys.Host } {
        let text = std.sys.Fs.read_text("data/words.txt")?
        let right = std.sys.Fs.read_text("data/count.txt")?
        assert count(text)?.trim() == right.trim()
    }
}
`
	shownTests = "HOW TESTS ARE WRITTEN IN BLOOD (an example, not your task). `count` is a function of another file of the same namespace: " +
		"`pub fn count(text: str) -> str fails { std.Malformed }`. A test calls functions; it does not start the program. A call that can fail has a `?` behind it.\n" +
		"```blood\n" + exampleTests + "```"
)

// testExample is what a step that writes tests in Blood is shown, "" for any other.
func (w *Worker) testExample(check string) string {
	if !strings.Contains(check, "blood test") || ruleOff("shown-test") || !w.hasBlood() {
		return ""
	}
	if w.testsRun == nil {
		good := exampleTestsRun()
		w.testsRun = &good
	}
	if !*w.testsRun {
		return ""
	}
	return shownTests
}

func exampleTestsRun() bool {
	folder, err := os.MkdirTemp("", "untildone-blood-")
	if err != nil {
		return false
	}
	defer os.RemoveAll(folder)
	if os.Mkdir(filepath.Join(folder, "data"), 0o777) != nil {
		return false
	}
	for name, text := range map[string]string{"main.blood": exampleTested, "shop_tests.blood": exampleTests, "data/words.txt": "a b\nc\n", "data/count.txt": "3\n",
		"package.blood": "Package {\n    name: \"shop\"\n    version: \"0.1.0\"\n    entry: \"shop.main\"\n}\n"} {
		if os.WriteFile(filepath.Join(folder, name), []byte(text), 0o666) != nil {
			return false
		}
	}
	limit, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	run := exec.CommandContext(limit, "blood", "test")
	run.Dir = folder
	out, err := run.CombinedOutput()
	return err == nil && strings.Contains(string(out), "passed=2 failed=0")
}

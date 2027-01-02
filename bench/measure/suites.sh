#!/bin/bash
# suites.sh: every test suite of untildone, side by side; what failed once is tried again alone.
cd "${1:-/Users/kakkoidev/Code/untildone}" || exit 1
S=$(mktemp -d); echo "$S" > ~/.local/share/untildone-bench/suite-dir
export PATH=$HOME/.blood/bin:$HOME/.local/share/untildone-bench/venv/bin:$PATH
go build -o "$S/ud" ./cmd/untildone && go build -ldflags "-X github.com/KakkoiDev/untildone/internal/cli.forTests=yes" -o "$S/udt" ./cmd/untildone || exit 1
go vet ./... && gofmt -l internal tui cmd
tests/gotest.sh go test -race github.com/KakkoiDev/untildone/internal/worker > "$S/worker.txt" 2>&1 &
go test -race -p 3 $(go list ./internal/... ./tui/... | grep -v 'internal/llm\|internal/worker\|tui/e2e') -count=1 > "$S/others.txt" 2>&1 &
go test -race -p 1 ./internal/llm ./tui/e2e -count=1 > "$S/llm.txt" 2>&1 &
(cd tests/spec; UNTILDONE_BIN=$S/ud UNTILDONE_TEST_BIN=$S/udt JOBS=6 python3 run.py > "$S/spec.txt" 2>&1) &
JOBS=4 UNTILDONE_BIN=$S/udt python3 tests/run.py failures > "$S/old.txt" 2>&1 &
JOBS=4 UNTILDONE_BIN=$S/udt python3 tests/fuzz.py > "$S/fuzz.txt" 2>&1 &
wait
grep -E "^FAIL|AssertionError" "$S/old.txt" | cut -c1-300; echo "older outside tests: $(grep -c "^ok" "$S/old.txt") classes ok, $(grep -c "^FAIL " "$S/old.txt") failed"
for f in worker others llm; do grep -E '^(FAIL|panic)|--- FAIL|_test.go' "$S/$f.txt" | cut -c1-500 | head -30; done
grep -E '^FAIL|passed,|without a test' "$S/spec.txt" | cut -c1-300; tail -1 "$S/fuzz.txt" | cut -c1-300
echo "== again, alone"
grep -E '^FAIL: ' "$S/spec.txt" | grep -oE '\(test_[^)]*\)' | tr -d '()' | sort -u | while read -r t; do
  (cd tests/spec; UNTILDONE_BIN=$S/ud UNTILDONE_TEST_BIN=$S/udt python3 -m unittest "$t" > "$S/alone.txt" 2>&1 && echo "ok alone: $t" || { echo "STILL FAILS: $t"; grep -vE '^-+$' "$S/alone.txt" | tail -12 | cut -c1-500; })
done
echo "== end"

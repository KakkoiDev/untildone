#!/usr/bin/env bash
# tests/annotate.sh TITLE COMMAND ...: run it; when it fails, GitHub shows the end of its output on the page of the commit, without a login.
title=$1
shift
[ "$1 $2" = "go test" ] && set -- tests/gotest.sh "$@"
out=$(mktemp)
"$@" 2>&1 | tee "$out"
code=${PIPESTATUS[0]}
if [ "$code" -ne 0 ] && [ -n "$GITHUB_ACTIONS" ]; then
  # what failed comes first, then the end
  text=$( (grep -A3 -E '^(--- FAIL|FAIL|panic:|# )|_test\.go:[0-9]+:|\.go:[0-9]+:[0-9]+:' "$out" | head -60; echo ...; tail -c 2500 "$out") | awk '{ gsub("%", "%25"); gsub("\r", ""); printf "%s%%0A", $0 }')
  echo "::error title=$title::$text"
fi
rm -f "$out"
exit "$code"

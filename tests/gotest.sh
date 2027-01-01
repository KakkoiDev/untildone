#!/usr/bin/env bash
# tests/gotest.sh go test FLAGS PACKAGES: the same, but the tests of internal/worker run in PARTS parts side by side (4). They mostly wait,
# and one after the other they took 8 minutes, on a slow machine more than the 10 that Go allows a package. Every test runs in exactly one part.
set -u
flags=() packages=() heavy=""
for arg in "${@:3}"; do
  case $arg in
    -*) flags+=("$arg") ;;
    */internal/worker) heavy=$arg ;;
    *) packages+=("$arg") ;;
  esac
done
parts=${PARTS:-4} dir=$(mktemp -d) running=() code=0
trap 'rm -rf "$dir"' EXIT
# the parts come after the others: beside them, a slow machine was too busy for the tests that measure time
if [ ${#packages[@]} -gt 0 ]; then
  go test ${flags[@]+"${flags[@]}"} "${packages[@]}" || code=1
fi
if [ -n "$heavy" ]; then
  go test ${flags[@]+"${flags[@]}"} -c -o "$dir/worker.test" "$heavy" || exit 1
  (cd internal/worker && "$dir/worker.test" -test.list '.*') | grep -E '^(Test|Fuzz|Example)' > "$dir/names"
  [ -s "$dir/names" ] || { echo "FAIL no tests were found in $heavy"; exit 1; }
  for ((n = 0; n < parts; n++)); do
    names=$(awk -v n=$n -v parts="$parts" 'NR % parts == n' "$dir/names" | paste -sd '|' -)
    [ -n "$names" ] || continue
    (cd internal/worker && "$dir/worker.test" -test.timeout 20m -test.run "^($names)\$" > "$dir/part-$n" 2>&1) &
    running[$n]=$!
  done
fi
for n in ${running[@]+"${!running[@]}"}; do
  if wait "${running[$n]}"; then
    echo "ok  	$heavy, part $((n + 1)) of $parts"
  else
    code=1
    cat "$dir/part-$n"
    echo "FAIL	$heavy, part $((n + 1)) of $parts"
  fi
done
exit $code

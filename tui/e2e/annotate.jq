# `go test -json` to one ::error:: line per failing test, for GitHub: annotations can be read without a login, logs cannot.
# Usage: jq -rRn -f annotate.jq < test.json
def escaped: gsub("%"; "%25") | gsub("\r"; "%0D") | gsub("\n"; "%0A");
def property: escaped | gsub(":"; "%3A") | gsub(","; "%2C");
[inputs | fromjson? // empty] as $rows
| ($rows | map(select(.Action == "fail" and .Test) | [.Package, .Test])) as $failed
| ($rows | map(select(.Action == "output")) | group_by([.Package, .Test])[]
   | {key: [.[0].Package, .[0].Test], text: (map(.Output) | join(""))}
   | select((.key as $k | $failed | index([$k])) or (.key[1] == null and (.text | test("panic:|DATA RACE|build failed|setup failed|timed out"))))
   | "::error title=\(.key[1] // .key[0] | property)::\(.text[-3500:] | escaped)"),
  ($rows | map(select(.Action == "build-output")) | group_by(.ImportPath)[]
   | "::error title=build \(.[0].ImportPath | property)::\(map(.Output) | join("") | .[-3500:] | escaped)")

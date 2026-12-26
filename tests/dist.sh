#!/bin/sh
# The files of a release, in dist/: tests/dist.sh. The same commit and the same Go give the same bytes. It publishes nothing.
set -eu
cd "$(dirname "$0")/.."
export CGO_ENABLED=0 GOFLAGS=-trimpath LC_ALL=C
[ -z "$(git status --porcelain)" ] || { echo "there are changes that are not committed" >&2; exit 1; }
version=$(sed -n 's/^const Version = "\(.*\)"$/\1/p' internal/cli/version.go)
[ -n "$version" ] || { echo "no version in internal/cli/version.go" >&2; exit 1; }
rm -rf dist
mkdir dist
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# The licenses of everything that is linked into the program, and of Go itself.
notices="$work/THIRD_PARTY_LICENSES"
{
	echo "untildone contains the following software."
	for platform in darwin/arm64 linux/amd64; do
		GOOS=${platform%/*} GOARCH=${platform#*/} go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/untildone
	done | sort -u | while read -r path number folder; do
		files=$(find "$folder" -maxdepth 1 -type f \( -iname 'LICENSE*' -o -iname 'LICENCE*' -o -iname 'COPYING*' -o -iname 'NOTICE*' \) | sort)
		[ -n "$files" ] || { echo "no license found for $path" >&2; exit 1; }
		for file in $files; do printf '\n==== %s %s, %s\n\n' "$path" "$number" "$(basename "$file")"; cat "$file"; done
	done
	printf '\n==== Go %s\n\n' "$(go env GOVERSION)"
	cat "$(go env GOROOT)/LICENSE"
} > "$notices"

for platform in darwin/arm64 darwin/amd64 linux/arm64 linux/amd64; do
	name=untildone-$version-${platform%/*}-${platform#*/}
	mkdir "$work/$name"
	GOOS=${platform%/*} GOARCH=${platform#*/} go build -ldflags "-s -w -buildid=" -o "$work/$name/untildone" ./cmd/untildone
	cp LICENSE README.md "$notices" "$work/$name/"
	python3 - "$work" "$name" "$(git log -1 --format=%ct)" dist/ <<'P'
import gzip, os, sys, tarfile
work, name, when, to = sys.argv[1:]
def plain(info):
    info.uid = info.gid = 0
    info.uname = info.gname = ""
    info.mtime = int(when)
    info.mode = 0o755 if info.isdir() or info.name.endswith("/untildone") else 0o644
    return info
with open(f"{to}{name}.tar.gz", "wb") as raw, gzip.GzipFile("", "wb", 9, raw, mtime=int(when)) as packed, tarfile.open(fileobj=packed, mode="w", format=tarfile.USTAR_FORMAT) as tar:
    tar.add(os.path.join(work, name), name, filter=plain)
P
done
cd dist
if command -v sha256sum > /dev/null; then sha256sum ./*.tar.gz; else shasum -a 256 ./*.tar.gz; fi | sed 's# \./# #' > SHA256SUMS
cat SHA256SUMS

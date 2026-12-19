#!/bin/sh
# Build the Windows artefacts twice (second time from a copy of the tree in another directory) and compare hashes.
# Same code, same toolchain => same bytes. Usage: build/repro-check.sh   (frontend/dist must exist)
set -eu
cd "$(dirname "$0")/.."
export SOURCE_DATE_EPOCH=${SOURCE_DATE_EPOCH:-1700000000}
ver=${VERSION:-0.0.0-repro}
sum() { (cd dist && sha256sum "AgeDesk-$ver-windows-amd64.zip"); (cd build/bin && sha256sum agedesk.exe agedesk-cli.exe); }
rm -f dist/AgeDesk-"$ver"-windows-amd64*
PACKAGES_REQUIRED= build/windows/package-windows.sh "$ver" >/dev/null; sum > /tmp/repro-a.txt
copy=$(mktemp -d); trap 'rm -rf "$copy"' EXIT
tar --exclude=.git --exclude=node_modules --exclude=./dist --exclude=./build/bin -cf - . | tar -xf - -C "$copy"
(cd "$copy" && rm -rf dist build/bin && PACKAGES_REQUIRED= build/windows/package-windows.sh "$ver" >/dev/null && sum > /tmp/repro-b.txt)
cat /tmp/repro-a.txt
diff /tmp/repro-a.txt /tmp/repro-b.txt && echo "REPRODUCIBLE: identical hashes (built in two different directories)"

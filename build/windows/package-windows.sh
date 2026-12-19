#!/bin/sh
# Cross-build the Windows artefacts from Linux/macOS (no mingw: the GUI uses go-webview2, no CGO):
#   dist/AgeDesk-<ver>-windows-amd64.zip          portable: agedesk.exe, agedesk-cli.exe, LICENSE.txt, README.txt
#   dist/AgeDesk-<ver>-windows-amd64-setup.exe    per-user NSIS installer (only if makensis is on PATH)
# Usage: package-windows.sh VERSION       (needs wails, zip, optionally makensis; PACKAGES_REQUIRED=1 makes makensis mandatory)
# Reproducible: -trimpath, no VCS stamp, empty build id, fixed zip timestamps (docs/REPRODUCIBLE.md).
set -eu
cd "$(dirname "$0")/../.."
ver=${1:?version}
epoch=${SOURCE_DATE_EPOCH:-$(git log -1 --format=%ct 2>/dev/null || echo 1700000000)}
export SOURCE_DATE_EPOCH=$epoch GOFLAGS=-buildvcs=false CGO_ENABLED=0 GOOS=windows GOARCH=amd64
wails=${WAILS:-$(command -v wails || echo "$HOME/go/bin/wails")}
numver=${ver%%-*}          # 0.1.0-dev -> 0.1.0 (Windows version resources need N.N.N)
ld="-s -w -buildid= -X main.version=$ver"
# Optional code signing (docs/SIGNING.md): SIGN_HOOK=<script> is called with the files to sign; unset = unsigned.
sign() { [ -z "${SIGN_HOOK:-}" ] || "$SIGN_HOOK" "$@"; }
mkdir -p dist build/bin
# GUI exe through wails (manifest, icon, version resource); -s: frontend must be built already (make frontend-build).
[ -f frontend/dist/index.html ] || { echo "frontend/dist missing: run make frontend-build" >&2; exit 1; }
rm -f build/bin/agedesk.exe
"$wails" build -platform windows/amd64 -trimpath -clean -skipbindings -s -nosyncgomod -o agedesk.exe -ldflags "$ld"
go build -trimpath -ldflags "$ld" -o build/bin/agedesk-cli.exe ./cmd/agedesk-cli
sign build/bin/agedesk.exe build/bin/agedesk-cli.exe

stage=build/bin/portable/AgeDesk
rm -rf build/bin/portable; mkdir -p "$stage"
cp build/bin/agedesk.exe build/bin/agedesk-cli.exe "$stage/"
cp LICENSE "$stage/LICENSE.txt"
cat > "$stage/README.txt" <<TXT
AgeDesk $ver (portable). Run agedesk.exe; no installation, no admin rights.
agedesk-cli.exe is the command-line version (see docs/CLI.md). Keys and settings live in %AppData%\\AgeDesk.
Needs the Microsoft Edge WebView2 Runtime (already part of Windows 11 and current Windows 10).
TXT
zipf="$PWD/dist/AgeDesk-$ver-windows-amd64.zip"
rm -f "$zipf"
find build/bin/portable -exec touch -h -d "@$epoch" {} +
(cd build/bin/portable && find AgeDesk -type f | LC_ALL=C sort | zip -X -q -@ "$zipf")

if command -v makensis >/dev/null 2>&1; then
  makensis -V2 -DVERSION="$numver" -DGUI_EXE="$PWD/build/bin/agedesk.exe" -DCLI_EXE="$PWD/build/bin/agedesk-cli.exe" \
    -DLICENSE_FILE="$PWD/LICENSE" -DOUTFILE="$PWD/dist/AgeDesk-$ver-windows-amd64-setup.exe" build/windows/installer/project.nsi
  sign "dist/AgeDesk-$ver-windows-amd64-setup.exe"
else
  echo "WARNING: makensis not found: no installer built (apt install nsis)." >&2
  [ -z "${PACKAGES_REQUIRED:-}" ] || exit 1
fi
ls -l dist

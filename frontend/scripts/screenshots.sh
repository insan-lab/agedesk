#!/bin/sh
# Screenshots of the UI with the mock backend (no Wails needed), light + dark.
# Usage: scripts/screenshots.sh [outdir] [filter]   (default /tmp/agedesk-shots)
# Needs firefox (driven headless over WebDriver BiDi by scripts/shoot.mjs).
set -eu
cd "$(dirname "$0")/.."
OUT=${1:-/tmp/agedesk-shots}
FILTER=${2:-}
PORT=${PORT:-8766}
mkdir -p "$OUT"
npm run --silent build:mock >/dev/null
python3 -m http.server "$PORT" --directory dist-mock >/dev/null 2>&1 &
SRV=$!
trap 'kill $SRV' EXIT
sleep 1
JOBS=$(mktemp)
node scripts/shot-list.mjs "$OUT" "$PORT" "$FILTER" >"$JOBS"
node scripts/shoot.mjs --batch "$JOBS"
rm -f "$JOBS"

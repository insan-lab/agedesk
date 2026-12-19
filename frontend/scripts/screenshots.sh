#!/bin/sh
# Screenshots of the UI with the mock backend (no Wails needed), light + dark.
# Usage: scripts/screenshots.sh [outdir]   (default /tmp/agedesk-shots)
# Needs firefox (driven headless over WebDriver BiDi by scripts/shoot.mjs).
set -eu
cd "$(dirname "$0")/.."
OUT=${1:-/tmp/agedesk-shots}
PORT=${PORT:-8766}
mkdir -p "$OUT"
npm run --silent build:mock >/dev/null
python3 -m http.server "$PORT" --directory dist-mock >/dev/null 2>&1 &
SRV=$!
trap 'kill $SRV' EXIT
sleep 1
JOBS=$(mktemp)
{
  echo '['
  sep=''
  for spec in "home mock=full home" "home-new mock=new home" "unlock mock=locked unlock" \
    "placeholder mock=full keys" "locked-sidebar mock=locked encrypt" "setup mock=setup setup" \
    "gallery mock=full gallery" "dialog mock=full&dialog=1 gallery"; do
    set -- $spec
    for theme in light dark; do
      printf '%s{"out":"%s/%s-%s.png","url":"http://localhost:%s/?%s&theme=%s#/%s"}\n' \
        "$sep" "$OUT" "$1" "$theme" "$PORT" "$2" "$theme" "$3"
      sep=','
    done
  done
  echo ']'
} >"$JOBS"
node scripts/shoot.mjs --batch "$JOBS"
rm -f "$JOBS"

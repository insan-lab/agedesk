#!/bin/sh
# Runs scripted checks against the mock build; fails if any check is false.
set -eu
cd "$(dirname "$0")/.."
PORT=${PORT:-8767}
npm run --silent build:mock >/dev/null
python3 -m http.server "$PORT" --directory dist-mock >/dev/null 2>&1 &
SRV=$!
trap 'kill $SRV' EXIT
sleep 1
JOBS=$(mktemp)
node -e '
const fs = require("fs");
const js = fs.readFileSync("scripts/checks/dialog-a11y.js", "utf8");
fs.writeFileSync(process.argv[1], JSON.stringify([{ out: "/tmp/agedesk-a11y.png", url: "http://localhost:" + process.argv[2] + "/?mock=full&dialog=1#/gallery", before: js }]));
' "$JOBS" "$PORT"
OUT=$(SHOOT_TITLE=1 node scripts/shoot.mjs --batch "$JOBS")
rm -f "$JOBS"
echo "$OUT"
echo "$OUT" | grep -q '=false' && exit 1
echo "$OUT" | grep -q 'autofocus=true' || exit 1

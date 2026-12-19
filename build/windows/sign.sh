#!/bin/sh
# Authenticode-sign the given files with osslsigncode (Linux runner). Called through SIGN_HOOK (docs/SIGNING.md).
# Env: WIN_SIGN_PFX (path to the .pfx), WIN_SIGN_PASSWORD, optional WIN_SIGN_TIMESTAMP (RFC 3161 URL).
set -eu
: "${WIN_SIGN_PFX:?}" "${WIN_SIGN_PASSWORD:?}"
ts=${WIN_SIGN_TIMESTAMP:-http://timestamp.digicert.com}
for f in "$@"; do
  osslsigncode sign -pkcs12 "$WIN_SIGN_PFX" -pass "$WIN_SIGN_PASSWORD" -n AgeDesk -h sha256 -ts "$ts" -in "$f" -out "$f.signed"
  mv "$f.signed" "$f"
done

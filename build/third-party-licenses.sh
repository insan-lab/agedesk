#!/bin/bash
# Regenerates THIRD_PARTY_LICENSES from the module cache (no network): every Go module
# linked into agedesk / agedesk-cli on Linux or Windows, plus the bundled frontend packages.
# Needs `cd frontend && npm ci` done. Run from the repo root.
set -euo pipefail
out=THIRD_PARTY_LICENSES
{
echo "AgeDesk bundles the following third-party software. Each licence text is reproduced as shipped by its project."
echo "Also bundled: the Go standard library and runtime (BSD-3-Clause, https://go.dev/LICENSE) and the BIP-39 English word list"
echo "(MIT, https://github.com/bitcoin/bips, embedded as internal/passgen/wordlist_bip39.txt, same list as age v1.4.0)."
for os in linux windows; do
  GOOS=$os GOFLAGS=-mod=mod go list -deps -tags webkit2_41 -f '{{if .Module}}{{.Module.Path}} {{.Module.Version}} {{.Module.Dir}}{{end}}' . ./cmd/agedesk-cli
done | sort -u | grep -v '^github.com/rafidalhaque/agedesk ' | while read -r p v d; do
  f=$(ls "$d" | grep -iE '^(licen[sc]e|copying|unlicense)' | head -1)
  printf '\n================================================================================\nGo module %s %s\n================================================================================\n' "$p" "$v"
  cat "$d/$f"
done
for pkg in svelte @fontsource/inter @fontsource/jetbrains-mono; do
  d=frontend/node_modules/$pkg
  f=$(ls "$d" | grep -iE '^licen[sc]e' | head -1)
  v=$(sed -n 's/.*"version": "\(.*\)",/\1/p' "$d/package.json" | head -1)
  printf '\n================================================================================\nnpm package %s %s (bundled into the app)\n================================================================================\n' "$pkg" "$v"
  cat "$d/$f"
done
} > "$out"
echo "wrote $out"

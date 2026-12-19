#!/bin/sh
# Build the Linux packages from build/bin/agedesk (make build-linux first):
#   dist/agedesk_<ver>_amd64.deb              via nfpm
#   dist/AgeDesk-<ver>-x86_64.AppImage        via appimagetool (skipped with a warning if missing)
# Usage: package-linux.sh VERSION      (VERSION like 0.1.0 or 0.1.0-dev)
set -eu
cd "$(dirname "$0")/../.."
ver=${1:?version}
[ -x build/bin/agedesk ] || { echo "build/bin/agedesk missing: run make build-linux" >&2; exit 1; }
mkdir -p dist
rm -rf build/appimage

# ---- .deb ----
nfpm=${NFPM:-$(command -v nfpm || echo "$HOME/go/bin/nfpm")}
if [ -x "$nfpm" ]; then
  VERSION=$(echo "$ver" | tr - '~') ARCH=amd64 "$nfpm" package -f build/linux/nfpm.yaml -p deb -t "dist/agedesk_$(echo "$ver" | tr - '~')_amd64.deb"
else
  echo "WARNING: nfpm not found (go install github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.41.3): no .deb built" >&2
  [ -z "${PACKAGES_REQUIRED:-}" ] || exit 1
fi

# ---- AppImage ----
# The AppDir uses the host's GTK3 + webkit2gtk-4.1 (AppRun checks for them):
# bundling webkit2gtk is not practical (its helper processes and sandbox paths
# are compiled in), see docs/PACKAGING.md.
app=build/appimage/AgeDesk.AppDir
mkdir -p "$app/usr/bin" "$app/usr/share/applications" "$app/usr/share/mime/packages" "$app/usr/share/icons/hicolor/256x256/apps"
install -m 755 build/bin/agedesk "$app/usr/bin/agedesk"
cp build/linux/agedesk.desktop "$app/agedesk.desktop"
cp "$app/agedesk.desktop" "$app/usr/share/applications/agedesk.desktop"
cp build/linux/agedesk.xml "$app/usr/share/mime/packages/agedesk.xml"
cp build/linux/icons/agedesk-256.png "$app/agedesk.png"
cp build/linux/icons/agedesk-256.png "$app/usr/share/icons/hicolor/256x256/apps/agedesk.png"
ln -sf agedesk.png "$app/.DirIcon"
cp build/linux/AppRun "$app/AppRun"
chmod 755 "$app/AppRun"

tool=${APPIMAGETOOL:-$(command -v appimagetool || true)}
if [ -n "$tool" ] && [ -x "$tool" ]; then
  # --appimage-extract-and-run: works where FUSE is missing (CI, containers).
  ARCH=x86_64 "$tool" --appimage-extract-and-run "$app" "dist/AgeDesk-$ver-x86_64.AppImage" 2>/dev/null \
    || ARCH=x86_64 "$tool" "$app" "dist/AgeDesk-$ver-x86_64.AppImage"
else
  echo "WARNING: appimagetool not found: AppDir left at $app, no .AppImage built." >&2
  echo "         Get appimagetool from https://github.com/AppImage/appimagetool/releases and set APPIMAGETOOL=…" >&2
  [ -z "${PACKAGES_REQUIRED:-}" ] || exit 1
fi
ls -l dist

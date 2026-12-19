#!/bin/sh
# Per-user desktop integration for AgeDesk on Linux (no root needed):
# .age file type + icon, launcher with "Encrypt…/Decrypt…" actions, Nautilus
# scripts ("Encrypt with AgeDesk" / "Decrypt with AgeDesk") and Dolphin menus.
#
#   ./install-user.sh [--bin /path/to/agedesk]     install (copies the binary to ~/.local/bin)
#   ./install-user.sh --uninstall                  remove everything this script installed
#
# Everything goes under $XDG_DATA_HOME (default ~/.local/share). Your keys,
# contacts and settings (~/.config/AgeDesk) are never touched.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
data=${XDG_DATA_HOME:-$HOME/.local/share}
bindir=$HOME/.local/bin
bin=
uninstall=0
while [ $# -gt 0 ]; do
  case $1 in
    --bin) bin=$2; shift ;;
    --uninstall) uninstall=1 ;;
    -h|--help) sed -n '2,9p' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "unknown option: $1" >&2; exit 2 ;;
  esac
  shift
done

refresh() {
  command -v update-mime-database >/dev/null && update-mime-database "$data/mime" >/dev/null 2>&1 || true
  command -v update-desktop-database >/dev/null && update-desktop-database "$data/applications" >/dev/null 2>&1 || true
  command -v gtk-update-icon-cache >/dev/null && gtk-update-icon-cache -q -t "$data/icons/hicolor" >/dev/null 2>&1 || true
  command -v kbuildsycoca6 >/dev/null && kbuildsycoca6 >/dev/null 2>&1 || true
  command -v kbuildsycoca5 >/dev/null && kbuildsycoca5 >/dev/null 2>&1 || true
}

if [ "$uninstall" = 1 ]; then
  rm -f "$data/applications/agedesk.desktop" "$data/mime/packages/agedesk.xml" \
        "$data/nautilus/scripts/Encrypt with AgeDesk" "$data/nautilus/scripts/Decrypt with AgeDesk" \
        "$data/kio/servicemenus/agedesk-encrypt.desktop" "$data/kio/servicemenus/agedesk-decrypt.desktop" \
        "$data/icons/hicolor/scalable/apps/agedesk.svg" "$bindir/agedesk"
  for s in 16 24 32 48 64 128 256 512; do rm -f "$data/icons/hicolor/${s}x${s}/apps/agedesk.png"; done
  refresh
  echo "AgeDesk integration removed. Your keys and settings were left alone."
  exit 0
fi

# Find the program: --bin, next to this script, or on PATH.
[ -n "$bin" ] || { [ -x "$here/agedesk" ] && bin=$here/agedesk; } || bin=$(command -v agedesk || true)
[ -n "$bin" ] && [ -x "$bin" ] || { echo "agedesk binary not found: pass --bin /path/to/agedesk" >&2; exit 1; }
mkdir -p "$bindir"
if [ "$(readlink -f "$bin")" != "$(readlink -f "$bindir/agedesk" 2>/dev/null || echo x)" ]; then
  install -m 755 "$bin" "$bindir/agedesk.new" && mv -f "$bindir/agedesk.new" "$bindir/agedesk"
fi
exe=$bindir/agedesk
# File managers may not have ~/.local/bin on PATH: write the absolute path.
esc=$(printf '%s' "$exe" | sed 's/[&|\\]/\\&/g')

mkdir -p "$data/applications" "$data/mime/packages" "$data/nautilus/scripts" "$data/kio/servicemenus"
sed "s|^Exec=agedesk |Exec=$esc |" "$here/agedesk.desktop" > "$data/applications/agedesk.desktop"
install -m 644 "$here/agedesk.xml" "$data/mime/packages/agedesk.xml"
for k in encrypt decrypt; do
  name="$(echo "$k" | sed 's/^./\U&/') with AgeDesk"
  sed "s|exec agedesk |exec \"$esc\" |" "$here/nautilus/$k" > "$data/nautilus/scripts/$name"
  chmod 755 "$data/nautilus/scripts/$name"
  sed "s|^Exec=agedesk |Exec=$esc |" "$here/dolphin/agedesk-$k.desktop" > "$data/kio/servicemenus/agedesk-$k.desktop"
  chmod 755 "$data/kio/servicemenus/agedesk-$k.desktop" # KDE only runs service menus it can execute
done
for s in 16 24 32 48 64 128 256 512; do
  mkdir -p "$data/icons/hicolor/${s}x${s}/apps"
  install -m 644 "$here/icons/agedesk-$s.png" "$data/icons/hicolor/${s}x${s}/apps/agedesk.png"
done
mkdir -p "$data/icons/hicolor/scalable/apps"
install -m 644 "$here/icons/agedesk.svg" "$data/icons/hicolor/scalable/apps/agedesk.svg"
refresh
echo "AgeDesk installed for $USER: $exe"
echo "Right-click a file in Files (Nautilus): Scripts > Encrypt with AgeDesk. Dolphin: right-click > Encrypt with AgeDesk."
echo "Remove with: $0 --uninstall"

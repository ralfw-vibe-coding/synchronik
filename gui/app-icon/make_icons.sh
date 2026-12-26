#!/usr/bin/env bash
# Generates the icons in gui/icons/ from the SVG source (macOS: sips, iconutil).
# The PNGs are committed, so building the app needs no image tools.
#   appicon.png        1024 px app icon with the margin macOS icons have (Dock, Finder)
#   Synchronik.icns    app icon for the macOS bundle
#   tray-template.png  menu bar icon: black on transparent, macOS tints it (light/dark)
#   tray.png           notification area icon (Windows): the colored icon, small
#   ../frontend/icon.png  96 px icon for the app's pages
#   ../frontend/mark.png  96 px drawing without background (sidebar bar)
set -euo pipefail
DIR="$(cd "$(dirname "$0")" && pwd)"
SRC="$DIR/git-cloud-icon-gold.svg"
OUT="$(dirname "$DIR")/icons"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
mkdir -p "$OUT"

# App icon: macOS icons leave about 10% margin around the body.
sed 's/viewBox="0 0 1024 1024"/viewBox="-100 -100 1224 1224"/' "$SRC" >"$TMP/padded.svg"
sips -s format png "$TMP/padded.svg" --out "$OUT/appicon.png" >/dev/null

ICONSET="$TMP/Synchronik.iconset"
mkdir -p "$ICONSET"
for s in 16 32 128 256 512; do
  sips -z $s $s "$OUT/appicon.png" --out "$ICONSET/icon_${s}x${s}.png" >/dev/null
  d=$((s * 2))
  sips -z $d $d "$OUT/appicon.png" --out "$ICONSET/icon_${s}x${s}@2x.png" >/dev/null
done
iconutil -c icns "$ICONSET" -o "$OUT/Synchronik.icns"

# Menu bar: drop the colored background, keep the black drawing (x 90..934, y 130..890).
# 44x44 px (22 pt at 2x) with margin, so the drawing is about 32 px high like other
# menu bar icons: a square of 1045 units around its center.
grep -v '<rect ' "$SRC" | sed 's/viewBox="0 0 1024 1024"/viewBox="-10.5 -12.5 1045 1045"/' >"$TMP/tray.svg"
sips -s format png "$TMP/tray.svg" --out "$TMP/tray-big.png" >/dev/null
sips -z 44 44 "$TMP/tray-big.png" --out "$OUT/tray-template.png" >/dev/null

sips -z 64 64 "$OUT/appicon.png" --out "$OUT/tray.png" >/dev/null

# The drawing alone (black on transparent) for the yellow bar of the sidebar.
grep -v '<rect ' "$SRC" | sed 's/viewBox="0 0 1024 1024"/viewBox="-10.5 -12.5 1045 1045"/' >"$TMP/mark.svg"
sips -s format png "$TMP/mark.svg" --out "$TMP/mark-big.png" >/dev/null
sips -z 96 96 "$TMP/mark-big.png" --out "$(dirname "$DIR")/frontend/mark.png" >/dev/null

# Small icon for the app's own pages (sidebar, menu bar panel).
sips -z 96 96 "$OUT/appicon.png" --out "$(dirname "$DIR")/frontend/icon.png" >/dev/null
echo "icons written to $OUT"

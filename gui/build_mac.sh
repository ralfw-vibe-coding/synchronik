#!/usr/bin/env bash
# Builds gui/build/Synchronik.app: the app with synk inside (Contents/MacOS/synk).
# The app is signed ad hoc only; that is enough on the machine that built it.
# Distribution later: Developer ID signature and notarization.
set -euo pipefail
GUI="$(cd "$(dirname "$0")" && pwd)"
REPO="$(dirname "$GUI")"
APP="$GUI/build/Synchronik.app"
VERSION="$(git -C "$REPO" describe --tags --always --dirty 2>/dev/null || echo dev)"
export MACOSX_DEPLOYMENT_TARGET=13.0 CGO_CFLAGS="-mmacosx-version-min=13.0" CGO_LDFLAGS="-mmacosx-version-min=13.0"

rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
(cd "$GUI" && go build -o "$APP/Contents/MacOS/synchronik" .)
(cd "$REPO" && CGO_ENABLED=0 go build -ldflags "-X main.version=$VERSION" -o "$APP/Contents/MacOS/synk" ./cmd/synk)
cp "$GUI/icons/Synchronik.icns" "$APP/Contents/Resources/"
cat >"$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>Synchronik</string>
  <key>CFBundleDisplayName</key><string>Synchronik</string>
  <key>CFBundleIdentifier</key><string>org.synchronik.app</string>
  <key>CFBundleExecutable</key><string>synchronik</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>0.1</string>
  <key>CFBundleVersion</key><string>$VERSION</string>
  <key>LSMinimumSystemVersion</key><string>13.0</string>
  <key>CFBundleIconFile</key><string>Synchronik</string>
  <key>NSHighResolutionCapable</key><true/>
</dict></plist>
PLIST
codesign --force --deep -s - "$APP" 2>/dev/null
echo "built $APP"

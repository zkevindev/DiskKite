#!/bin/sh
set -eu
cd "$(dirname "$0")"
app="${APP_PATH:-build/DiskKite.app}"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
CGO_ENABLED=0 GOOS=darwin go build -trimpath -ldflags="-s -w" -o "$app/Contents/MacOS/DiskKite" .
cp packaging/Info.plist "$app/Contents/Info.plist"
if [ -n "${APP_VERSION:-}" ]; then
  plutil -replace CFBundleShortVersionString -string "$APP_VERSION" "$app/Contents/Info.plist"
fi
cp packaging/AppIcon.icns "$app/Contents/Resources/"
codesign --force --sign - --timestamp=none "$app"
codesign --verify --strict "$app"

#!/bin/sh
set -eu
cd "$(dirname "$0")"
app=build/DiskKite.app
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o "$app/Contents/MacOS/DiskKite" .
cp packaging/Info.plist "$app/Contents/Info.plist"
cp packaging/AppIcon.icns "$app/Contents/Resources/"
codesign --force --sign - --timestamp=none "$app"
codesign --verify --strict "$app"

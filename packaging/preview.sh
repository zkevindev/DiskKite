#!/bin/sh
# Build a separate macOS preview without touching the installed stable app.
set -eu
cd "$(dirname "$0")/.."
mkdir -p build
dest="$PWD/build/DiskKite Preview.app"
if [ -e "$dest" ] || [ -L "$dest" ]; then
  echo "Preview already exists at $dest. Move it aside before building again." >&2
  exit 1
fi
stage=$(mktemp -d "$PWD/build/preview.XXXXXX")
trap 'rm -rf "$stage"' EXIT
app="$stage/DiskKite Preview.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.nativeDefault=1" -o "$app/Contents/MacOS/DiskKite" .
cp packaging/Info.plist "$app/Contents/"
cp packaging/AppIcon.icns "$app/Contents/Resources/"
plutil -replace CFBundleIdentifier -string io.github.zkevindev.diskkite.preview "$app/Contents/Info.plist"
plutil -replace CFBundleDisplayName -string "DiskKite Preview" "$app/Contents/Info.plist"
plutil -replace CFBundleName -string "DiskKite Preview" "$app/Contents/Info.plist"
codesign --force --sign - --timestamp=none "$app"
codesign --verify --deep --strict "$app"
mv "$app" "$dest"
echo "$dest"

#!/bin/bash
# Produce the exact same archives locally and on the macOS release runner.
set -euo pipefail
cd "$(dirname "$0")/.."
tag=$1
if [[ ! "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9a-zA-Z.-]+)?$ ]]; then
  echo "Expected a version such as v1.3.0 or v1.3.0-rc.1" >&2
  exit 2
fi
export CGO_ENABLED=0
version=${tag#v}
prefix=DiskKite-$version
mkdir -p build
stage="$(mktemp -d "$PWD/build/package.XXXXXX")"
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/dist"
for arch in arm64 amd64; do
  app="$stage/$arch/DiskKite.app"
  GOARCH="$arch" APP_VERSION="${version%%-*}" APP_PATH="$app" ./build.sh
  ditto --norsrc -c -k --keepParent "$app" "$stage/dist/$prefix-macos-$arch.zip"
  GOOS=linux GOARCH="$arch" go build -trimpath -ldflags="-s -w" -o "$stage/DiskKite" .
  COPYFILE_DISABLE=1 tar -czf "$stage/dist/$prefix-linux-$arch.tar.gz" -C "$stage" DiskKite
  GOOS=windows GOARCH="$arch" go build -trimpath -ldflags="-s -w -H=windowsgui" -o "$stage/DiskKite.exe" .
  GOOS=windows GOARCH="$arch" go build -trimpath -ldflags="-s -w" -o "$stage/DiskKite-cli.exe" .
  (cd "$stage" && zip -q "dist/$prefix-windows-$arch.zip" DiskKite.exe DiskKite-cli.exe)
done
(cd "$stage/dist" && shasum -a 256 DiskKite-* > SHA256SUMS.txt && shasum -a 256 -c SHA256SUMS.txt)
mkdir -p "build/$tag"
cp "$stage/dist/"* "build/$tag/"
if [[ "$version" != *-* ]] && [[ -f Casks/diskkite.rb ]]; then
  arm_sha=$(awk "/$prefix-macos-arm64\.zip/{print \$1}" "build/$tag/SHA256SUMS.txt")
  amd_sha=$(awk "/$prefix-macos-amd64\.zip/{print \$1}" "build/$tag/SHA256SUMS.txt")
  cat > "build/$tag/diskkite.rb" <<EOF
cask "diskkite" do
  arch arm: "arm64", intel: "amd64"

  version "$version"
  sha256 arm:   "$arm_sha",
         intel: "$amd_sha"

  url "https://github.com/zkevindev/DiskKite/releases/download/v#{version}/DiskKite-#{version}-macos-#{arch}.zip"
  name "DiskKite"
  desc "Local-first disk space analyzer and safe cleanup tool for macOS"
  homepage "https://github.com/zkevindev/DiskKite"

  depends_on macos: ">= :sequoia"

  app "DiskKite.app"

  zap trash: [
    "~/.diskkite",
    "~/Library/Application Support/DiskKite",
  ]
end
EOF
  win_x64_sha=$(awk "/$prefix-windows-amd64\.zip/{print \$1}" "build/$tag/SHA256SUMS.txt")
  win_arm_sha=$(awk "/$prefix-windows-arm64\.zip/{print \$1}" "build/$tag/SHA256SUMS.txt")
  cat > "build/$tag/diskkite.json" <<EOF
{
  "version": "$version",
  "description": "Local-first disk space analyzer and safe cleanup tool",
  "homepage": "https://github.com/zkevindev/DiskKite",
  "license": "MIT",
  "architecture": {
    "64bit": {
      "url": "https://github.com/zkevindev/DiskKite/releases/download/v$version/$prefix-windows-amd64.zip",
      "hash": "$win_x64_sha"
    },
    "arm64": {
      "url": "https://github.com/zkevindev/DiskKite/releases/download/v$version/$prefix-windows-arm64.zip",
      "hash": "$win_arm_sha"
    }
  },
  "bin": [
    ["DiskKite-cli.exe", "diskkite"]
  ],
  "shortcuts": [
    ["DiskKite.exe", "DiskKite"]
  ],
  "checkver": "github",
  "autoupdate": {
    "architecture": {
      "64bit": {
        "url": "https://github.com/zkevindev/DiskKite/releases/download/v\$version/DiskKite-\$version-windows-amd64.zip"
      },
      "arm64": {
        "url": "https://github.com/zkevindev/DiskKite/releases/download/v\$version/DiskKite-\$version-windows-arm64.zip"
      }
    }
  }
}
EOF
  mkdir -p "build/$tag/winget"
  cat > "build/$tag/winget/zkevindev.DiskKite.yaml" <<EOF
PackageIdentifier: zkevindev.DiskKite
PackageVersion: $version
DefaultLocale: en-US
ManifestType: version
ManifestVersion: 1.6.0
EOF
  cat > "build/$tag/winget/zkevindev.DiskKite.installer.yaml" <<EOF
PackageIdentifier: zkevindev.DiskKite
PackageVersion: $version
InstallerType: zip
NestedInstallerType: portable
NestedInstallerFiles:
  - RelativeFilePath: DiskKite.exe
    PortableCommandAlias: DiskKite
  - RelativeFilePath: DiskKite-cli.exe
    PortableCommandAlias: diskkite
Installers:
  - Architecture: x64
    InstallerUrl: https://github.com/zkevindev/DiskKite/releases/download/v$version/$prefix-windows-amd64.zip
    InstallerSha256: $win_x64_sha
  - Architecture: arm64
    InstallerUrl: https://github.com/zkevindev/DiskKite/releases/download/v$version/$prefix-windows-arm64.zip
    InstallerSha256: $win_arm_sha
ManifestType: installer
ManifestVersion: 1.6.0
EOF
  cat > "build/$tag/winget/zkevindev.DiskKite.locale.en-US.yaml" <<EOF
PackageIdentifier: zkevindev.DiskKite
PackageVersion: $version
PackageLocale: en-US
Publisher: zkevindev
PublisherUrl: https://github.com/zkevindev/DiskKite
PackageName: DiskKite
PackageUrl: https://github.com/zkevindev/DiskKite
License: MIT
ShortDescription: Local-first disk space analyzer and safe cleanup tool
ManifestType: defaultLocale
ManifestVersion: 1.6.0
EOF
fi

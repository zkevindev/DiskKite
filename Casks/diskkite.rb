cask "diskkite" do
  arch arm: "arm64", intel: "amd64"

  version "1.31.0"
  sha256 arm:   "19fe309a916697a4d20b3ae2f6aaef4059181020d8b7498cbffb186afb06da40",
         intel: "263a7ebd8bf63406fb70bd064f3ceef671c32b6f56f1b35c154fed3801d06025"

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

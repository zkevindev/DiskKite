cask "diskkite" do
  arch arm: "arm64", intel: "amd64"

  version "1.33.0"
  sha256 arm:   "ec4c1f3dd3ad397bb5f9b1b093fe8c9a0f1e2b0255752498a11d5d9f203206d2",
         intel: "f2ef7136db48ae743915d947c492c60ae7d76b8f6484dd5a15fe760dd5996da5"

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

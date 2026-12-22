cask "diskkite" do
  arch arm: "arm64", intel: "amd64"

  version "1.21.0"
  sha256 arm:   "REPLACE_ARM64_SHA256",
         intel: "REPLACE_AMD64_SHA256"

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

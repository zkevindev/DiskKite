cask "diskkite" do
  arch arm: "arm64", intel: "amd64"

  version "1.25.0"
  sha256 arm:   "dc4a7b8b376044bdf9e02c2af712422a6f2c168191bf59305e78d65fb22b538f",
         intel: "92760adb87b5e15ae6e8897ac313f5c770e71ca4d8fe673b4a51b13bb814507b"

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

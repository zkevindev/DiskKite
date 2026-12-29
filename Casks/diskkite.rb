cask "diskkite" do
  arch arm: "arm64", intel: "amd64"

  version "1.28.0"
  sha256 arm:   "d36c45d70e09056138df4e146a6abf230f87503977b73b3039665dfb1ed249fd",
         intel: "f3d8a75deb25a0e001f4a7518b89cb6898c28c484a11a5dfa6352f8d471dca5f"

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

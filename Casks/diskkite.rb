cask "diskkite" do
  arch arm: "arm64", intel: "amd64"

  version "1.32.0"
  sha256 arm:   "dd6866caba25c5c94e80fbb8a29f2952818a4c2ae13693fe3305d8352a1156cd",
         intel: "ee3b962e3fe5e18910605de49df80c3f4cff393848fe220d1210f2fb32acd93d"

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

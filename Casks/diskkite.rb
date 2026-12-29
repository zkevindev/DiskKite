cask "diskkite" do
  arch arm: "arm64", intel: "amd64"

  version "1.27.0"
  sha256 arm:   "5d92abf5a0bfd7113178d7dcc0527863929671efd171c3d9dd7491d15ef69de4",
         intel: "8750690b9ee3dc87ff7a41ca2c13aadcdef6695c9f7acabaf092b48977c4fb80"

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

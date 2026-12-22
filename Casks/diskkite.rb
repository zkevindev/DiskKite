cask "diskkite" do
  arch arm: "arm64", intel: "amd64"

  version "1.22.0"
  sha256 arm:   "f8d9085bda2f16b0be9b22e58674955e05f439b58c849c21599b3496f8c339dc",
         intel: "69256d8fa655e1a51e054791801460c44aa8ec39daa24bd3958f40293cb0cb5d"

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

cask "diskkite" do
  arch arm: "arm64", intel: "amd64"

  version "1.29.0"
  sha256 arm:   "29165569202e90eb58e88f0649f8a5b17c8bd55a8a180202d91792f43a1df3cc",
         intel: "a436d5a9c594e8c3422ef2de50909268bf7961c8877e0c877305b1745962018f"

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

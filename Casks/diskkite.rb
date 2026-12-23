cask "diskkite" do
  arch arm: "arm64", intel: "amd64"

  version "1.23.0"
  sha256 arm:   "26540aa2113dc999f2e9d431ee12a9444555a27962aa833b58bf7911204f75bb",
         intel: "532d9397519a9a59dc6d437919c8313232d54b906adc85118fd88f83a5325fa7"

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

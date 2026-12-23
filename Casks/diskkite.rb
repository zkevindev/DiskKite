cask "diskkite" do
  arch arm: "arm64", intel: "amd64"

  version "1.23.1"
  sha256 arm:   "7702cd3db828e1563c3994f17acb21d750fcf772561ea7f24d824ad981ad4d36",
         intel: "36df2faecad4b47392a256a1032eb85c5dff7b78fea81bbb006d31df38eb8086"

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

cask "diskkite" do
  arch arm: "arm64", intel: "amd64"

  version "1.26.0"
  sha256 arm:   "08097626f315798d2a04651b1f24f19c3b892ae926bec73a010c2b7ee6e1a33c",
         intel: "64c14a45eb8c4bd68be24278109c9b067476226d73055867707c4a02233218f1"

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

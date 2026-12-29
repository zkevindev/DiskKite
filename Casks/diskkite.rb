cask "diskkite" do
  arch arm: "arm64", intel: "amd64"

  version "1.34.0"
  sha256 arm:   "bec26db54672a2c03542de23354ca219ec589e08da1880325cc3f54611feb498",
         intel: "df9799463afdebe77e334734aa60442e8df407d54c4a91dc4a5ef599d5d47594"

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

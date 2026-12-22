cask "diskkite" do
  arch arm: "arm64", intel: "amd64"

  version "1.21.0"
  sha256 arm:   "067a83eace528d64af2b25f120638a20a2569e55c278baf44f58eee61e7f307e",
         intel: "f7c3ba3d9edb5c98171d87bb0de8609c8a532e20d485b9feb0bb96ba61974524"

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

cask "diskkite" do
  arch arm: "arm64", intel: "amd64"

  version "1.30.0"
  sha256 arm:   "4bea5b5f584d1c799a9db05a8e735609e17865cff6c2c26d20b0f49de2e9622b",
         intel: "2c9a3408e66b713b92aac6b3a21ccb763cb43a0d869b0570549690761ee34522"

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

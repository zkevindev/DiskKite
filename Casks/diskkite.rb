cask "diskkite" do
  arch arm: "arm64", intel: "amd64"

  version "1.25.1"
  sha256 arm:   "2a5e5a41f80bcf76ff3e8a73271ea02bfd259cccdb1c0e368103748420dc1d91",
         intel: "2847b63cda2c2b2535f1ac53a9f5fe117ef3e44ebd27f4acf061def74e611a2f"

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

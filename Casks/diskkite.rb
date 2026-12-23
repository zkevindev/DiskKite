cask "diskkite" do
  arch arm: "arm64", intel: "amd64"

  version "1.24.0"
  sha256 arm:   "cb19b7b664f6b63b85d6c8ba157987d436a601086144b8bfa4ab93040d9c0008",
         intel: "d73e3d0ec0dee668a157e4541f2e232ed92d338c8b18ae7eacc5b31cf1ca7b5f"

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

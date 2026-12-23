cask "diskkite" do
  arch arm: "arm64", intel: "amd64"

  version "1.23.3"
  sha256 arm:   "fd63dabbbfa12b384669051b9c73b05b40c8197c0599a03db39f935c639da777",
         intel: "e800c5ffbdac12861220a502cdcbff32ce8c34b83f5bcb42dfd90ef41bea438d"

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

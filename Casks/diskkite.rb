cask "diskkite" do
  arch arm: "arm64", intel: "amd64"

  version "1.29.1"
  sha256 arm:   "e22b82f7e0a376f888b20c70f41fa858cdfbf567985a852fda70812f2d8836a4",
         intel: "4ab587a5ace63ad8658e45a1ca44cf4313e356146b1f6d29225c6a7d5c85e1f0"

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

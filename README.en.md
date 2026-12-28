<p align="center">
  <img src="docs/images/diskkite.png" width="96" height="96" alt="DiskKite App Icon">
</p>

<h1 align="center">DiskKite</h1>

<p align="center"><strong>See where your disk space went, and decide what is worth keeping.</strong></p>
<p align="center">macOS · Windows · Linux　|　100% Local · No Login · No API Keys</p>
<p align="center">
  <a href="README.md">简体中文</a>　·　
  <a href="#download--install">Download</a>　·　
  <a href="#highlights">Highlights</a>　·　
  <a href="#where-do-cleaned-files-go">Safety Model</a>　·　
  <a href="docs/cli.md">CLI</a>　·　
  <a href="https://github.com/zkevindev/DiskKite/releases">Releases</a>
</p>

DiskKite is a cross-platform desktop disk space analyzer and safe cleanup utility built for both everyday users and developers. Launch straight into **Space Checkup** to see reclaimable space across local AI models, Docker/OrbStack containers, IDE & browser caches, Xcode storage, stale project dependencies, Git worktrees, suspected app leftovers, and macOS APFS purgeable space. **Scanning never deletes files automatically.**

![DiskKite Space Checkup overview showing grouped sidebar navigation, multi-volume switcher, and parallel storage checkup cards](docs/images/checkup.png)

## Download & Install

Download the latest build from [GitHub Releases](https://github.com/zkevindev/DiskKite/releases/latest) (**v1.25.1**), or install on macOS via Homebrew:

```sh
brew tap zkevindev/diskkite https://github.com/zkevindev/DiskKite
brew install --cask zkevindev/diskkite/diskkite
```

| OS | Intel / AMD 64-bit | ARM 64-bit | How to launch |
| --- | --- | --- | --- |
| macOS 15+ | [Intel Mac][mac-x64] | [Apple Silicon][mac-arm] | Drag `DiskKite.app` into Applications and open |
| Windows | [x64][win-x64] | [ARM64][win-arm] | Run `DiskKite.exe` (WebView2 required); CLI uses `DiskKite-cli.exe` |
| Linux | [x86_64][linux-x64] | [aarch64][linux-arm] | Run `./DiskKite` (GTK 3 + WebKitGTK 4.1 or 4.0) |

Verify downloads against [SHA256SUMS.txt][checksums].

## Find the process using a port

Open **Ports** and enter `:8080` to find a TCP listener or UDP binding. Search by name, address or `pid:1234`. Check the process start time and live elapsed time to recognize a service you left running.

**End Process…** shows the executable and all visible ports owned by that process. Save your work first. Confirmation sends SIGTERM on macOS and Linux or forcibly terminates the process on Windows. Protected and unverified processes are read-only. Use `--ports --pretty` for a read-only terminal report.

![Local port list showing process uptime and start time](docs/images/ports-en.png)

## Highlights

- **Menu Bar Companion & Verified Updates**: Live free-space indicator in the macOS menu bar with quick-jump shortcuts to core views; in-app release notes modal with automatic SHA-256 checksum verification against `SHA256SUMS.txt`.
- **Cleanup Presets & Grouped Deep Analysis**: Built-in and custom cleanup presets on Space Checkup; open **Deep Analysis → All tools** to switch between four groups. Only the current group’s tabs stay visible. Selecting the active tab preserves filters and selections.
- **Unpacked Archives, VM Disks & Multi-Snapshot Timeline**: Detects redundant `.zip`/`.tar.gz`/`.7z` archives with sibling extracted folders, inspects VM disk images read-only (`.vmdk`/`.qcow2`/`.vhdx`/`.pvm`/`.utm`), and compares any two historical directory snapshots to pinpoint growth spikes.
- **One-Click Space Checkup, Cleanup Ledger & Report Export**: Parallel read-only summary across 12 storage categories with lifetime reclaimed ledger (`~/.diskkite/ledger.jsonl`) and sanitized Markdown / JSON report export.
- **System Status, Safe Maintenance & LaunchAgent Guard**: Real-time read-only CPU, memory pressure, disk, battery health, and user `LaunchAgents` inspection; safe Quick Look cache refresh plus copyable admin commands; optional macOS LaunchAgent scheduled snapshots with low-disk and growth-spike alerts.
- **Multi-Volume Switcher**: Monitor built-in and external drives from the sidebar and jump directly into read-only Treemap and File Type ring analysis.
- **Local AI Models & Local AI Agents**: Inspect Ollama (reference-counted shared vs. exclusive blobs plus orphan blobs), Hugging Face Hub, LM Studio, ModelScope, PyTorch Hub, and Whisper; audit and safely clean caches, logs, updater backups, and old versions for Codex, Claude Code/Desktop, Cursor Agent, OpenCode, Worktree Desk / T3 Code / Orca, Gemini, Antigravity, Kiro, Trae, Cherry Studio, Chatbox, and Aider—while strictly locking chat histories, worktrees, databases, and latest agent runtimes as read-only.
- **Containers & Images**: Connects directly to local Unix sockets for OrbStack, Docker Desktop, Colima, Rancher Desktop, and Podman. Protects running containers, referenced images, and volumes.
- **Toolchains, Browsers, Messengers, iCloud & Installers**: Clean inactive `nvm`/`fnm`/`pyenv`/`uv`/`Conda`/`rustup`/`rbenv`/`Go`/`mise`/`asdf` versions (active versions locked), browser & messenger caches (chat databases protected), user logs/crash reports, leftover `.dmg`/`.pkg`/`.iso`/`.xip` installers, and evict macOS iCloud Drive local copies (`brctl evict`) without deleting cloud files.
- **APFS Lossless Deduplication & Quick Look**: Deduplicate verified identical copies on macOS APFS via Copy-on-Write (`clonefile`) — keeping every path intact while freeing duplicate blocks — and press `Space` for native Quick Look preview.
- **IDE, Test Browsers & Modern Projects**: Clean old JetBrains version caches, Playwright/Puppeteer/Electron browser binaries, VS Code/Cursor/Windsurf caches & orphaned `workspaceStorage`, Gradle Wrapper dists, and stale project artifacts (`node_modules`, `.next`, `.nuxt`, `.turbo`, `.vite`, `dist`, `.venv`/`venv`, `.pytest_cache`, `.ruff_cache`, `Pods`, `.build`, `.dart_tool`, `target`, `build`, `obj`).
- **Git Worktrees (Repo & Workspace)**: Scan a single repo or an entire multi-repo workspace, see ignored large folders blocking removal, prune missing worktree registrations, and safely remove clean remote-tracked worktrees.
- **macOS Xcode & APFS Hidden Space Diagnostics**: Review `DerivedData`, `Archives`, `DeviceSupport`, and `CoreSimulator` caches; diagnose APFS Purgeable space, Time Machine local snapshots, and iOS backups.
- **Settings, Shortcuts, Protected Paths & Pretty CLI**: Full bilingual Chinese / English UI, Light / Dark / System theme, Binary (`GiB`) / Decimal (`GB`) units, offline mode toggle, permanent **Protected Paths** whitelist, Command Palette (`⌘K` / `Ctrl+K`), `--pretty` terminal tables, and `--warn-below-gib <N>` threshold checks.

![DiskKite Settings page with language, theme, units, default thresholds, protected paths, and offline toggle](docs/images/settings.png)

## Where Do Cleaned Files Go?

| Entry Point | Destination | Recovery |
| --- | --- | --- |
| Large Files, Safe Cleanup, Duplicates | DiskKite Recovery Zone | Batch or per-file restore inside the app |
| AI Models, IDE & Browsers, Projects, Xcode, Leftovers | System Trash / Recycle Bin | Restore from OS Trash before emptying |
| macOS App Uninstall & Space Analysis | System Trash | Restore from Finder before emptying |
| Git Worktrees | Direct `git worktree remove` | Branches & remotes are preserved |
| Containers & Images | Direct local engine prune/delete | Running containers & volumes are protected |

## Privacy & Local Data

All scanning, hashing, and cleanup verification run locally. The only optional network request is checking GitHub Releases for a newer version, which can be disabled in **Settings → Privacy & Network** for 100% offline use. Preferences and baselines live in `~/.diskkite/` and `~/.diskkite-recovery/`.

[mac-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.25.1/DiskKite-1.25.1-macos-arm64.zip
[mac-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.25.1/DiskKite-1.25.1-macos-amd64.zip
[win-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.25.1/DiskKite-1.25.1-windows-arm64.zip
[win-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.25.1/DiskKite-1.25.1-windows-amd64.zip
[linux-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.25.1/DiskKite-1.25.1-linux-arm64.tar.gz
[linux-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.25.1/DiskKite-1.25.1-linux-amd64.tar.gz
[checksums]: https://github.com/zkevindev/DiskKite/releases/download/v1.25.1/SHA256SUMS.txt

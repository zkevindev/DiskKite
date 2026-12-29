<p align="center">
  <img src="docs/images/diskkite.png" width="96" height="96" alt="DiskKite">
</p>

<h1 align="center">DiskKite</h1>

<p align="center">
  <a href="https://zkevindev.github.io/DiskKite/"><strong>Website (中文)</strong></a> &nbsp;·&nbsp;
  <a href="https://zkevindev.github.io/DiskKite/product/DiskKite.mp4">Watch the 40-second demo (Mandarin)</a>
</p>

<p align="center">
  <a href="https://awesomemygo.dev/apps/diskkite"><img src="https://awesomemygo.dev/badge.svg" alt="Listed on Awesome MyGo"></a>
</p>

<p align="center"><strong>See where your disk space went, and decide what is worth keeping.</strong></p>

<p align="center">
  macOS · Windows · Linux &nbsp;|&nbsp; Local scans · No login · Optional AI insights
</p>

<p align="center">
  <a href="README.md">简体中文</a> ·
  <a href="#download--install">Download</a> ·
  <a href="#features">Features</a> ·
  <a href="#screenshots">Screenshots</a> ·
  <a href="#safety-model">Safety Model</a> ·
  <a href="#cli">CLI</a> ·
  <a href="docs/cli.md">CLI Docs</a> ·
  <a href="https://github.com/zkevindev/DiskKite/releases">Releases</a>
</p>

DiskKite helps you track down storage growth, review cleanup candidates and recover files. Start with a **Checkup** or explore a folder, app or disk. Scans run locally. **Nothing is selected or deleted automatically.**

![DiskKite native Checkup showing suggested items, items to review and items to keep](docs/images/native-en.jpg)

## Download & Install

**[Download DiskKite v1.34.0](https://github.com/zkevindev/DiskKite/releases/tag/v1.34.0)** · The desktop app now uses [MyGo](https://github.com/egoist/mygo) native UI on macOS, Windows and Linux. No Go toolchain is needed to run it. Existing preferences, protected paths and recovery data stay on your machine.

Choose the package for your platform below, or install on macOS with Homebrew.

```sh
# macOS (Homebrew Cask)
brew tap zkevindev/diskkite https://github.com/zkevindev/DiskKite
brew install --cask zkevindev/diskkite/diskkite
```

| Platform | Intel / AMD 64-bit | ARM 64-bit | How to launch |
| --- | --- | --- | --- |
| **macOS 15+** | [Intel Mac][mac-x64] | [Apple Silicon][mac-arm] | Drag `DiskKite.app` into Applications and open |
| **Windows** | [x64][win-x64] | [ARM64][win-arm] | Run `DiskKite.exe` for the desktop app or `DiskKite-cli.exe` for the CLI |
| **Linux** | [x86_64][linux-x64] | [aarch64][linux-arm] | Run `./DiskKite` (GTK 3 required) |

> macOS builds are ad-hoc signed (not notarized) and Windows binaries are unsigned. Verify downloads with [SHA256SUMS.txt][checksums]; in-app updates also verify SHA-256 checksums automatically.

Choose English under **偏好设置 → 外观与扫描 → English**. Some diagnostic messages and confirmation dialogs still use Chinese.

### Build from source

Use Go 1.27.3 or newer. The default build opens the native window. The [build guide](docs/development.md) covers platform requirements, the separate macOS preview app and the optional `classic` build.

```sh
git clone https://github.com/zkevindev/DiskKite.git
cd DiskKite
go run .
```

---

## Features

### Find out what grew

- **Checkup** groups findings into **Suggested**, **Review** and **Keep**. Inspect the reason and path, export a Markdown or JSON report, or save a set of scans as a preset.
- **AI insights** (native app) uses your latest checkup. Set a target and exclude developer tools to get an offline review plan. Connect a model to ask about risks and recovery costs. Choose **Details** to inspect the original items and decide what to select.
- **Space analyzer** compares directories, applications and volumes. Switch between the space map and the file type chart to identify the largest files. On macOS, supported locations let you review candidate files, then select specific files again before moving them to Trash. Custom folders and Windows or Linux analyzer results are read-only.
- **History** shows the cleanup ledger, free space readings and folder snapshots. Compare two snapshots to pinpoint growth or use **Deep analysis** to track a project or app against a baseline.

### Clean up without losing your place

- Search large files and exact duplicates. Choose which copy to keep. Review restore conflicts in **Recovery** and filter by batch or by files stored for at least 30 days.
- Review stale build outputs, Git worktrees, container images, toolchains, IDE caches, downloads, browser and messaging data. Inspect local models and agent caches separately from protected conversation data.
- On macOS, review app removal, Xcode storage and synced iCloud copies. Optional daily or weekly space alerts record usage without cleaning files.

### Inspect local services

**Ports** groups IPv4 and IPv6 bindings by process, protocol and port. Search by port, PID, address, command or working directory. Check start time and uptime before requesting termination. This affects all ports owned by the process. Protected processes remain read-only.

In short windows, the sidebar ring shows the percentage of free space next to the available and total capacity. Hover over the compact card for a breakdown. Select the monitor, sun or moon to follow the system theme or switch to light or dark mode.

Use **⌘K** to jump to a tool, **⌘,** for preferences and **⌘R** to rescan. Use Ctrl on Windows and Linux. On macOS, hover over a supported file and press Space for Quick Look.

### What’s new in v1.34.0 · App versions on macOS

Open **Deep analysis → App versions** to compare old downloads, test channels, hidden backups and staged updates. Inspect the signing team, version, paths and last use. The confirmation shows which bundles move to Trash and which stay. Preferences and shared data stay in place.

For a read-only report, run `DiskKite --app-versions --pretty`.

### Residual processes in v1.33.0

A background service can keep listening after you move an app to Trash. On macOS, search for “Residual” in Ports and expand a row to check the executable path and any protection reason. You can request an exit after DiskKite verifies the process identity. Choose **View related data** to review app folders and personal music. These folders stay read-only and are excluded from reclaimable space.

### Cleanup guidance in v1.32.0

Open a Checkup category to see which caches can be rebuilt and which need another download. Quit active apps and rescan before cleaning their caches. Archives that appear to contain personal documents still require review even when the extracted files match. On macOS, DiskKite checks installer filenames against installed app names, bundle IDs and versions.

### Native app changes in v1.31.0

- **Scan details** separate Git safeguards from permission errors, scan limits and read failures. Growth comparisons still work for unaffected categories.
- **Capacity history** saves up to 90 local samples after native checkups. Turn it off in Preferences. Shared and unattributed container layers appear once under Keep.
- **Test connection** checks the selected model with a fixed message. Skipping developer tools excludes their statistics and changes from both the preview and the request. Clearing a chat also clears its draft and status.

## Screenshots

Native views with sample data, shown in Chinese. Click an image to enlarge it.

| Space map | File types |
| --- | --- |
| ![Directory sizes](docs/images/native-map.png) | ![File type breakdown](docs/images/native-types.png) |
| **Listening ports** | **Preferences** |
| ![Port owners and uptime](docs/images/native-ports.png) | ![Theme, units and scan thresholds](docs/images/native-settings.png) |

## Safety Model

| Destination | Entry Points | Recovery & Protection |
| --- | --- | --- |
| **DiskKite Recovery Zone** | Large Files, Safe Cleanup, Duplicates | Batch or per-file restore inside the app across restarts |
| **System Trash / Recycle Bin** | AI & Agents, IDE & Browsers, Toolchains, App Caches, Installers, Archives, Projects, Xcode, Leftovers, macOS App Uninstall & Space Analysis | Restore from OS Trash before emptying; protected paths, chat histories & active versions stay locked |
| **Local-Block Release** | Copy-on-write deduplication on APFS or supported Linux filesystems, iCloud Local Eviction (macOS) | Keeps all paths or cloud files intact; frees duplicate/local blocks only |
| **Direct Execution** (no Trash) | Git Worktrees, Containers & Images, macOS Tool Caches direct delete | Cannot be restored from Trash; Git preserves branches without `--force`; running containers & volumes are protected |

- Files moved to the Recovery Zone or OS Trash still occupy space until you empty the OS Trash.
- Add critical folders to **Preferences → Protection** to lock them across cleanup views.

---

## CLI

Inspection commands are **read-only**, outputting JSON by default or aligned terminal tables with `--pretty`:

```sh
# Parallel Space Checkup summary
DiskKite --checkup --pretty

# Inspect local AI models & agents / listening ports
DiskKite --ai-models --pretty
DiskKite --ports --pretty

# Exit with code 2 if free space on the main volume is below 20 GiB
DiskKite --warn-below-gib 20 --pretty
```

> On macOS, invoke `/Applications/DiskKite.app/Contents/MacOS/DiskKite`; on Windows, use `DiskKite-cli.exe`. See [docs/cli.md](docs/cli.md) for the full command reference.

---

## Privacy & Local Data

Scans, file comparisons and port inspection run locally without telemetry. Disable startup update checks in **Preferences → Data & updates**. Checking releases and downloading verified updates require GitHub access.

AI is off by default. Under **Checkup → AI insights → Model settings**, choose Ollama, LM Studio or a Chat Completions compatible service. **View request** shows scan aggregates, capacity history, goals, your question and up to three prior turns. The scan summary excludes filenames, paths and file contents. Questions are sent verbatim, so omit sensitive details. Remote requests require confirmation and may incur fees. Keys and chat history stay in window memory only.

Settings, reports, the cleanup ledger and recovery metadata can contain private paths. Review exported reports before sharing. Local data and recovery storage use `~/.diskkite/` and `~/.diskkite-recovery/`.

## Docs & Feedback

- [User Guide (Chinese)](docs/guide.md) — Scope, rules, recovery workflows, and FAQ
- [CLI Reference (Chinese)](docs/cli.md) — Read-only flags and JSON report schema
- [Build from Source (Chinese)](docs/development.md) — Go / MyGo setup, tests, and release packaging
- [Issues & Feedback](https://github.com/zkevindev/DiskKite/issues) — Report bugs or suggest features

## License

[MIT License](LICENSE)

[mac-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.34.0/DiskKite-1.34.0-macos-arm64.zip
[mac-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.34.0/DiskKite-1.34.0-macos-amd64.zip
[win-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.34.0/DiskKite-1.34.0-windows-arm64.zip
[win-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.34.0/DiskKite-1.34.0-windows-amd64.zip
[linux-arm]: https://github.com/zkevindev/DiskKite/releases/download/v1.34.0/DiskKite-1.34.0-linux-arm64.tar.gz
[linux-x64]: https://github.com/zkevindev/DiskKite/releases/download/v1.34.0/DiskKite-1.34.0-linux-amd64.tar.gz
[checksums]: https://github.com/zkevindev/DiskKite/releases/download/v1.34.0/SHA256SUMS.txt
